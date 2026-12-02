package elasticsearch

import (
	"context"
	"fmt"
	"net/http"
	"time"

	entities "article-service/internal/modules/article/domain"
	"article-service/internal/platform/search"
)

type articleElasticsearchRepo struct {
	client *search.ElasticsearchClient
}

func NewArticleElasticsearchRepo(client *search.ElasticsearchClient) entities.ArticleSearchRepo {
	return &articleElasticsearchRepo{client: client}
}

type articleDocument struct {
	ID         string    `json:"id"`
	AuthorID   string    `json:"author_id"`
	AuthorName string    `json:"author_name"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}

func (r *articleElasticsearchRepo) Index(ctx context.Context, article *entities.Article, authorName string) error {
	doc := articleDocument{
		ID:         article.ID,
		AuthorID:   article.AuthorID,
		AuthorName: authorName,
		Title:      article.Title,
		Body:       article.Body,
		CreatedAt:  article.CreatedAt.UTC(),
	}
	path := fmt.Sprintf("/%s/_doc/%s", r.client.Index, article.ID)
	return r.client.DoJSON(ctx, http.MethodPut, path, doc, nil)
}

type esSearchResponse struct {
	Hits struct {
		Hits []struct {
			Source articleDocument `json:"_source"`
		} `json:"hits"`
	} `json:"hits"`
}

func (r *articleElasticsearchRepo) Search(ctx context.Context, filter entities.ArticleFilter) ([]entities.Article, error) {
	must := make([]any, 0)
	filters := make([]any, 0)

	if filter.Query != "" {
		must = append(must, map[string]any{
			"multi_match": map[string]any{
				"query":    filter.Query,
				"fields":   []string{"title^2", "body"},
				"operator": "and",
			},
		})
	}

	if filter.Author != "" {
		filters = append(filters, map[string]any{
			"term": map[string]any{
				"author_name": filter.Author,
			},
		})
	}

	boolQuery := map[string]any{}
	if len(must) > 0 {
		boolQuery["must"] = must
	}
	if len(filters) > 0 {
		boolQuery["filter"] = filters
	}

	var query any
	if len(boolQuery) == 0 {
		query = map[string]any{"match_all": map[string]any{}}
	} else {
		query = map[string]any{"bool": boolQuery}
	}

	size := filter.Limit
	if size <= 0 {
		size = 20
	}

	body := map[string]any{
		"size":  size,
		"query": query,
		"sort": []any{
			map[string]any{"created_at": map[string]any{"order": "desc"}},
			map[string]any{"id": map[string]any{"order": "desc"}},
		},
	}

	if filter.CursorCreatedAt != nil && filter.CursorID != "" {
		body["search_after"] = []any{
			filter.CursorCreatedAt.UTC().UnixMilli(),
			filter.CursorID,
		}
	}

	var resp esSearchResponse
	path := fmt.Sprintf("/%s/_search", r.client.Index)
	if err := r.client.DoJSON(ctx, http.MethodPost, path, body, &resp); err != nil {
		return nil, err
	}

	articles := make([]entities.Article, 0, len(resp.Hits.Hits))
	for _, hit := range resp.Hits.Hits {
		src := hit.Source
		articles = append(articles, entities.Article{
			ID:        src.ID,
			AuthorID:  src.AuthorID,
			Title:     src.Title,
			Body:      src.Body,
			CreatedAt: src.CreatedAt,
		})
	}
	return articles, nil
}
