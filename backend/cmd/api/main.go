// Command api serves the Contexta chat API. GET /bases lists the knowledge bases and
// POST /chat retrieves the 4 closest chunks and asks the model to answer only from them.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"contexta/internal/openai"
	"contexta/internal/store"
)

const systemPrompt = `Você é o Contexta, um atendente que tira dúvidas de clientes.
Regras:
- Responda SOMENTE com base nos trechos fornecidos. Não use conhecimento externo.
- Escreva em português simples, frases curtas, no máximo 5 frases.
- Não cite números de trechos nem fontes; as fontes serão adicionadas depois.
- Se os trechos não trouxerem a resposta, responda exatamente: NAO_SEI
- Nunca invente valores, prazos ou regras.`

type historyMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Base     string       `json:"base"`
	Question string       `json:"question"`
	History  []historyMsg `json:"history,omitempty"`
}

type source struct {
	Title  string `json:"title"`
	Source string `json:"source"`
}

type chatResponse struct {
	Answer  string   `json:"answer"`
	Sources []source `json:"sources"`
}

type server struct {
	ai *openai.Client
	db *store.Store
}

func main() {
	ctx := context.Background()
	ai, err := openai.NewFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	db, err := store.New(ctx, env("DATABASE_URL", "postgres://rag:rag@localhost:5432/rag?sslmode=disable"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := db.EnsureSchema(ctx); err != nil {
		log.Fatal(err)
	}

	s := &server{ai: ai, db: db}
	r := chi.NewRouter()
	r.Use(middleware.Logger, middleware.Recoverer)
	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	r.Get("/bases", s.listBases)
	r.Post("/chat", s.chat)

	addr := ":" + env("PORT", "8080")
	log.Printf("API ouvindo em %s", addr)
	log.Fatal(http.ListenAndServe(addr, r))
}

// listBases returns the knowledge bases that were ingested from docs/.
func (s *server) listBases(w http.ResponseWriter, r *http.Request) {
	bases, err := s.db.ListBases(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, bases)
}

func (s *server) chat(w http.ResponseWriter, r *http.Request) {
	var req chatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	req.Question = strings.TrimSpace(req.Question)
	if req.Base == "" {
		writeError(w, http.StatusBadRequest, "informe a base")
		return
	}
	if req.Question == "" {
		writeError(w, http.StatusBadRequest, "escreva uma pergunta")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	base, found, err := s.db.GetBase(ctx, req.Base)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !found {
		writeError(w, http.StatusBadRequest, "base desconhecida")
		return
	}

	// Keep only the last 6 messages of history and enrich short follow-up queries for retrieval.
	history := req.History
	if len(history) > 6 {
		history = history[len(history)-6:]
	}
	searchQuery := req.Question
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "user" && strings.TrimSpace(history[i].Content) != "" {
			searchQuery = history[i].Content + " " + req.Question
			break
		}
	}

	emb, err := s.ai.Embed(ctx, []string{searchQuery})
	if err != nil {
		s.fail(w, err)
		return
	}
	chunks, err := s.db.Search(ctx, req.Base, emb[0], 4)
	if err != nil {
		s.fail(w, err)
		return
	}

	notFound := chatResponse{
		Answer:  "Não encontrei essa informação na base de documentos. Para ajuda, fale com o atendimento: " + base.Channel + ".",
		Sources: []source{},
	}
	if len(chunks) == 0 {
		writeJSON(w, http.StatusOK, notFound)
		return
	}

	answer, err := s.ai.Chat(ctx, systemPrompt, buildPrompt(req.Question, chunks, history))
	if err != nil {
		s.fail(w, err)
		return
	}
	answer = strings.TrimSpace(answer)
	if strings.Contains(answer, "NAO_SEI") {
		writeJSON(w, http.StatusOK, notFound)
		return
	}

	sources := uniqueSources(chunks)
	names := make([]string, len(sources))
	for i, src := range sources {
		names[i] = src.Title
	}
	answer += "\n\nFontes: " + strings.Join(names, "; ") + "."
	writeJSON(w, http.StatusOK, chatResponse{Answer: answer, Sources: sources})
}

func buildPrompt(question string, chunks []store.Chunk, history []historyMsg) string {
	var b strings.Builder
	b.WriteString("Trechos da base de conhecimento:\n\n")
	for i, c := range chunks {
		fmt.Fprintf(&b, "[%d] %s\n%s\n\n", i+1, c.Title, c.Content)
	}
	if len(history) > 0 {
		b.WriteString("Histórico recente da conversa:\n")
		for _, m := range history {
			label := "Cliente"
			if m.Role == "assistant" {
				label = "Assistente"
			}
			fmt.Fprintf(&b, "%s: %s\n", label, m.Content)
		}
		b.WriteString("\n")
	}
	b.WriteString("Pergunta atual do cliente: " + question)
	return b.String()
}

func uniqueSources(chunks []store.Chunk) []source {
	seen := map[string]bool{}
	var out []source
	for _, c := range chunks {
		if seen[c.Title] {
			continue
		}
		seen[c.Title] = true
		out = append(out, source{Title: c.Title, Source: c.Source})
	}
	return out
}

func (s *server) fail(w http.ResponseWriter, err error) {
	log.Printf("erro: %v", err)
	writeError(w, http.StatusBadGateway, "não consegui responder agora, tente de novo em instantes")
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
