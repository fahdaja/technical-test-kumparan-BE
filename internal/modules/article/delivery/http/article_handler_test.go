package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	entities "article-service/internal/modules/article/domain"
	"article-service/internal/modules/article/usecase"
)

type stubArticleRepo struct {
	articles []entities.Article
}

func (s *stubArticleRepo) Create(ctx context.Context, article *entities.Article) error {
	s.articles = append(s.articles, *article)
	return nil
}

func (s *stubArticleRepo) GetByID(ctx context.Context, id string) (*entities.Article, error) {
	for _, a := range s.articles {
		if a.ID == id {
			copy := a
			return &copy, nil
		}
	}
	return nil, entities.ErrArticleNotFound
}

func (s *stubArticleRepo) FindAll(ctx context.Context, filter entities.ArticleFilter) ([]entities.Article, error) {
	return s.articles, nil
}

type stubAuthorRepo struct {
	authors map[string]entities.Author
}

func (s *stubAuthorRepo) Create(ctx context.Context, author *entities.Author) error {
	s.authors[author.ID] = *author
	return nil
}

func (s *stubAuthorRepo) GetByID(ctx context.Context, id string) (*entities.Author, error) {
	a, ok := s.authors[id]
	if !ok {
		return nil, entities.ErrAuthorNotFound
	}
	return &a, nil
}

func (s *stubAuthorRepo) FindByName(ctx context.Context, query string, name string) (*entities.Author, error) {
	return nil, entities.ErrAuthorNotFound
}

func (s *stubAuthorRepo) FindAll(ctx context.Context, author string) ([]entities.Author, error) {
	return nil, nil
}

func TestArticleHandlerEndpoints(t *testing.T) {
	articleRepo := &stubArticleRepo{
		articles: []entities.Article{
			{
				ID:        "art-1",
				AuthorID:  "auth-1",
				Title:     "Cloud Native Indonesia",
				Body:      "Scaling Go services",
				CreatedAt: time.Now().UTC(),
			},
		},
	}
	authorRepo := &stubAuthorRepo{
		authors: map[string]entities.Author{
			"auth-1": {ID: "auth-1", Name: "Andi Wijaya"},
		},
	}

	uc := usecase.NewArticleUsecase(articleRepo, authorRepo)
	h := NewArticleHandler(uc)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	t.Run("POST /articles returns 201", func(t *testing.T) {
		body := bytes.NewBufferString(`{"author_id":"auth-1","title":"New Title","body":"New Body"}`)
		req := httptest.NewRequest(http.MethodPost, "/articles", body)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("GET /articles returns 200 with data array", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/articles?query=cloud&author=Andi+Wijaya&limit=10", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}

		var out usecase.ArticleListOutput
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("invalid json response: %v", err)
		}
		if len(out.Data) == 0 {
			t.Fatalf("expected non-empty article list")
		}
	})

	t.Run("GET /articles with invalid limit returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/articles?limit=abc", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})
}
