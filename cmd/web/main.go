// Command web is the app's HTTP server. It wires config, the pool, the
// generated contract, the platform middleware and the process lifecycle.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/saxeum/app1/internal/api"
	"github.com/saxeum/app1/internal/auth/googleauth"
	"github.com/saxeum/app1/internal/repository/postgres"
	"github.com/saxeum/app1/internal/service"
	"github.com/saxeum/app1/internal/session"
	"github.com/saxeum/foundry/go/config"
	"github.com/saxeum/foundry/go/httpkit"
	foundrypostgres "github.com/saxeum/foundry/go/postgres"
	"github.com/saxeum/foundry/go/server"
)

// bootTimeout bounds how long startup may spend reaching the database. A DSN
// that points at a host which drops packets would otherwise block for the
// operating system's TCP timeout, with the pod neither started nor crashed.
const bootTimeout = 10 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.FromEnv()
	if err != nil {
		slog.New(slog.NewTextHandler(os.Stderr, nil)).Error("fatal", "err", err)
		os.Exit(1)
	}
	log := cfg.Logger(os.Stdout)

	if err := run(ctx, cfg, log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	bootCtx, bootDone := context.WithTimeout(ctx, bootTimeout)
	pool, err := foundrypostgres.NewPool(bootCtx, cfg.DatabaseURL)
	if err != nil {
		bootDone()
		return err
	}
	if err := pool.Ping(bootCtx); err != nil {
		bootDone()
		pool.Close()
		return err
	}
	bootDone()
	defer pool.Close()

	metrics := httpkit.NewMetrics()

	snippets := service.NewSnippets(postgres.NewSnippetRepository(pool))

	strict := api.NewStrictHandlerWithOptions(api.New(snippets, log), nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			httpkit.WriteJSON(w, http.StatusBadRequest, httpkit.ErrorBody(http.StatusBadRequest))
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			httpkit.WriteJSON(w, http.StatusInternalServerError, httpkit.ErrorBody(http.StatusInternalServerError))
		},
	})
	apiHandler := api.HandlerWithOptions(strict, api.StdHTTPServerOptions{})

	// Sign-in is configured or it is absent; a half-configured OAuth is worse
	// than none, so a partial environment is a startup error.
	clientID, clientSecret, redirectURL := os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("GOOGLE_CLIENT_SECRET"), os.Getenv("GOOGLE_REDIRECT_URL")
	set := 0
	for _, v := range []string{clientID, clientSecret, redirectURL} {
		if v != "" {
			set++
		}
	}
	var auth *api.Auth
	if set != 0 && set != 3 {
		return fmt.Errorf("GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET and GOOGLE_REDIRECT_URL must be set together")
	}
	if set == 3 {
		provider, err := googleauth.New(ctx, clientID, clientSecret, redirectURL, "https://accounts.google.com")
		if err != nil {
			return err
		}
		auth = api.NewAuth(provider, session.NewStore(pool, 12*time.Hour), cfg.Environment != "dev")
	}

	mux := http.NewServeMux()
	mux.Handle("GET /healthz", http.HandlerFunc(httpkit.Healthz))
	mux.Handle("GET /readyz", httpkit.Readyz(pool.Ping, log))
	mux.Handle("GET /metrics", metrics.Handler())
	// The body guards wrap the API, not the probes: a probe has no body and must
	// answer routing before a media-type check sees it.
	if auth != nil {
		mux.HandleFunc("GET /api/auth/google", auth.Start)
		mux.HandleFunc("GET /api/auth/google/callback", auth.Callback)
		mux.HandleFunc("GET /api/auth/session", auth.Session)
		mux.HandleFunc("POST /api/auth/signout", auth.SignOut)
		// The API is behind sign-in; the auth routes above are the way in.
		mux.Handle("/api/", auth.Require(httpkit.BodyGuards(apiHandler)))
	} else {
		mux.Handle("/api/", httpkit.BodyGuards(apiHandler))
	}

	handler := httpkit.WithRequestID(
		httpkit.AccessLog(log,
			httpkit.Recoverer(log,
				httpkit.RequestDeadline(httpkit.RequestTimeout,
					httpkit.NoStore(metrics.Middleware(mux))))))

	log.Info("starting server", "addr", cfg.Addr, "environment", cfg.Environment)
	return server.Run(ctx, server.New(cfg.Addr, handler, log), server.DefaultGrace, log)
}
