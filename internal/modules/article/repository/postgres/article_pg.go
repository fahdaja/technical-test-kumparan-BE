package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	entities "article-service/internal/modules/article/domain"
)

type articlePostgresRepo struct {
	db *sql.DB
}

func NewArticlePostgresRepo(db *sql.DB) entities.ArticleRepo {
	return &articlePostgresRepo{db: db}
}

func (r *articlePostgresRepo) Create(ctx context.Context, article *entities.Article) error {
	const query = `
		INSERT INTO articles (id, author_id, title, body, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`
	_, err := r.db.ExecContext(ctx, query,
		article.ID,
		article.AuthorID,
		article.Title,
		article.Body,
		article.CreatedAt,
	)
	return err
}

func (r *articlePostgresRepo) GetByID(ctx context.Context, id string) (*entities.Article, error) {
	const query = `
		SELECT id, author_id, title, body, created_at
		FROM articles
		WHERE id = $1
	`
	var a entities.Article
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&a.ID,
		&a.AuthorID,
		&a.Title,
		&a.Body,
		&a.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, entities.ErrArticleNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *articlePostgresRepo) FindAll(ctx context.Context, filter entities.ArticleFilter) ([]entities.Article, error) {
	var (
		conditions []string
		args       []any
		argPos     = 1
	)

	// 1. Filter by author name -> resolve all matching author IDs (handles non-unique author names).
	if filter.Author != "" {
		authorIDs, err := r.findAuthorIDsByName(ctx, filter.Author)
		if err != nil {
			return nil, err
		}
		if len(authorIDs) == 0 {
			return []entities.Article{}, nil
		}

		if len(authorIDs) == 1 {
			conditions = append(conditions, fmt.Sprintf("author_id = $%d", argPos))
			args = append(args, authorIDs[0])
			argPos++
		} else {
			placeholders := make([]string, len(authorIDs))
			for i, id := range authorIDs {
				placeholders[i] = fmt.Sprintf("$%d", argPos)
				args = append(args, id)
				argPos++
			}
			conditions = append(conditions, fmt.Sprintf("author_id IN (%s)", strings.Join(placeholders, ", ")))
		}
	}

	// 2. Keyword search across title & body using language-agnostic 'simple' full-text search.
	if filter.Query != "" {
		conditions = append(conditions, fmt.Sprintf("search_tsv @@ websearch_to_tsquery('simple', $%d)", argPos))
		args = append(args, filter.Query)
		argPos++
	}

	// 3. Keyset / cursor pagination (newest first: created_at DESC, id DESC).
	if filter.CursorCreatedAt != nil && filter.CursorID != "" {
		conditions = append(conditions, fmt.Sprintf("(created_at, id) < ($%d, $%d)", argPos, argPos+1))
		args = append(args, *filter.CursorCreatedAt, filter.CursorID)
		argPos += 2
	}

	var sb strings.Builder
	sb.WriteString("SELECT id, author_id, title, body, created_at FROM articles")
	if len(conditions) > 0 {
		sb.WriteString(" WHERE ")
		sb.WriteString(strings.Join(conditions, " AND "))
	}
	sb.WriteString(" ORDER BY created_at DESC, id DESC")

	if filter.Limit > 0 {
		sb.WriteString(fmt.Sprintf(" LIMIT $%d", argPos))
		args = append(args, filter.Limit)
	}

	rows, err := r.db.QueryContext(ctx, sb.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	articles := make([]entities.Article, 0)
	for rows.Next() {
		var a entities.Article
		if err := rows.Scan(&a.ID, &a.AuthorID, &a.Title, &a.Body, &a.CreatedAt); err != nil {
			return nil, err
		}
		articles = append(articles, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return articles, nil
}

func (r *articlePostgresRepo) findAuthorIDsByName(ctx context.Context, name string) ([]string, error) {
	const query = `SELECT id FROM authors WHERE name = $1`
	rows, err := r.db.QueryContext(ctx, query, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}

type authorPostgresRepo struct {
	db *sql.DB
}

func NewAuthorPostgresRepo(db *sql.DB) entities.AuthorRepo {
	return &authorPostgresRepo{db: db}
}

func (r *authorPostgresRepo) Create(ctx context.Context, author *entities.Author) error {
	const query = `
		INSERT INTO authors (id, name)
		VALUES ($1, $2)
	`
	_, err := r.db.ExecContext(ctx, query, author.ID, author.Name)
	return err
}

func (r *authorPostgresRepo) GetByID(ctx context.Context, id string) (*entities.Author, error) {
	const query = `
		SELECT id, name
		FROM authors
		WHERE id = $1
	`
	var a entities.Author
	err := r.db.QueryRowContext(ctx, query, id).Scan(&a.ID, &a.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, entities.ErrAuthorNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *authorPostgresRepo) FindByName(ctx context.Context, query string, name string) (*entities.Author, error) {
	const sqlQuery = `
		SELECT id, name
		FROM authors
		WHERE name = $1
		LIMIT 1
	`
	var a entities.Author
	err := r.db.QueryRowContext(ctx, sqlQuery, name).Scan(&a.ID, &a.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, entities.ErrAuthorNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *authorPostgresRepo) FindAll(ctx context.Context, author string) ([]entities.Author, error) {
	var (
		rows *sql.Rows
		err  error
	)

	if author != "" {
		rows, err = r.db.QueryContext(ctx,
			`SELECT id, name FROM authors WHERE name = $1 ORDER BY id LIMIT 100`,
			author,
		)
	} else {
		rows, err = r.db.QueryContext(ctx,
			`SELECT id, name FROM authors ORDER BY id LIMIT 100`,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	authors := make([]entities.Author, 0)
	for rows.Next() {
		var a entities.Author
		if err := rows.Scan(&a.ID, &a.Name); err != nil {
			return nil, err
		}
		authors = append(authors, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return authors, nil
}
