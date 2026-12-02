package entities 

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type Author struct {
	ID   string `json:"id" db:"id"`
	Name string `json:"name" db:"name"`
}

type Article struct {
	ID        string    `json:"id" db:"id"`
	AuthorID  string    `json:"author_id" db:"author_id"`
	Title     string    `json:"title" db:"title"`
	Body      string    `json:"body" db:"body"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

func NewArticle(authorID string, title string, body string) (*Article, error) {
	if authorID == "" {
		return nil, errors.New("authorID tidak boleh kosong")
	}

	if title == "" {
		return nil, errors.New("Judul tidak boleh kosong")
	}

	if body == "" {
		return nil, errors.New("Isi artikel tidak boleh kosong")
	}
	now := time.Now()
	
	return &Article{
		ID: uuid.NewString(),
		AuthorID: authorID,
		Title:      title,
		Body:     body,
		CreatedAt: now,
	}, nil

}

func NewAuthor(id string,  name string) (*Author, error){
	if id == "" {
		return nil, errors.New("Id tidak boleh kosong")
	}

	if name == "" {
		return nil, errors.New("Nama tidak boleh kosong")
	}

	return &Author{
		ID: uuid.NewString(),
		Name: name,
	}, nil
}