package entities

import (
	"context"
	"time"
)

type ArticleFilter struct {
	Query           string
	Author          string
	Limit           int
	CursorCreatedAt *time.Time
	CursorID        string
}

type ArticleRepo interface {
	Create(ctx context.Context, article *Article) error
	GetByID(ctx context.Context, id string) (*Article, error)
	FindAll(ctx context.Context, filter ArticleFilter) ([]Article, error)
}

type ArticleSearchRepo interface {
	Index(ctx context.Context, article *Article, authorName string) error
	Search(ctx context.Context, filter ArticleFilter) ([]Article, error)
}

type AuthorRepo interface {
	Create(ctx context.Context, author *Author) error
	GetByID(ctx context.Context, id string) (*Author, error)
	FindByName(ctx context.Context, query string, name string) (*Author, error)
	FindAll(ctx context.Context, author string) ([]Author, error)
}