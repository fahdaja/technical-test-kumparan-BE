package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	articlehttp "article-service/internal/modules/article/delivery/http"
	"article-service/internal/modules/article/repository/elasticsearch"
	"article-service/internal/modules/article/repository/postgres"
	"article-service/internal/modules/article/usecase"
	"article-service/internal/platform/database"
	"article-service/internal/platform/search"

	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Printf("File .env tidak ditemukan, menggunakan environment sistem: %v", err)
	}

	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}

	dbURL := os.Getenv("DATABASE_URL")
	db, err := database.NewPostgres(dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// Dependency Injection: Repository -> Usecase -> HTTP Handler
	articleRepo := postgres.NewArticlePostgresRepo(db)
	authorRepo := postgres.NewAuthorPostgresRepo(db)
	articleUC := usecase.NewArticleUsecase(articleRepo, authorRepo)

	// Optional Elasticsearch integration for keyword search (falls back to PostgreSQL if unavailable)
	if esURL := os.Getenv("ELASTICSEARCH_URL"); esURL != "" {
		esIndex := os.Getenv("ELASTICSEARCH_INDEX")
		esClient, err := search.NewElasticsearch(esURL, esIndex)
		if err != nil {
			log.Printf("warning: Elasticsearch tidak aktif (%v), menggunakan PostgreSQL FTS", err)
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := esClient.EnsureIndex(ctx); err != nil {
				log.Printf("warning: gagal inisialisasi index Elasticsearch: %v", err)
			} else {
				articleUC.WithSearchRepo(elasticsearch.NewArticleElasticsearchRepo(esClient))
				fmt.Printf("Berhasil terhubung ke Elasticsearch (%s, index: %s)!\n", esClient.BaseURL, esClient.Index)
			}
			cancel()
		}
	}

	articleHandler := articlehttp.NewArticleHandler(articleUC)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	articleHandler.RegisterRoutes(mux)

	addr := ":" + port
	fmt.Printf("Berhasil terhubung ke PostgreSQL! Server berjalan di http://localhost%s\n", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("Server gagal berjalan: %v", err)
	}
}
