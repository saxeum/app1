package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/saxeum/app1/internal/domain/snippet"
	"github.com/saxeum/app1/internal/service"
	"github.com/saxeum/app1/internal/testutil"
)

func newHandler(t *testing.T, repo *testutil.SnippetRepo) http.Handler {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	strict := NewStrictHandler(New(service.NewSnippets(repo), log), nil)
	return HandlerWithOptions(strict, StdHTTPServerOptions{})
}

func TestListReturnsAnArrayNotNull(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler(t, testutil.NewSnippetRepo()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/snippet", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Errorf("body = %s, want []", body)
	}
}

func TestCreateGetDelete(t *testing.T) {
	handler := newHandler(t, testutil.NewSnippetRepo())

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/snippet",
		strings.NewReader(`{"title":"first","content":"hello","expiresInDays":7}`))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201 (body %s)", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Location"); got != "/api/snippet/1" {
		t.Errorf("Location = %q, want /api/snippet/1", got)
	}
	var created Snippet
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("body is not a Snippet: %v", err)
	}
	if created.ID != 1 || created.Title != "first" {
		t.Errorf("created = %+v, want id 1 title first", created)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/snippet/1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, want 200", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/snippet/1", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/snippet/1", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("second delete status = %d, want 404", rec.Code)
	}
}

func TestCreateReportsEveryBadFieldAtOnce(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/snippet", strings.NewReader(`{"title":"","content":"","expiresInDays":0}`))
	req.Header.Set("Content-Type", "application/json")
	newHandler(t, testutil.NewSnippetRepo()).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (body %s)", rec.Code, rec.Body)
	}
	var invalid ValidationError
	if err := json.Unmarshal(rec.Body.Bytes(), &invalid); err != nil {
		t.Fatalf("body is not a ValidationError: %v", err)
	}
	for _, field := range []string{"title", "content", "expiresInDays"} {
		if _, ok := invalid.Errors[field]; !ok {
			t.Errorf("errors = %v, want an entry for %s", invalid.Errors, field)
		}
	}
}

func TestGetMissingIs404(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler(t, testutil.NewSnippetRepo(snippet.Snippet{ID: 1})).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/snippet/99", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}
