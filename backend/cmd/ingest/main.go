// Command ingest reads the Markdown files of a folder, generates embeddings and
// replaces that base in pgvector. The base name is the folder name without accents.
//
//	go run ./cmd/ingest -dir ../docs/agro
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"assistenterag/internal/openai"
	"assistenterag/internal/store"
)

func main() {
	dir := flag.String("dir", "", "pasta com os arquivos .md (ex.: ../docs/agro)")
	base := flag.String("base", "", "nome da base (padrão: nome da pasta sem acentos)")
	flag.Parse()
	if *dir == "" {
		log.Fatal("uso: ingest -dir ../docs/agro")
	}
	if *base == "" {
		*base = BaseName(*dir)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	chunks, err := readDocs(*dir)
	if err != nil {
		log.Fatal(err)
	}
	if len(chunks) == 0 {
		log.Fatalf("nenhum arquivo .md em %s", *dir)
	}

	ai, err := openai.NewFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Title + "\n" + c.Content
	}
	embeddings, err := ai.Embed(ctx, texts)
	if err != nil {
		log.Fatal(err)
	}
	for i := range chunks {
		chunks[i].Embedding = embeddings[i]
	}

	db, err := store.New(ctx, dbURL())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := db.EnsureSchema(ctx); err != nil {
		log.Fatal(err)
	}
	if err := db.ReplaceBase(ctx, *base, chunks); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("base %q: %d trechos ingeridos de %s\n", *base, len(chunks), *dir)
}

// readDocs parses files in the format:
//
//	# Título
//	Fonte: origem do documento
//	texto...
func readDocs(dir string) ([]store.Chunk, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)

	var chunks []store.Chunk
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		c := store.Chunk{Title: filepath.Base(f), Source: "não informada"}
		var body []string
		for _, line := range strings.Split(string(raw), "\n") {
			t := strings.TrimSpace(line)
			switch {
			case strings.HasPrefix(t, "# "):
				c.Title = strings.TrimPrefix(t, "# ")
			case strings.HasPrefix(t, "Fonte:"):
				c.Source = strings.TrimSpace(strings.TrimPrefix(t, "Fonte:"))
			case t != "":
				body = append(body, t)
			}
		}
		c.Content = strings.Join(body, " ")
		if c.Content != "" {
			chunks = append(chunks, c)
		}
	}
	return chunks, nil
}

func BaseName(dir string) string {
	name := strings.ToLower(filepath.Base(filepath.Clean(dir)))
	r := strings.NewReplacer("ç", "c", "ã", "a", "á", "a", "â", "a", "à", "a",
		"é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u")
	return r.Replace(name)
}

func dbURL() string {
	if v := os.Getenv("DATABASE_URL"); v != "" {
		return v
	}
	return "postgres://rag:rag@localhost:5432/rag?sslmode=disable"
}
