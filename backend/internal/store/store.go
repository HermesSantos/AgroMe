// Package store keeps document chunks, their embeddings and base metadata in Postgres + pgvector.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Chunk struct {
	Title     string
	Source    string
	Content   string
	Embedding []float32
}

// BaseInfo describes a knowledge base: how it is shown in the UI and where to send
// the customer when the documents do not have the answer.
type BaseInfo struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Company     string   `json:"company"`
	Channel     string   `json:"channel"`
	Suggestions []string `json:"suggestions"`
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

// EnsureSchema creates the tables. The embedding column has no fixed size, so the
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
		CREATE TABLE IF NOT EXISTS bases (
			id          text PRIMARY KEY,
			label       text NOT NULL,
			company     text NOT NULL DEFAULT '',
			channel     text NOT NULL,
			suggestions jsonb NOT NULL DEFAULT '[]'
		);
	`)
	return err
}

// ReplaceBase replaces every chunk of a base and its metadata in one transaction.
func (s *Store) ReplaceBase(ctx context.Context, info BaseInfo, chunks []Chunk) error {
	suggestions, err := json.Marshal(info.Suggestions)
	if err != nil {
		return err
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM chunks WHERE base = $1`, info.ID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO bases (id, label, company, channel, suggestions) VALUES ($1, $2, $3, $4, $5::jsonb)
		ON CONFLICT (id) DO UPDATE SET
			label = EXCLUDED.label,
			company = EXCLUDED.company,
			channel = EXCLUDED.channel,
			suggestions = EXCLUDED.suggestions`,
		info.ID, info.Label, info.Company, info.Channel, string(suggestions))
	if err != nil {
		return err
	}
	for _, c := range chunks {
		_, err := tx.Exec(ctx,
			`INSERT INTO chunks (base, title, source, content, embedding) VALUES ($1, $2, $3, $4, $5::vector)`,
			info.ID, c.Title, c.Source, c.Content, VectorLiteral(c.Embedding))
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// KeepOnlyBases deletes every base, and its chunks, whose id is not in ids.
func (s *Store) KeepOnlyBases(ctx context.Context, ids []string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM chunks WHERE NOT (base = ANY($1))`, ids); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM bases WHERE NOT (id = ANY($1))`, ids); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// GetBase returns the metadata of a base. found is false when the base was never ingested.
func (s *Store) GetBase(ctx context.Context, id string) (info BaseInfo, found bool, err error) {
	var suggestions []byte
	err = s.db.QueryRow(ctx,
		`SELECT id, label, company, channel, suggestions FROM bases WHERE id = $1`, id,
	).Scan(&info.ID, &info.Label, &info.Company, &info.Channel, &suggestions)
	if errors.Is(err, pgx.ErrNoRows) {
		return BaseInfo{}, false, nil
	}
	if err != nil {
		return BaseInfo{}, false, err
	}
	if err := json.Unmarshal(suggestions, &info.Suggestions); err != nil {
		return BaseInfo{}, false, err
	}
	return info, true, nil
}

// ListBases returns every ingested base, ordered by id.
func (s *Store) ListBases(ctx context.Context) ([]BaseInfo, error) {
	rows, err := s.db.Query(ctx, `SELECT id, label, company, channel, suggestions FROM bases ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []BaseInfo{}
	for rows.Next() {
		var info BaseInfo
		var suggestions []byte
		if err := rows.Scan(&info.ID, &info.Label, &info.Company, &info.Channel, &suggestions); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(suggestions, &info.Suggestions); err != nil {
			return nil, err
		}
		out = append(out, info)
	}
	return out, rows.Err()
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
