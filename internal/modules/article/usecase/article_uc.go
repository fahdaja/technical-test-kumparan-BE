package usecase

import (
	"context"
	"encoding/base64"
	"log"
	"strings"
	"time"

	entities "article-service/internal/modules/article/domain"
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
)

type ArticleListInput struct {
	Query  string
	Author string
	Limit  int
	Cursor string
}

type ArticleListOutput struct {
	Data       []entities.Article `json:"data"`
	NextCursor string             `json:"next_cursor,omitempty"`
}

type ArticleUsecase struct {
	articleRepo entities.ArticleRepo
	authorRepo  entities.AuthorRepo
	searchRepo  entities.ArticleSearchRepo
}

func NewArticleUsecase(articleRepo entities.ArticleRepo, authorRepo entities.AuthorRepo) *ArticleUsecase {
	return &ArticleUsecase{
		articleRepo: articleRepo,
		authorRepo:  authorRepo,
	}
}

func (uc *ArticleUsecase) WithSearchRepo(searchRepo entities.ArticleSearchRepo) *ArticleUsecase {
	uc.searchRepo = searchRepo
	return uc
}

func (uc *ArticleUsecase) CreateArticle(ctx context.Context, authorID, title, body string) (*entities.Article, error) {
	article, err := entities.NewArticle(authorID, title, body)
	if err != nil {
		return nil, entities.ErrEmptyInput
	}

	author, err := uc.authorRepo.GetByID(ctx, authorID)
	if err != nil || author == nil {
		return nil, entities.ErrAuthorNotFound
	}

	if err := uc.articleRepo.Create(ctx, article); err != nil {
		return nil, err
	}

	if uc.searchRepo != nil {
		if err := uc.searchRepo.Index(ctx, article, author.Name); err != nil {
			log.Printf("warning: gagal index artikel %s ke Elasticsearch: %v", article.ID, err)
		}
	}

	return article, nil
}

func (uc *ArticleUsecase) GetArticleByID(ctx context.Context, id string) (*entities.Article, error) {
	article, err := uc.articleRepo.GetByID(ctx, id)
	if err != nil || article == nil || article.ID == "" {
		return nil, entities.ErrArticleNotFound
	}
	return article, nil
}

func (uc *ArticleUsecase) ListArticles(ctx context.Context, input ArticleListInput) (*ArticleListOutput, error) {
	limit := input.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}

	filter := entities.ArticleFilter{
		Query:  strings.TrimSpace(input.Query),
		Author: strings.TrimSpace(input.Author),
		Limit:  limit + 1, // fetch +1 untuk deteksi apakah masih ada halaman berikutnya
	}

	if input.Cursor != "" {
		createdAt, id, err := decodeCursor(input.Cursor)
		if err != nil {
			return nil, entities.ErrInvalidCursor
		}
		filter.CursorCreatedAt = &createdAt
		filter.CursorID = id
	}

	var (
		articles []entities.Article
		err      error
	)
	if uc.searchRepo != nil && filter.Query != "" {
		articles, err = uc.searchRepo.Search(ctx, filter)
		if err != nil {
			log.Printf("warning: pencarian Elasticsearch gagal, fallback ke PostgreSQL: %v", err)
			articles, err = uc.articleRepo.FindAll(ctx, filter)
		}
	} else {
		articles, err = uc.articleRepo.FindAll(ctx, filter)
	}
	if err != nil {
		return nil, err
	}

	var nextCursor string
	if len(articles) > limit {
		articles = articles[:limit]
		last := articles[limit-1]
		nextCursor = encodeCursor(last.CreatedAt, last.ID)
	}

	if articles == nil {
		articles = []entities.Article{}
	}

	return &ArticleListOutput{
		Data:       articles,
		NextCursor: nextCursor,
	}, nil
}

func encodeCursor(createdAt time.Time, id string) string {
	raw := createdAt.UTC().Format(time.RFC3339Nano) + "|" + id
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(cursor string) (time.Time, string, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, "", err
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 || parts[1] == "" {
		return time.Time{}, "", entities.ErrInvalidCursor
	}
	t, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, "", err
	}
	return t, parts[1], nil
}

func (uc *ArticleUsecase) CreateAuthor(ctx context.Context, id, name string) (*entities.Author, error) {
	author, err := entities.NewAuthor(id, name)
	if err != nil {
		return nil, entities.ErrEmptyInput
	}

	if author.ID == "" {
		return nil, entities.ErrEmptyInput
	}

	if err := uc.authorRepo.Create(ctx, author); err != nil {
		return nil, err
	}

	return author, nil
}

func (uc *ArticleUsecase) GetByID(ctx context.Context, id string) (*entities.Author, error){
	author, err := uc.authorRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if author == nil || author.ID == "" {
		return nil, entities.ErrAuthorNotFound
	}
	return author, nil
}

func (uc * ArticleUsecase) FindByName(ctx context.Context, query string, name string) (*entities.Author, error) {
	author, err := uc.authorRepo.FindByName(ctx, query, name)
	if err != nil {
		return nil, err
	}
	if author == nil || author.Name == "" {
		return nil, entities.ErrAuthorNotFound
	}
	return author, nil
}

func (uc *ArticleUsecase) FindAll(ctx context.Context, author string) ([]entities.Author, error){
	authors, err := uc.authorRepo.FindAll(ctx, author)
	if err != nil {
		return nil, err
	}
	if authors == nil {
		return []entities.Author{}, nil
	}
	return authors, nil
}