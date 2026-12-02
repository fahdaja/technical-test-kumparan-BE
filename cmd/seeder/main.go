package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

type authorSeed struct {
	ID   string
	Name string
}

var (
	firstNamesID = []string{
		"Budi", "Siti", "Andi", "Dewi", "Rizky", "Putri", "Agus", "Nadia", "Fajar", "Rina",
		"Dimas", "Ayu", "Hendra", "Lestari", "Yoga", "Indah", "Bagus", "Wulan", "Arif", "Tari",
		"Reza", "Fitri", "Bayu", "Citra", "Eko", "Maya", "Galih", "Ratna", "Ilham", "Sari",
	}
	lastNamesID = []string{
		"Santoso", "Pratama", "Wijaya", "Kusuma", "Saputra", "Hidayat", "Nugroho", "Ramadhan", "Permata", "Utami",
		"Setiawan", "Wibowo", "Siregar", "Hakim", "Mahendra", "Puspita", "Gunawan", "Kurniawan", "Laksana", "Mulyani",
	}
	firstNamesEN = []string{
		"Alex", "Emma", "Liam", "Olivia", "Noah", "Sophia", "Ethan", "Mia", "Lucas", "Amelia",
		"Daniel", "Harper", "James", "Evelyn", "Henry", "Grace", "Owen", "Chloe", "Ryan", "Zoe",
	}
	lastNamesEN = []string{
		"Carter", "Bennett", "Morgan", "Reed", "Parker", "Collins", "Hayes", "Brooks", "Foster", "Ward",
		"Turner", "Cooper", "Mitchell", "Stewart", "Morris", "Rogers", "Cook", "Bailey", "Rivera", "Price",
	}

	// Indonesian article vocabulary
	idTopics = []string{
		"Teknologi Cloud", "Kecerdasan Buatan", "Ekonomi Digital", "Startup Indonesia", "Energi Terbarukan",
		"Sepak Bola Nasional", "Kuliner Nusantara", "Kesehatan Mental", "Transportasi Publik", "Keamanan Siber",
		"Pasar Modal", "Pendidikan Tinggi", "Pariwisata Bali", "Inovasi Fintech", "Arsitektur Microservices",
		"Pertanian Modern", "Industri Kreatif", "Ekosistem Kendaraan Listrik", "Kebijakan Fiskal", "Perdagangan Global",
	}
	idTitleTemplates = []string{
		"Perkembangan %s di Indonesia Tahun %d: Peluang dan Tantangan",
		"Mengapa %s Menjadi Fokus Utama Pelaku Industri Saat Ini",
		"Strategi Jitu Menghadapi Perubahan %s di Era Modern",
		"Analisis Mendalam: Dampak %s Terhadap Pertumbuhan Nasional",
		"Panduan Lengkap Memahami %s untuk Pemula dan Praktisi",
		"Tren Terbaru %s yang Wajib Diketahui di Tahun %d",
		"Bagaimana %s Mengubah Cara Kerja Masyarakat Indonesia",
		"Masa Depan %s: Prediksi Pakar dan Arah Kebijakan",
	}
	idBodyParagraphs = []string{
		"Transformasi digital mendorong percepatan inovasi di berbagai sektor strategis nasional.",
		"Para pelaku industri menilai kolaborasi antara pemerintah, akademisi, dan swasta menjadi kunci keberhasilan jangka panjang.",
		"Berdasarkan riset terbaru, adopsi teknologi meningkat signifikan terutama di kota-kota besar dan kawasan penyangga.",
		"Tantangan terbesar saat ini adalah memastikan pemerataan infrastruktur serta peningkatan kualitas sumber daya manusia.",
		"Dengan tata kelola yang transparan dan berbasis data, efisiensi operasional dapat ditingkatkan secara berkelanjutan.",
		"Pengamat memperkirakan tren positif ini akan terus berlanjut seiring meningkatnya investasi dan kepercayaan publik.",
		"Berbagai inisiatif lokal mulai menunjukkan hasil nyata dalam memperkuat daya saing di tingkat regional.",
		"Masyarakat diharapkan dapat beradaptasi dengan cepat agar mampu memanfaatkan peluang baru yang muncul.",
	}

	// English article vocabulary
	enTopics = []string{
		"Cloud Computing", "Artificial Intelligence", "Distributed Systems", "Global Economy", "Clean Energy",
		"Cybersecurity", "Backend Engineering", "Financial Technology", "Data Architecture", "Modern Healthcare",
		"Electric Vehicles", "Open Source Software", "Remote Work Culture", "Machine Learning", "Search Engines",
		"Sustainable Cities", "E-Commerce Growth", "Mobile Development", "Quantum Computing", "Digital Media",
	}
	enTitleTemplates = []string{
		"The Future of %s in %d: Key Trends and Insights",
		"How %s Is Reshaping Modern Industries Worldwide",
		"A Practical Guide to Scaling %s for High Performance",
		"Why %s Matters More Than Ever for Engineering Teams",
		"Inside %s: Challenges, Breakthroughs, and Best Practices",
		"Understanding %s: Lessons Learned from Production Systems",
		"Top Innovations in %s You Should Watch in %d",
		"Breaking Down %s: Opportunities and Risks Ahead",
	}
	enBodyParagraphs = []string{
		"Rapid technological shifts are redefining how organizations design, build, and operate resilient systems at scale.",
		"Industry leaders emphasize that strong engineering fundamentals and observability remain critical for long-term reliability.",
		"Recent benchmarks highlight major gains in throughput and latency when teams optimize storage and indexing pipelines.",
		"Despite rapid adoption, security, compliance, and cost efficiency continue to be top priorities for decision makers.",
		"Cross-functional collaboration enables teams to iterate faster while maintaining high standards of software quality.",
		"Analysts expect sustained momentum as enterprises invest heavily in automation and real-time analytics.",
		"Practical case studies show that incremental improvements often outperform large, risky architectural rewrites.",
		"Looking ahead, adaptability and continuous learning will determine which organizations stay competitive.",
	}

	// Mixed Indonesian + English templates (single article containing both languages)
	mixedTitleTemplates = []string{
		"Panduan Scaling %s untuk %s di Tahun %d",
		"Implementasi %s pada %s: Best Practices dan Studi Kasus",
		"Bagaimana %s Mempercepat Pertumbuhan %s di Era Digital",
		"Optimasi Performa %s dan %s untuk High Traffic",
	}
)

// articleBatchSource implements pgx.CopyFromSource to stream rows with minimal memory.
type articleBatchSource struct {
	count        int
	idx          int
	rng          *rand.Rand
	authors      []authorSeed
	dominantLeft *int
	otherLeft    *int
	idCount      *int
	enCount      *int
	mixedCount   *int
	baseTime     time.Time
	twoYearsSec  int64
	currentRow   []any
}

func (s *articleBatchSource) Next() bool {
	if s.idx >= s.count {
		return false
	}
	s.idx++

	// Exact 30% dominant author distribution, randomly interleaved across all rows.
	remaining := *s.dominantLeft + *s.otherLeft
	var authorID string
	if *s.dominantLeft > 0 && s.rng.Intn(remaining) < *s.dominantLeft {
		authorID = s.authors[0].ID
		*s.dominantLeft--
	} else {
		authorID = s.authors[1+s.rng.Intn(len(s.authors)-1)].ID
		*s.otherLeft--
	}

	// ~35% Indonesian, ~35% English, ~30% Mixed ID+EN within a single article.
	var title, body string
	langPick := s.rng.Intn(100)
	switch {
	case langPick < 35:
		title, body = generateIndonesianArticle(s.rng)
		*s.idCount++
	case langPick < 70:
		title, body = generateEnglishArticle(s.rng)
		*s.enCount++
	default:
		title, body = generateMixedArticle(s.rng)
		*s.mixedCount++
	}

	createdAt := s.baseTime.Add(-time.Duration(s.rng.Int63n(s.twoYearsSec)) * time.Second)
	s.currentRow = []any{
		uuid.NewString(),
		authorID,
		title,
		body,
		createdAt,
	}
	return true
}

func (s *articleBatchSource) Values() ([]any, error) {
	return s.currentRow, nil
}

func (s *articleBatchSource) Err() error {
	return nil
}

func generateIndonesianArticle(rng *rand.Rand) (string, string) {
	topic := idTopics[rng.Intn(len(idTopics))]
	tmpl := idTitleTemplates[rng.Intn(len(idTitleTemplates))]
	year := 2024 + rng.Intn(3)

	var title string
	if tmpl == idTitleTemplates[0] || tmpl == idTitleTemplates[5] {
		title = fmt.Sprintf(tmpl, topic, year)
	} else {
		title = fmt.Sprintf(tmpl, topic)
	}

	p1 := idBodyParagraphs[rng.Intn(len(idBodyParagraphs))]
	p2 := idBodyParagraphs[rng.Intn(len(idBodyParagraphs))]
	body := fmt.Sprintf("Topik %s menjadi sorotan utama. %s %s", topic, p1, p2)
	return title, body
}

func generateEnglishArticle(rng *rand.Rand) (string, string) {
	topic := enTopics[rng.Intn(len(enTopics))]
	tmpl := enTitleTemplates[rng.Intn(len(enTitleTemplates))]
	year := 2024 + rng.Intn(3)

	var title string
	if tmpl == enTitleTemplates[0] || tmpl == enTitleTemplates[6] {
		title = fmt.Sprintf(tmpl, topic, year)
	} else {
		title = fmt.Sprintf(tmpl, topic)
	}

	p1 := enBodyParagraphs[rng.Intn(len(enBodyParagraphs))]
	p2 := enBodyParagraphs[rng.Intn(len(enBodyParagraphs))]
	body := fmt.Sprintf("Focus on %s continues to grow. %s %s", topic, p1, p2)
	return title, body
}

func generateMixedArticle(rng *rand.Rand) (string, string) {
	enTopic := enTopics[rng.Intn(len(enTopics))]
	idTopic := idTopics[rng.Intn(len(idTopics))]
	tmpl := mixedTitleTemplates[rng.Intn(len(mixedTitleTemplates))]
	year := 2024 + rng.Intn(3)

	var title string
	if tmpl == mixedTitleTemplates[0] {
		title = fmt.Sprintf(tmpl, enTopic, idTopic, year)
	} else {
		title = fmt.Sprintf(tmpl, enTopic, idTopic)
	}

	pID := idBodyParagraphs[rng.Intn(len(idBodyParagraphs))]
	pEN := enBodyParagraphs[rng.Intn(len(enBodyParagraphs))]
	body := fmt.Sprintf("Pembahasan %s dan %s semakin relevan. %s %s", enTopic, idTopic, pID, pEN)
	return title, body
}

func generateAuthors(rng *rand.Rand, totalAuthors int) ([]authorSeed, []string) {
	authors := make([]authorSeed, totalAuthors)

	// Author[0]: syndication / dominant author owning 30% of all articles.
	authors[0] = authorSeed{
		ID:   uuid.NewString(),
		Name: "Kumparan Syndication",
	}

	// Create several distinct author IDs sharing the exact same name
	// to satisfy the non-unique author name constraint.
	duplicateGroups := []struct {
		name  string
		count int
	}{
		{name: "Andi Wijaya", count: 5},
		{name: "Siti Rahma", count: 4},
		{name: "Alex Morgan", count: 3},
	}

	duplicateNames := make([]string, 0, len(duplicateGroups))
	idx := 1
	for _, g := range duplicateGroups {
		if idx >= totalAuthors {
			break
		}
		duplicateNames = append(duplicateNames, g.name)
		for c := 0; c < g.count && idx < totalAuthors; c++ {
			authors[idx] = authorSeed{
				ID:   uuid.NewString(),
				Name: g.name,
			}
			idx++
		}
	}

	// Remaining long-tail authors with randomized Indonesian & English names.
	for ; idx < totalAuthors; idx++ {
		var name string
		if idx%2 == 0 {
			name = fmt.Sprintf("%s %s %d",
				firstNamesID[rng.Intn(len(firstNamesID))],
				lastNamesID[rng.Intn(len(lastNamesID))],
				idx,
			)
		} else {
			name = fmt.Sprintf("%s %s %d",
				firstNamesEN[rng.Intn(len(firstNamesEN))],
				lastNamesEN[rng.Intn(len(lastNamesEN))],
				idx,
			)
		}
		authors[idx] = authorSeed{
			ID:   uuid.NewString(),
			Name: name,
		}
	}

	return authors, duplicateNames
}

func ensureSchema(ctx context.Context, conn *pgx.Conn, recreate bool) error {
	if recreate {
		if _, err := conn.Exec(ctx, `DROP TABLE IF EXISTS articles, authors CASCADE`); err != nil {
			return err
		}
	}

	schemaSQL := `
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

	ALTER TABLE articles
		ADD COLUMN IF NOT EXISTS search_tsv TSVECTOR GENERATED ALWAYS AS (
			to_tsvector('simple', coalesce(title, '') || ' ' || coalesce(body, ''))
		) STORED;
	`
	_, err := conn.Exec(ctx, schemaSQL)
	return err
}

func ensureIndexesAndAnalyze(ctx context.Context, conn *pgx.Conn) error {
	indexSQL := `
	CREATE INDEX IF NOT EXISTS idx_authors_name ON authors(name);
	CREATE INDEX IF NOT EXISTS idx_articles_created_at_id ON articles(created_at DESC, id DESC);
	CREATE INDEX IF NOT EXISTS idx_articles_author_created_id ON articles(author_id, created_at DESC, id DESC);
	CREATE INDEX IF NOT EXISTS idx_articles_search_tsv ON articles USING GIN (search_tsv);
	ANALYZE authors;
	ANALYZE articles;
	`
	_, err := conn.Exec(ctx, indexSQL)
	return err
}

func main() {
	totalArticles := flag.Int("total", 1_000_000, "Total jumlah artikel yang akan di-seed")
	totalAuthors := flag.Int("authors", 15_000, "Total jumlah author (default 15.000 agar long-tail < 100 artikel/author)")
	batchSize := flag.Int("batch", 50_000, "Jumlah baris per batch COPY")
	truncate := flag.Bool("truncate", false, "Kosongkan tabel articles dan authors sebelum seeding")
	recreate := flag.Bool("recreate", false, "Drop dan buat ulang tabel authors & articles sebelum seeding")
	flag.Parse()

	if *totalAuthors < 2 {
		log.Fatal("Jumlah authors minimal 2 (1 author dominan + minimal 1 author lainnya)")
	}
	if *totalArticles <= 0 || *batchSize <= 0 {
		log.Fatal("total dan batch harus lebih besar dari 0")
	}

	if err := godotenv.Load(); err != nil {
		log.Printf("File .env tidak ditemukan, menggunakan environment sistem: %v", err)
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL tidak ditemukan atau belum diatur")
	}

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		log.Fatalf("Gagal terhubung ke PostgreSQL: %v", err)
	}
	defer conn.Close(ctx)

	startTime := time.Now()
	fmt.Println("Memastikan schema tabel authors dan articles siap...")
	if err := ensureSchema(ctx, conn, *recreate); err != nil {
		log.Fatalf("Gagal membuat schema: %v", err)
	}

	if *truncate && !*recreate {
		fmt.Println("Mengosongkan tabel articles dan authors...")
		if _, err := conn.Exec(ctx, "TRUNCATE TABLE articles, authors CASCADE"); err != nil {
			log.Fatalf("Gagal truncate tabel: %v", err)
		}
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	// 1. Seed Authors menggunakan COPY
	fmt.Printf("Menyisipkan %d authors...\n", *totalAuthors)
	authors, duplicateNames := generateAuthors(rng, *totalAuthors)
	authorRows := make([][]any, len(authors))
	for i, a := range authors {
		authorRows[i] = []any{a.ID, a.Name}
	}
	if _, err := conn.CopyFrom(
		ctx,
		pgx.Identifier{"authors"},
		[]string{"id", "name"},
		pgx.CopyFromRows(authorRows),
	); err != nil {
		log.Fatalf("Gagal seeding authors: %v", err)
	}

	// 2. Seed Articles menggunakan streaming COPY per batch
	dominantTarget := (*totalArticles * 30) / 100
	dominantLeft := dominantTarget
	otherLeft := *totalArticles - dominantTarget
	idCount := 0
	enCount := 0
	mixedCount := 0

	baseTime := time.Now().UTC()
	const twoYearsSec = int64(2 * 365 * 24 * 3600)

	fmt.Printf("Mulai seeding %d artikel (Author dominan: %d artikel / 30%%, Author long-tail: %d artikel / 70%%)...\n",
		*totalArticles, dominantTarget, otherLeft)

	inserted := 0
	for inserted < *totalArticles {
		currentBatch := *batchSize
		if *totalArticles-inserted < currentBatch {
			currentBatch = *totalArticles - inserted
		}

		src := &articleBatchSource{
			count:        currentBatch,
			rng:          rng,
			authors:      authors,
			dominantLeft: &dominantLeft,
			otherLeft:    &otherLeft,
			idCount:      &idCount,
			enCount:      &enCount,
			mixedCount:   &mixedCount,
			baseTime:     baseTime,
			twoYearsSec:  twoYearsSec,
		}

		n, err := conn.CopyFrom(
			ctx,
			pgx.Identifier{"articles"},
			[]string{"id", "author_id", "title", "body", "created_at"},
			src,
		)
		if err != nil {
			log.Fatalf("Gagal seeding batch artikel pada baris ke-%d: %v", inserted, err)
		}

		inserted += int(n)
		fmt.Printf("Progress: %d / %d artikel (%.1f%%) - %s\n",
			inserted, *totalArticles, float64(inserted)/float64(*totalArticles)*100, time.Since(startTime).Round(time.Millisecond))
	}

	// 3. Buat semua index setelah bulk insert + jalankan ANALYZE
	fmt.Println("Membuat index (B-Tree & GIN) serta menjalankan ANALYZE...")
	if err := ensureIndexesAndAnalyze(ctx, conn); err != nil {
		log.Fatalf("Gagal membuat index: %v", err)
	}

	sampleLongTail := authors[len(authors)-1]
	fmt.Println("\n=== Seeding Selesai ===")
	fmt.Printf("Total durasi           : %s\n", time.Since(startTime).Round(time.Millisecond))
	fmt.Printf("Total authors          : %d\n", len(authors))
	fmt.Printf("Total articles         : %d\n", inserted)
	fmt.Printf("Author dominan (30%%)   : %s (ID: %s) -> %d artikel\n", authors[0].Name, authors[0].ID, dominantTarget)
	fmt.Printf("Author long-tail (70%%) : %d author (~%.1f artikel/author), contoh: %s (ID: %s)\n",
		len(authors)-1, float64(inserted-dominantTarget)/float64(len(authors)-1), sampleLongTail.Name, sampleLongTail.ID)
	fmt.Printf("Nama author duplikat   : %v\n", duplicateNames)
	fmt.Printf("Bahasa Indonesia       : %d artikel (%.1f%%)\n", idCount, float64(idCount)/float64(inserted)*100)
	fmt.Printf("Bahasa Inggris         : %d artikel (%.1f%%)\n", enCount, float64(enCount)/float64(inserted)*100)
	fmt.Printf("Campuran ID + EN       : %d artikel (%.1f%%)\n", mixedCount, float64(mixedCount)/float64(inserted)*100)
}
