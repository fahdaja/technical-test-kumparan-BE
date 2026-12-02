# Article Service

Lightweight backend article service written in **Go** using standard `net/http` and **PostgreSQL** with raw SQL (`database/sql` + `pgx/v5`, no ORM).

## Architecture

Structured with Clean Architecture so business logic stays independent from HTTP transport and storage details:

```text
cmd/
  api/main.go                                   # Entrypoint & dependency wiring
  seeder/main.go                                # 1M+ article bulk seeder (pgx CopyFrom)
internal/
  platform/
    database/postgres.go                        # PostgreSQL connection pool setup
    search/elasticsearch.go                     # Elasticsearch REST client & index mapping
  modules/article/
    domain/                                     # Entities, sentinel errors, repository interfaces
    usecase/                                    # Business logic, keyset pagination, unit tests
    repository/
      postgres/                                 # Raw SQL PostgreSQL repositories
      elasticsearch/                            # Elasticsearch indexing & search repository
    delivery/http/                              # REST handlers & HTTP tests
```

## API Endpoints

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/health` | Health check |
| `POST` | `/articles` | Create a new article (`author_id`, `title`, `body`) |
| `GET` | `/articles` | List articles sorted newest first (`created_at DESC, id DESC`). Optional query params: `query`, `author`, `limit` (default 20, max 100), `cursor` |
| `GET` | `/articles/{id}` | Retrieve a single article by ID |
| `POST` | `/authors` | Create a new author (`id`, `name`) |
| `GET` | `/authors` | List authors (optional `?author=` name filter) |
| `GET` | `/authors/{id}` | Retrieve a single author by ID |

### Example Requests

```bash
# Create article
curl -X POST http://localhost:8080/articles \
  -H "Content-Type: application/json" \
  -d '{"author_id":"<author-id>","title":"Cloud Computing Indonesia","body":"Scaling backend services."}'

# List newest articles with keyword search, author name filter, and cursor pagination
curl "http://localhost:8080/articles?query=cloud&author=Andi+Wijaya&limit=20"
```

## Design Decisions for Production Constraints

1. **Volume (~50M rows, ~200k/day growth) & Keyset Pagination**
   - Uses **keyset (cursor) pagination** on `(created_at DESC, id DESC)` backed by composite index `idx_articles_created_at_id` instead of `OFFSET`, avoiding linear row scans on deep pages.
   - At 50M+ scale, `articles` can be range-partitioned monthly by `created_at` with zero API changes.
2. **Skewed Authors (30% syndication author vs. long-tail <100 articles)**
   - Composite index `idx_articles_author_created_id ON articles(author_id, created_at DESC, id DESC)` allows PostgreSQL to satisfy both the 30% syndication author and long-tail authors via an index scan that stops after `LIMIT` rows without sorting 300k+ rows in memory.
3. **Non-Unique Author Names**
   - **Decision:** `GET /articles?author=<name>` resolves **all** matching `authors.id` values via `SELECT id FROM authors WHERE name = $1` (indexed by `idx_authors_name`) and returns articles authored by any of those IDs (`author_id = $1` when unique, `author_id IN (...)` when multiple IDs share the same name). Returning all matches avoids silently hiding articles belonging to another author with the same name.
4. **Mixed Language Content (Indonesian, English, or Mixed in One Article)**
   - **Elasticsearch (primary keyword search when `ELASTICSEARCH_URL` is configured):** indexes `title` and `body` with the language-agnostic `standard` analyzer, filters `author_name` via `keyword` (naturally matching all author IDs sharing the same name), and paginates with `search_after` on `[created_at, id]`.
   - **PostgreSQL FTS (automatic fallback):** uses a stored generated `TSVECTOR` column (`search_tsv`) with PostgreSQL's language-agnostic `'simple'` configuration indexed by a **GIN** index (`idx_articles_search_tsv`), queried via `websearch_to_tsquery('simple', $1)`.
   - Neither `'standard'` nor `'simple'` applies English-only stemming that would corrupt Indonesian words.
5. **Article Edits (`title` & `body` updated, `created_at` immutable)**
   - Because `search_tsv` is a PostgreSQL `GENERATED ALWAYS ... STORED` column, any `UPDATE articles SET title = ..., body = ...` automatically updates `search_tsv` and its GIN index atomically in the same transaction while leaving `created_at` untouched.
6. **Read-Heavy (100:1) & Bursty Traffic**
   - Uses bounded PostgreSQL connection pooling (`SetMaxOpenConns`, `SetMaxIdleConns`, `SetConnMaxLifetime`) and index-only/index-backed queries.
   - For production bursts, read replicas and a short-TTL cache (e.g. Redis) keyed by `(query, author, cursor, limit)` with singleflight deduplication can be placed in front of `ListArticles`.

## Running Locally

### 1. Start PostgreSQL (via Docker Compose or local Postgres)
```bash
docker compose up -d postgres
```

### 2. Seed 1,000,000 Articles
Ensure `.env` has `DATABASE_URL` configured, then run:
```bash
go run ./cmd/seeder -recreate
```
Default seeder parameters:
- `1,000,000` articles (`-total=1000000`)
- `15,000` authors (`-authors=15000`): 1 dominant author (`Kumparan Syndication`) holding **30%** (300,000 articles), duplicate author names (`Andi Wijaya`, `Siti Rahma`, `Alex Morgan`), and long-tail authors averaging ~47 articles each
- Mixed Indonesian (~35%), English (~35%), and mixed ID+EN within a single article (~30%)

### 3. Run API Server
```bash
go run ./cmd/api
```

### 4. Run Unit & Handler Tests
```bash
go test -v ./internal/modules/article/usecase ./internal/modules/article/delivery/http
```

---

## Mandatory Submission Artifacts

### 1. Real Query Plans (`EXPLAIN (ANALYZE, BUFFERS)`)

- **Machine specs:**
  - **CPU:** 12th Gen Intel(R) Core(TM) i5-1235U (12 logical CPUs)
  - **RAM:** 16 GB (15 GiB usable)
  - **Disk:** 512 GB NVMe SSD (`Micron_2450_MTFDKBA512TFK`)
  - **OS:** Fedora Linux (x86_64)
  - **PostgreSQL:** PostgreSQL 17 (local/docker)
- **Row counts:** `authors = 15,000`, `articles = 1,000,000` (dominant author `Kumparan Syndication` = `300,000` articles / 30%; long-tail authors average ~47 articles each; duplicate author names present).

#### 1.1 Unfiltered List (Newest First) — `0.217 ms`
```sql
EXPLAIN (ANALYZE, BUFFERS)
SELECT id, author_id, title, body, created_at
FROM articles
ORDER BY created_at DESC, id DESC
LIMIT 21;
```
```text
 Limit  (cost=0.42..13.41 rows=21 width=433) (actual time=0.023..0.206 rows=21 loops=1)
   Buffers: shared hit=24
   ->  Index Scan using idx_articles_created_at_id on articles  (cost=0.42..618277.07 rows=1000000 width=433) (actual time=0.022..0.204 rows=21 loops=1)
         Buffers: shared hit=24
 Planning:
   Buffers: shared hit=30
 Planning Time: 0.155 ms
 Execution Time: 0.217 ms
```

#### 1.2 Author Filter on Large (30%) Author (`Kumparan Syndication`) — `0.183 ms`
```sql
EXPLAIN (ANALYZE, BUFFERS)
SELECT id, author_id, title, body, created_at
FROM articles
WHERE author_id = '63d80ab6-452f-4dc3-bc9e-81e17fda234a'
ORDER BY created_at DESC, id DESC
LIMIT 21;
```
```text
 Limit  (cost=0.55..42.28 rows=21 width=433) (actual time=0.057..0.174 rows=21 loops=1)
   Buffers: shared hit=21 read=5
   ->  Index Scan using idx_articles_author_created_id on articles  (cost=0.55..589525.94 rows=296700 width=433) (actual time=0.057..0.172 rows=21 loops=1)
         Index Cond: (author_id = '63d80ab6-452f-4dc3-bc9e-81e17fda234a'::text)
         Buffers: shared hit=21 read=5
 Planning Time: 0.058 ms
 Execution Time: 0.183 ms
```

#### 1.3 Author Filter on Long-Tail Author (`Andi Wijaya`, single ID) — `0.212 ms`
```sql
EXPLAIN (ANALYZE, BUFFERS)
SELECT id, author_id, title, body, created_at
FROM articles
WHERE author_id = 'a55ed3ca-8268-4d34-b0d7-dbab638e2aac'
ORDER BY created_at DESC, id DESC
LIMIT 21;
```
```text
 Limit  (cost=0.55..86.16 rows=21 width=433) (actual time=0.047..0.199 rows=21 loops=1)
   Buffers: shared hit=22 read=3
   ->  Index Scan using idx_articles_author_created_id on articles  (cost=0.55..212.54 rows=52 width=433) (actual time=0.046..0.197 rows=21 loops=1)
         Index Cond: (author_id = 'a55ed3ca-8268-4d34-b0d7-dbab638e2aac'::text)
         Buffers: shared hit=22 read=3
 Planning Time: 0.042 ms
 Execution Time: 0.212 ms
```

#### 1.4 Keyword Query (`cloud indonesia`, Mixed ID + EN) — `22.843 ms`
```sql
EXPLAIN (ANALYZE, BUFFERS)
SELECT id, author_id, title, body, created_at
FROM articles
WHERE search_tsv @@ websearch_to_tsquery('simple', 'cloud indonesia')
ORDER BY created_at DESC, id DESC
LIMIT 21;
```
```text
 Limit  (cost=0.42..1738.83 rows=21 width=433) (actual time=0.040..22.829 rows=21 loops=1)
   Buffers: shared hit=5304
   ->  Index Scan using idx_articles_created_at_id on articles  (cost=0.42..620777.07 rows=7499 width=433) (actual time=0.040..22.824 rows=21 loops=1)
         Filter: (search_tsv @@ '''cloud'' & ''indonesia'''::tsquery)
         Rows Removed by Filter: 5237
         Buffers: shared hit=5304
 Planning:
   Buffers: shared hit=29
 Planning Time: 0.304 ms
 Execution Time: 22.843 ms
```
> **Observation:** For high-frequency terms (`~7,500` matching rows) combined with `ORDER BY created_at DESC LIMIT 21`, PostgreSQL's planner intentionally chose an ordered scan on `idx_articles_created_at_id` (stopping after 21 matches) instead of a GIN bitmap scan + full sort. For rarer keywords with low selectivity, the planner switches to `idx_articles_search_tsv` (GIN). At 50M rows, offloading full-text search to a dedicated search engine (e.g. Elasticsearch/OpenSearch) eliminates this trade-off for both common and rare terms.

### 2. AI Usage & Real AI Failure

- **How AI was used:**
  - Learning Go fundamentals and tooling (Go module setup, `alternatives` conflict between `gccgo` Go 1.18 and Go 1.26, interfaces, variable declarations, blank imports).
  - Designing the Clean Architecture module layout (`domain`, `usecase`, `repository/postgres`, `delivery/http`, `cmd/api`, `cmd/seeder`).
  - Assisting with boilerplate for HTTP handlers, raw SQL repository queries, unit/handler tests, Docker setup, and the 1,000,000-row PostgreSQL `CopyFrom` seeder.
- **Real AI failure encountered:**
  - **Prompt:** Asked the AI to generate a 1,000,000-article seeder with mixed Indonesian/English content where one author holds 30% of articles and the rest are randomized.
  - **AI's initial answer:** Generated a seeder with `1,000` authors where every author name had a unique numeric suffix (`"%s %s %d"`), only generated pure-Indonesian or pure-English articles (never mixed within a single article), used `UUID` column types, and only created single-column indexes (`articles(author_id)` and `articles(created_at DESC)`).
  - **Evidence it was a poor fit for the constraints:** When auditing against the assessment's production constraints:
    1. `700,000 / 999` averaged **~700 articles per author**, violating the long-tail constraint (*most with fewer than 100 articles each*).
    2. Unique numeric suffixes meant **zero duplicate author names**, failing the *non-unique author names* requirement.
    3. Single-column indexes could not efficiently serve both `WHERE author_id = $1 ORDER BY created_at DESC, id DESC LIMIT 21` (especially for the 30% skewed author) and mixed-language full-text search.
  - **What I did instead:** Updated `cmd/seeder/main.go` and `migrations/001_create_tables.up.sql` to use `15,000` authors (~47 articles/long-tail author), explicit duplicate author name groups (`Andi Wijaya`, `Siti Rahma`, `Alex Morgan`), 30% mixed ID+EN articles within a single article, `TEXT` IDs matching the schema, a generated `search_tsv` column with `'simple'` config + GIN index, and composite indexes `(created_at DESC, id DESC)` and `(author_id, created_at DESC, id DESC)` — verified with the `EXPLAIN (ANALYZE, BUFFERS)` plans above (~0.18–0.22 ms for unfiltered, 30% author, and long-tail author queries).
- **AI session links (optional):** *(attach exported chat session link if desired)*
