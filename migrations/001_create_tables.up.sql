CREATE TABLE IF NOT EXISTS authors (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS articles (
    id TEXT PRIMARY KEY,
    author_id TEXT NOT NULL REFERENCES authors(id),
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    search_tsv TSVECTOR GENERATED ALWAYS AS (
        to_tsvector('simple', coalesce(title, '') || ' ' || coalesce(body, ''))
    ) STORED
);

CREATE INDEX IF NOT EXISTS idx_authors_name
    ON authors (name);

CREATE INDEX IF NOT EXISTS idx_articles_created_at_id
    ON articles (created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_articles_author_created_id
    ON articles (author_id, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_articles_search_tsv
    ON articles USING GIN (search_tsv);
