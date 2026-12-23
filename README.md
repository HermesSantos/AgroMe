# Contexta

Chat web de IA que responde dúvidas de clientes usando RAG (busca + geração) sobre uma base de documentos, com a base trocável por empresa: **agro**, **lojista** e **cobrança**.

> **Aviso: prova de conceito com dados públicos.**
> Quatro trechos usam fontes públicas reais com link oficial (Conab em `docs/agro/` e Banco Central do Brasil em `docs/cobrança/`). Os demais documentos em `docs/` são simulados para esta demo (empresas, valores, prazos e telefones fictícios).
> Não há nenhum dado interno, confidencial ou privado de empresa alguma.

## Como rodar (um comando)

Pré-requisitos: Docker com Compose e uma chave da API da OpenAI.

```bash
cp .env.example .env        # coloque sua OPENAI_API_KEY
docker compose up --build
```

Abra http://localhost:8080. Na subida, o serviço `ingest` indexa as 3 bases (cerca de 40 embeddings, custo de centavos), depois a API e o front sobem.

### Sem Docker (desenvolvimento)

```bash
docker compose up -d db                                   # só o Postgres + pgvector
cd backend
export OPENAI_API_KEY=sk-...
go run ./cmd/ingest -root ../docs                         # uma base por pasta
go run ./cmd/api                                          # API em :8080
cd ../frontend && npm install && npm run dev              # front em :5173 (proxy /api -> :8080)
```

Nesse modo, exponha a porta do banco adicionando `ports: ["5432:5432"]` ao serviço `db`.

### Testar a API direto

```bash
curl -s localhost:8080/chat -d '{"base":"agro","question":"Quanto é o desconto por impureza?"}'
```

(Use a porta da API no modo sem Docker; no Compose a API é interna e fica atrás do nginx em `/api/chat`.)

## Trocar ou adicionar uma empresa

Cada pasta em `docs/` é uma base. O nome da base é o nome da pasta sem acentos (`docs/cobrança` vira `cobranca`). Cada arquivo `.md` é um trecho:

```markdown
# Título do trecho
Fonte: de onde veio o documento
Texto curto...
```

Trocar a empresa é só rodar a ingestão de outra pasta, sem mudar código:

```bash
go run ./cmd/ingest -dir ../docs/minha-empresa
```

A ingestão substitui a base inteira numa transação, então pode ser rodada quantas vezes quiser. No Compose, toda pasta em `docs/` é ingerida automaticamente na subida (`ingest -root /docs`), e bases cuja pasta saiu de `docs/` são apagadas do banco. A lista de bases no front sempre reflete o que está em `docs/`: as abas e as perguntas sugeridas vêm do banco, não do código.

Para personalizar a aba, crie um `base.json` na pasta (opcional):

```json
{
  "label": "Finanças",
  "company": "Asaas (dados públicos da Central de Ajuda)",
  "channel": "Central de Ajuda do Asaas ou chat na plataforma",
  "suggestions": ["Qual é o prazo de compensação do boleto?", "..."]
}
```

Sem `base.json`, a aba usa o nome da pasta e as sugestões são os títulos dos 6 primeiros documentos. Para trocar a base, troque as pastas em `docs/` e rode `make reindex` (ou `make up`).

## Arquitetura em 5 linhas

1. `docs/<empresa>/*.md`: base de conhecimento em Markdown, um trecho por arquivo, com título e fonte.
2. `backend/cmd/ingest` (Go): lê a pasta, gera os embeddings pela API da OpenAI e grava na tabela `chunks` do Postgres + pgvector.
3. `backend/cmd/api` (Go + chi + pgx): `POST /chat` gera o embedding da pergunta e busca os 4 trechos mais próximos com SQL puro (`ORDER BY embedding <=> $1 LIMIT 4`).
4. O prompt manda o modelo responder só com esses trechos, em português simples. Se não houver resposta, devolve "não sei" e o canal de atendimento. As fontes são anexadas pelo backend.
5. `frontend` (Vue + TypeScript + Vite): chat com seletor de base, perguntas sugeridas e fontes, servido por nginx, que faz o proxy de `/api` para a API.

## O que mudaria com uma base interna real

- **Controle de acesso**: login (SSO), permissão por base e por documento, aplicada no próprio `WHERE` da busca, para que um cliente ou atendente só recupere o que pode ver. Também auditoria de quem perguntou o quê.
- **Atualização automática dos documentos**: sincronizar com a fonte oficial (wiki, CMS, Drive), reindexar só o que mudou (hash por documento), quebrar documentos longos em trechos, guardar versão e data de cada trecho e remover o que foi despublicado.
- **Métricas de qualidade**: conjunto de perguntas de referência rodado a cada mudança (acerto, fontes corretas, recusa quando não sabe), taxa de "não sei", avaliação positiva/negativa do usuário, latência e custo por resposta, e revisão periódica das conversas.
- Além disso: índice vetorial (HNSW) quando a base crescer, mascaramento de dados pessoais (LGPD), limites de uso e logs estruturados.

## Estrutura

```
docs/            bases de conhecimento (agro, lojista, cobrança)
backend/         Go: cmd/ingest, cmd/api, internal/openai, internal/store
frontend/        Vue + TS + Vite, nginx.conf
docker-compose.yml
```
