package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/saxeum/app1/internal/domain/snippet"
)

// Snippets is the slice of the service the transport needs. It is declared here,
// where it is consumed, so a handler test can pass a fake and the transport does
// not import the Postgres package to reach the real one.
type Snippets interface {
	List(ctx context.Context) ([]snippet.Snippet, error)
	Get(ctx context.Context, id int64) (snippet.Snippet, error)
	Create(ctx context.Context, in snippet.New) (snippet.Snippet, error)
	Delete(ctx context.Context, id int64) error
}

// Service implements StrictServerInterface. The generated interface is the
// contract: a documented status code with no branch here is a compile error, and
// a branch returning an undocumented code does not type-check.
type Service struct {
	snippets Snippets
	log      *slog.Logger
}

func New(snippets Snippets, log *slog.Logger) *Service {
	return &Service{snippets: snippets, log: log}
}

func (s *Service) ListSnippets(ctx context.Context, _ ListSnippetsRequestObject) (ListSnippetsResponseObject, error) {
	items, err := s.snippets.List(ctx)
	if err != nil {
		return nil, s.internal("list snippets", err)
	}
	return ListSnippets200JSONResponse(toAPI(items)), nil
}

func (s *Service) CreateSnippet(ctx context.Context, request CreateSnippetRequestObject) (CreateSnippetResponseObject, error) {
	if request.Body == nil {
		return CreateSnippet400JSONResponse{Error: "request body is required"}, nil
	}

	created, err := s.snippets.Create(ctx, snippet.New{
		Title:         request.Body.Title,
		Content:       request.Body.Content,
		ExpiresInDays: request.Body.ExpiresInDays,
	})
	if err != nil {
		var invalid *snippet.ValidationError
		if errors.As(err, &invalid) {
			return CreateSnippet422JSONResponse{Errors: invalid.Fields}, nil
		}
		return nil, s.internal("create snippet", err)
	}

	location := fmt.Sprintf("/api/snippet/%d", created.ID)
	return CreateSnippet201JSONResponse{
		Body:    toAPIOne(created),
		Headers: CreateSnippet201ResponseHeaders{Location: &location},
	}, nil
}

func (s *Service) GetSnippet(ctx context.Context, request GetSnippetRequestObject) (GetSnippetResponseObject, error) {
	one, err := s.snippets.Get(ctx, int64(request.Id))
	if errors.Is(err, snippet.ErrNotFound) {
		return GetSnippet404JSONResponse{Error: "snippet not found"}, nil
	}
	if err != nil {
		return nil, s.internal("get snippet", err)
	}
	return GetSnippet200JSONResponse(toAPIOne(one)), nil
}

func (s *Service) DeleteSnippet(ctx context.Context, request DeleteSnippetRequestObject) (DeleteSnippetResponseObject, error) {
	err := s.snippets.Delete(ctx, int64(request.Id))
	if errors.Is(err, snippet.ErrNotFound) {
		return DeleteSnippet404JSONResponse{Error: "snippet not found"}, nil
	}
	if err != nil {
		return nil, s.internal("delete snippet", err)
	}
	return DeleteSnippet204Response{}, nil
}

// internal logs the cause and returns an opaque error, so the generated handler
// answers 500 with a body that does not name it.
func (s *Service) internal(op string, err error) error {
	s.log.Error("request failed", "op", op, "err", err)
	return err
}

func toAPIOne(item snippet.Snippet) Snippet {
	return Snippet{
		ID:      item.ID,
		Title:   item.Title,
		Content: item.Content,
		Created: item.Created.UTC().Round(time.Microsecond),
		Expires: item.Expires.UTC().Round(time.Microsecond),
	}
}

// toAPI returns an allocated slice: a nil slice marshals to null, and the
// contract says the list is an array.
func toAPI(items []snippet.Snippet) []Snippet {
	out := make([]Snippet, 0, len(items))
	for _, item := range items {
		out = append(out, toAPIOne(item))
	}
	return out
}
