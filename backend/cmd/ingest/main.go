// Command ingest reads the Markdown files of a folder, generates embeddings and
// replaces that base in pgvector. The base name is the folder name without accents.
//
// An optional base.json in the folder sets the label, company, support channel and
// suggested questions shown in the UI. Without it, sensible defaults are used.
//
// With -root, every subfolder becomes a base and bases whose folder no longer exists
// are deleted, so the database mirrors the root folder.
//
//	go run ./cmd/ingest -dir ../docs/agro
//	go run ./cmd/ingest -root ../docs
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"contexta/internal/openai"
	"contexta/internal/store"
)

const defaultChannel = "canal oficial de atendimento da empresa"

func main() {
	dir := flag.String("dir", "", "pasta com os arquivos .md (ex.: ../docs/agro)")
	root := flag.String("root", "", "pasta com uma subpasta por base (ex.: ../docs)")
	base := flag.String("base", "", "nome da base (padrão: nome da pasta sem acentos)")
	flag.Parse()
	if (*dir == "") == (*root == "") {
		log.Fatal("uso: ingest -dir ../docs/agro  ou  ingest -root ../docs")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	ai, err := openai.NewFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	db, err := store.New(ctx, dbURL())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := db.EnsureSchema(ctx); err != nil {
		log.Fatal(err)
	}

	if *dir != "" {
		id := *base
		if id == "" {
			id = BaseName(*dir)
		}
		if err := ingestDir(ctx, ai, db, *dir, id); err != nil {
			log.Fatal(err)
		}
		return
	}

	dirs, err := subdirs(*root)
	if err != nil {
		log.Fatal(err)
	}
	if len(dirs) == 0 {
		log.Fatalf("nenhuma pasta de base em %s", *root)
	}
	var ids []string
	for _, d := range dirs {
		id := BaseName(d)
		if err := ingestDir(ctx, ai, db, d, id); err != nil {
			log.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := db.KeepOnlyBases(ctx, ids); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("bases ativas: %s\n", strings.Join(ids, ", "))
}

func ingestDir(ctx context.Context, ai *openai.Client, db *store.Store, dir, id string) error {
	chunks, err := readDocs(dir)
	if err != nil {
		return err
	}
	if len(chunks) == 0 {
		return fmt.Errorf("nenhum arquivo .md em %s", dir)
	}

	info, err := readBaseInfo(dir, id, chunks)
	if err != nil {
		return err
	}

	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Title + "\n" + c.Content
	}
	embeddings, err := ai.Embed(ctx, texts)
	if err != nil {
		return err
	}
	for i := range chunks {
		chunks[i].Embedding = embeddings[i]
	}

	if err := db.ReplaceBase(ctx, info, chunks); err != nil {
		return err
	}
	fmt.Printf("base %q (%s): %d trechos ingeridos de %s\n", info.ID, info.Label, len(chunks), dir)
	return nil
}

func subdirs(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			dirs = append(dirs, filepath.Join(root, e.Name()))
		}
	}
	return dirs, nil
}

// readBaseInfo reads base.json from the folder. Missing fields get defaults: the folder
// name as label, an empty company, a generic support channel and the titles of the
// first 6 documents as suggested questions.
func readBaseInfo(dir, id string, chunks []store.Chunk) (store.BaseInfo, error) {
	info := store.BaseInfo{ID: id}
	raw, err := os.ReadFile(filepath.Join(dir, "base.json"))
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &info); err != nil {
			return info, fmt.Errorf("base.json inválido em %s: %w", dir, err)
		}
		info.ID = id
	case !errors.Is(err, os.ErrNotExist):
		return info, err
	}

	if info.Label == "" {
		info.Label = capitalize(filepath.Base(filepath.Clean(dir)))
	}
	if info.Channel == "" {
		info.Channel = defaultChannel
	}
	if len(info.Suggestions) == 0 {
		for i, c := range chunks {
			if i == 6 {
				break
			}
			info.Suggestions = append(info.Suggestions, c.Title)
		}
	}
	return info, nil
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

func capitalize(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func dbURL() string {
	if v := os.Getenv("DATABASE_URL"); v != "" {
		return v
	}
	return "postgres://rag:rag@localhost:5432/rag?sslmode=disable"
}
