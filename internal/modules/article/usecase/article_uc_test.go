package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	entities "article-service/internal/modules/article/domain"
)

type mockArticleRepo struct {
	createFn  func(ctx context.Context, article *entities.Article) error
	getByIDFn func(ctx context.Context, id string) (*entities.Article, error)
	findAllFn func(ctx context.Context, filter entities.ArticleFilter) ([]entities.Article, error)
}

func (m *mockArticleRepo) Create(ctx context.Context, article *entities.Article) error {
	if m.createFn != nil {
		return m.createFn(ctx, article)
	}
	return nil
}

func (m *mockArticleRepo) GetByID(ctx context.Context, id string) (*entities.Article, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, entities.ErrArticleNotFound
}

func (m *mockArticleRepo) FindAll(ctx context.Context, filter entities.ArticleFilter) ([]entities.Article, error) {
	if m.findAllFn != nil {
		return m.findAllFn(ctx, filter)
	}
	return []entities.Article{}, nil
}

type mockAuthorRepo struct {
	createFn     func(ctx context.Context, author *entities.Author) error
	getByIDFn    func(ctx context.Context, id string) (*entities.Author, error)
	findByNameFn func(ctx context.Context, query string, name string) (*entities.Author, error)
	findAllFn    func(ctx context.Context, author string) ([]entities.Author, error)
}

func (m *mockAuthorRepo) Create(ctx context.Context, author *entities.Author) error {
	if m.createFn != nil {
		return m.createFn(ctx, author)
	}
	return nil
}

func (m *mockAuthorRepo) GetByID(ctx context.Context, id string) (*entities.Author, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, entities.ErrAuthorNotFound
}

func (m *mockAuthorRepo) FindByName(ctx context.Context, query string, name string) (*entities.Author, error) {
	if m.findByNameFn != nil {
		return m.findByNameFn(ctx, query, name)
	}
	return nil, entities.ErrAuthorNotFound
}

func (m *mockAuthorRepo) FindAll(ctx context.Context, author string) ([]entities.Author, error) {
	if m.findAllFn != nil {
		return m.findAllFn(ctx, author)
	}
	return []entities.Author{}, nil
}

func TestCreateArticle(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		var saved *entities.Article
		articleRepo := &mockArticleRepo{
			createFn: func(ctx context.Context, article *entities.Article) error {
				saved = article
				return nil
			},
		}
		authorRepo := &mockAuthorRepo{
			getByIDFn: func(ctx context.Context, id string) (*entities.Author, error) {
				return &entities.Author{ID: id, Name: "Andi Wijaya"}, nil
			},
		}

		uc := NewArticleUsecase(articleRepo, authorRepo)
		got, err := uc.CreateArticle(ctx, "author-1", "Judul Artikel", "Isi artikel")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if saved == nil || got.ID == "" {
			t.Fatalf("expected article to be saved with generated ID")
		}
		if got.AuthorID != "author-1" || got.Title != "Judul Artikel" {
			t.Fatalf("unexpected article payload: %+v", got)
		}
	})

	t.Run("empty input returns ErrEmptyInput", func(t *testing.T) {
		uc := NewArticleUsecase(&mockArticleRepo{}, &mockAuthorRepo{})
		_, err := uc.CreateArticle(ctx, "author-1", "", "Body")
		if !errors.Is(err, entities.ErrEmptyInput) {
			t.Fatalf("expected ErrEmptyInput, got %v", err)
		}
	})

	t.Run("unknown author returns ErrAuthorNotFound", func(t *testing.T) {
		uc := NewArticleUsecase(&mockArticleRepo{}, &mockAuthorRepo{})
		_, err := uc.CreateArticle(ctx, "missing-author", "Title", "Body")
		if !errors.Is(err, entities.ErrAuthorNotFound) {
			t.Fatalf("expected ErrAuthorNotFound, got %v", err)
		}
	})
}

func TestListArticles(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	t.Run("trims filters, caps limit, and builds next cursor", func(t *testing.T) {
		var receivedFilter entities.ArticleFilter
		articleRepo := &mockArticleRepo{
			findAllFn: func(ctx context.Context, filter entities.ArticleFilter) ([]entities.Article, error) {
				receivedFilter = filter
				// Return limit+1 (3) items when requested limit is 2.
				return []entities.Article{
					{ID: "a-3", AuthorID: "u-1", Title: "Third", CreatedAt: now},
					{ID: "a-2", AuthorID: "u-1", Title: "Second", CreatedAt: now.Add(-time.Minute)},
					{ID: "a-1", AuthorID: "u-1", Title: "First", CreatedAt: now.Add(-2 * time.Minute)},
				}, nil
			},
		}

		uc := NewArticleUsecase(articleRepo, &mockAuthorRepo{})
		res, err := uc.ListArticles(ctx, ArticleListInput{
			Query:  "  cloud computing  ",
			Author: "  Andi Wijaya  ",
			Limit:  2,
		})
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if receivedFilter.Query != "cloud computing" {
			t.Fatalf("expected trimmed query, got %q", receivedFilter.Query)
		}
		if receivedFilter.Author != "Andi Wijaya" {
			t.Fatalf("expected trimmed author, got %q", receivedFilter.Author)
		}
		if receivedFilter.Limit != 3 {
			t.Fatalf("expected repo limit=3 (limit+1), got %d", receivedFilter.Limit)
		}
		if len(res.Data) != 2 {
			t.Fatalf("expected 2 articles, got %d", len(res.Data))
		}
		if res.NextCursor == "" {
			t.Fatalf("expected non-empty next cursor")
		}

		// Verify cursor decodes back into the last returned article's (CreatedAt, ID).
		decodedTime, decodedID, err := decodeCursor(res.NextCursor)
		if err != nil {
			t.Fatalf("failed to decode next cursor: %v", err)
		}
		if decodedID != "a-2" || !decodedTime.Equal(now.Add(-time.Minute)) {
			t.Fatalf("unexpected decoded cursor: time=%v id=%q", decodedTime, decodedID)
		}
	})

	t.Run("invalid cursor returns ErrInvalidCursor", func(t *testing.T) {
		uc := NewArticleUsecase(&mockArticleRepo{}, &mockAuthorRepo{})
		_, err := uc.ListArticles(ctx, ArticleListInput{Cursor: "not-valid-base64!!!"})
		if !errors.Is(err, entities.ErrInvalidCursor) {
			t.Fatalf("expected ErrInvalidCursor, got %v", err)
		}
	})

	t.Run("empty result returns non-nil empty slice", func(t *testing.T) {
		articleRepo := &mockArticleRepo{
			findAllFn: func(ctx context.Context, filter entities.ArticleFilter) ([]entities.Article, error) {
				return nil, nil
			},
		}
		uc := NewArticleUsecase(articleRepo, &mockAuthorRepo{})
		res, err := uc.ListArticles(ctx, ArticleListInput{})
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if res.Data == nil || len(res.Data) != 0 {
			t.Fatalf("expected non-nil empty slice, got %#v", res.Data)
		}
		if res.NextCursor != "" {
			t.Fatalf("expected empty next cursor, got %q", res.NextCursor)
		}
	})
}

func TestGetArticleByID(t *testing.T) {
	ctx := context.Background()

	t.Run("found", func(t *testing.T) {
		articleRepo := &mockArticleRepo{
			getByIDFn: func(ctx context.Context, id string) (*entities.Article, error) {
				return &entities.Article{ID: id, Title: "Found"}, nil
			},
		}
		uc := NewArticleUsecase(articleRepo, &mockAuthorRepo{})
		got, err := uc.GetArticleByID(ctx, "art-1")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if got.ID != "art-1" {
			t.Fatalf("expected ID art-1, got %q", got.ID)
		}
	})

	t.Run("not found", func(t *testing.T) {
		uc := NewArticleUsecase(&mockArticleRepo{}, &mockAuthorRepo{})
		_, err := uc.GetArticleByID(ctx, "missing")
		if !errors.Is(err, entities.ErrArticleNotFound) {
			t.Fatalf("expected ErrArticleNotFound, got %v", err)
		}
	})
}

type mockSearchRepo struct {
	indexFn  func(ctx context.Context, article *entities.Article, authorName string) error
	searchFn func(ctx context.Context, filter entities.ArticleFilter) ([]entities.Article, error)
}

func (m *mockSearchRepo) Index(ctx context.Context, article *entities.Article, authorName string) error {
	if m.indexFn != nil {
		return m.indexFn(ctx, article, authorName)
	}
	return nil
}

func (m *mockSearchRepo) Search(ctx context.Context, filter entities.ArticleFilter) ([]entities.Article, error) {
	if m.searchFn != nil {
		return m.searchFn(ctx, filter)
	}
	return []entities.Article{}, nil
}

func TestElasticsearchIntegrationAndFallback(t *testing.T) {
	ctx := context.Background()

	t.Run("CreateArticle indexes into Elasticsearch", func(t *testing.T) {
		var indexedAuthor string
		searchRepo := &mockSearchRepo{
			indexFn: func(ctx context.Context, article *entities.Article, authorName string) error {
				indexedAuthor = authorName
				return nil
			},
		}
		authorRepo := &mockAuthorRepo{
			getByIDFn: func(ctx context.Context, id string) (*entities.Author, error) {
				return &entities.Author{ID: id, Name: "Andi Wijaya"}, nil
			},
		}

		uc := NewArticleUsecase(&mockArticleRepo{}, authorRepo).WithSearchRepo(searchRepo)
		if _, err := uc.CreateArticle(ctx, "auth-1", "ES Title", "ES Body"); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if indexedAuthor != "Andi Wijaya" {
			t.Fatalf("expected Elasticsearch index call with author Andi Wijaya, got %q", indexedAuthor)
		}
	})

	t.Run("ListArticles uses Elasticsearch for keyword query and falls back to Postgres on error", func(t *testing.T) {
		esCalled := false
		pgFallbackCalled := false

		searchRepo := &mockSearchRepo{
			searchFn: func(ctx context.Context, filter entities.ArticleFilter) ([]entities.Article, error) {
				esCalled = true
				return nil, errors.New("es timeout")
			},
		}
		articleRepo := &mockArticleRepo{
			findAllFn: func(ctx context.Context, filter entities.ArticleFilter) ([]entities.Article, error) {
				pgFallbackCalled = true
				return []entities.Article{{ID: "pg-1", Title: "Fallback"}}, nil
			},
		}

		uc := NewArticleUsecase(articleRepo, &mockAuthorRepo{}).WithSearchRepo(searchRepo)
		res, err := uc.ListArticles(ctx, ArticleListInput{Query: "cloud"})
		if err != nil {
			t.Fatalf("expected no error on fallback, got %v", err)
		}
		if !esCalled || !pgFallbackCalled {
			t.Fatalf("expected esCalled=true and pgFallbackCalled=true, got es=%v pg=%v", esCalled, pgFallbackCalled)
		}
		if len(res.Data) != 1 || res.Data[0].ID != "pg-1" {
			t.Fatalf("unexpected fallback result: %+v", res.Data)
		}
	})
}
