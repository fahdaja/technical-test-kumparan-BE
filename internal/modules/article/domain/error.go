package entities

import "errors"

var (

	ErrArticleNotFound =  errors.New("Artikel tidak ditemukan")
	ErrAuthorNotFound = errors.New("Author tidak ditemukan")

	ErrEmptyInput    = errors.New("Input tidak boleh kosong")
	ErrInvalidCursor = errors.New("Cursor tidak valid")
)