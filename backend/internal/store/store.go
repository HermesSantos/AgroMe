// Package store keeps document chunks and their embeddings in Postgres + pgvector.
package store

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Chunk struct {
	Title     string
	Source    string
	Content   string
	Embedding []float32
}

type Store struct {
	db *pgxpool.Pool
}

func New(ctx context.Context, url string) (*Store, error) {
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() { s.db.Close() }

// EnsureSchema creates the chunks table. The embedding column has no fixed size, so the
// same schema works with any embedding model (1536 dims for OpenAI text-embedding-3-small,
// 3072 for Gemini gemini-embedding-001). The ALTER migrates tables created with vector(1536).
func (s *Store) EnsureSchema(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `
		CREATE EXTENSION IF NOT EXISTS vector;
		CREATE TABLE IF NOT EXISTS chunks (
			id        serial PRIMARY KEY,
			base      text NOT NULL,
			title     text NOT NULL,
			source    text NOT NULL,
			content   text NOT NULL,
			embedding vector NOT NULL
		);
		ALTER TABLE chunks ALTER COLUMN embedding TYPE vector;
		CREATE INDEX IF NOT EXISTS chunks_base_idx ON chunks (base);
	`)
	return err
}

// ReplaceBase deletes every chunk of a base and inserts the new ones atomically.
func (s *Store) ReplaceBase(ctx context.Context, base string, chunks []Chunk) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM chunks WHERE base = $1`, base); err != nil {
		return err
	}
	for _, c := range chunks {
		_, err := tx.Exec(ctx,
			`INSERT INTO chunks (base, title, source, content, embedding) VALUES ($1, $2, $3, $4, $5::vector)`,
			base, c.Title, c.Source, c.Content, VectorLiteral(c.Embedding))
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// Search returns the chunks closest to the query embedding (cosine distance).
func (s *Store) Search(ctx context.Context, base string, embedding []float32, limit int) ([]Chunk, error) {
	rows, err := s.db.Query(ctx, `
		SELECT title, source, content
		FROM chunks
		WHERE base = $2
		ORDER BY embedding <=> $1::vector
		LIMIT $3`, VectorLiteral(embedding), base, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Chunk
	for rows.Next() {
		var c Chunk
		if err := rows.Scan(&c.Title, &c.Source, &c.Content); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// VectorLiteral formats a vector as pgvector text input: [0.1,0.2,...].
func VectorLiteral(v []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(f), 'f', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}
