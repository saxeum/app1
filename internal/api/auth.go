package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"

	"github.com/saxeum/app1/internal/auth/googleauth"
	"github.com/saxeum/app1/internal/session"
)

// Auth is the sign-in surface: three routes that begin, finish and end a
// Google sign-in, and the guard the API sits behind.
type Auth struct {
	provider *googleauth.Provider
	sessions *session.Store
	secure   bool // false only for a port-forward on localhost
}

func NewAuth(provider *googleauth.Provider, sessions *session.Store, secure bool) *Auth {
	return &Auth{provider: provider, sessions: sessions, secure: secure}
}

// oauthCookie carries the state and PKCE verifier between the redirect and the
// callback. It is the only place the verifier lives, so it is HttpOnly and
// short-lived.
const oauthCookie = "oauth"

type handshake struct {
	State    string `json:"state"`
	Verifier string `json:"verifier"`
	Nonce    string `json:"nonce"`
}

// Start redirects the browser to Google.
func (a *Auth) Start(w http.ResponseWriter, r *http.Request) {
	state, err := googleauth.NewSecret()
	if err != nil {
		http.Error(w, "could not start sign-in", http.StatusInternalServerError)
		return
	}
	verifier, err := googleauth.NewSecret()
	if err != nil {
		http.Error(w, "could not start sign-in", http.StatusInternalServerError)
		return
	}
	nonce, err := googleauth.NewSecret()
	if err != nil {
		http.Error(w, "could not start sign-in", http.StatusInternalServerError)
		return
	}

	payload, _ := json.Marshal(handshake{State: state, Verifier: verifier, Nonce: nonce})
	http.SetCookie(w, &http.Cookie{
		Name:     oauthCookie,
		Value:    base64.RawURLEncoding.EncodeToString(payload),
		Path:     "/",
		HttpOnly: true,
		Secure:   a.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   300,
	})

	http.Redirect(w, r, a.provider.AuthCodeURL(state, nonce, verifier), http.StatusFound)
}

// Callback finishes sign-in: it verifies the state, exchanges the code and sets
// the session cookie.
func (a *Auth) Callback(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(oauthCookie)
	if err != nil {
		http.Error(w, "missing sign-in handshake", http.StatusBadRequest)
		return
	}
	raw, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		http.Error(w, "bad sign-in handshake", http.StatusBadRequest)
		return
	}
	var hs handshake
	if err := json.Unmarshal(raw, &hs); err != nil {
		http.Error(w, "bad sign-in handshake", http.StatusBadRequest)
		return
	}
	if r.URL.Query().Get("state") != hs.State {
		http.Error(w, "state mismatch", http.StatusBadRequest)
		return
	}
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		http.Error(w, "sign-in was refused: "+errParam, http.StatusForbidden)
		return
	}

	identity, err := a.provider.Exchange(r.Context(), r.URL.Query().Get("code"), hs.Verifier, hs.Nonce)
	if err != nil {
		http.Error(w, "could not complete sign-in", http.StatusBadGateway)
		return
	}

	token, _, err := a.sessions.Create(r.Context(), identity.Sub, identity.Email)
	if err != nil {
		http.Error(w, "could not create a session", http.StatusInternalServerError)
		return
	}

	// The handshake cookie has done its job.
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: "", Path: "/", MaxAge: -1})
	http.SetCookie(w, &http.Cookie{
		Name:     session.CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   a.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(a.sessions.TTL().Seconds()),
	})

	// Back to the page the SPA serves.
	http.Redirect(w, r, "/", http.StatusFound)
}

// Session answers who is signed in, or 401.
func (a *Auth) Session(w http.ResponseWriter, r *http.Request) {
	user, ok := a.user(r)
	if !ok {
		http.Error(w, "not signed in", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"email": user.Email})
}

// SignOut revokes the session and clears the cookie.
func (a *Auth) SignOut(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(session.CookieName); err == nil {
		_ = a.sessions.Revoke(r.Context(), cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: session.CookieName, Value: "", Path: "/", MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

// Require wraps a handler so it only runs for a signed-in request, and puts the
// user in the context.
func (a *Auth) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := a.user(r)
		if !ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"not signed in"}`))
			return
		}
		next.ServeHTTP(w, r.WithContext(withUser(r.Context(), user)))
	})
}

func (a *Auth) user(r *http.Request) (session.User, bool) {
	cookie, err := r.Cookie(session.CookieName)
	if err != nil || cookie.Value == "" {
		return session.User{}, false
	}
	user, err := a.sessions.Lookup(r.Context(), cookie.Value)
	if err != nil {
		return session.User{}, false
	}
	return user, true
}

type userKey struct{}

func withUser(ctx context.Context, u session.User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

// UserFrom returns the signed-in user the guard put in the context.
func UserFrom(ctx context.Context) (session.User, bool) {
	u, ok := ctx.Value(userKey{}).(session.User)
	return u, ok
}
