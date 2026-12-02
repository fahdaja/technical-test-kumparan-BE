package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	entities "article-service/internal/modules/article/domain"
	"article-service/internal/modules/article/usecase"
)

type ArticleHandler struct {
	uc *usecase.ArticleUsecase
}

func NewArticleHandler(uc *usecase.ArticleUsecase) *ArticleHandler {
	return &ArticleHandler{uc: uc}
}

func (h *ArticleHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /articles", h.CreateArticle)
	mux.HandleFunc("GET /articles", h.ListArticles)
	mux.HandleFunc("GET /articles/{id}", h.GetArticleByID)

	mux.HandleFunc("POST /authors", h.CreateAuthor)
	mux.HandleFunc("GET /authors", h.ListAuthors)
	mux.HandleFunc("GET /authors/{id}", h.GetAuthorByID)
}

type createArticleRequest struct {
	AuthorID string `json:"author_id"`
	Title    string `json:"title"`
	Body     string `json:"body"`
}

func (h *ArticleHandler) CreateArticle(w http.ResponseWriter, r *http.Request) {
	var req createArticleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	article, err := h.uc.CreateArticle(r.Context(), req.AuthorID, req.Title, req.Body)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, article)
}

func (h *ArticleHandler) ListArticles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	var limit int
	if rawLimit := q.Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid limit parameter"})
			return
		}
		limit = parsed
	}

	result, err := h.uc.ListArticles(r.Context(), usecase.ArticleListInput{
		Query:  q.Get("query"),
		Author: q.Get("author"),
		Limit:  limit,
		Cursor: q.Get("cursor"),
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (h *ArticleHandler) GetArticleByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	article, err := h.uc.GetArticleByID(r.Context(), id)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, article)
}

type createAuthorRequest struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (h *ArticleHandler) CreateAuthor(w http.ResponseWriter, r *http.Request) {
	var req createAuthorRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	author, err := h.uc.CreateAuthor(r.Context(), req.ID, req.Name)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, author)
}

func (h *ArticleHandler) ListAuthors(w http.ResponseWriter, r *http.Request) {
	author := r.URL.Query().Get("author")

	authors, err := h.uc.FindAll(r.Context(), author)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, authors)
}

func (h *ArticleHandler) GetAuthorByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	author, err := h.uc.GetByID(r.Context(), id)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, author)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeDomainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, entities.ErrEmptyInput), errors.Is(err, entities.ErrInvalidCursor):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, entities.ErrArticleNotFound), errors.Is(err, entities.ErrAuthorNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
}
