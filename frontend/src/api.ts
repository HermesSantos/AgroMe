export interface Base {
  id: string
  label: string
  company: string
  suggestions: string[]
}

export interface Source {
  title: string
  source: string
}

export interface ChatResponse {
  answer: string
  sources: Source[]
}

export interface HistoryMessage {
  role: 'user' | 'assistant'
  content: string
}

// Lists the knowledge bases ingested from docs/ (the API reads them from the database).
export async function listBases(): Promise<Base[]> {
  const res = await fetch('/api/bases')
  if (!res.ok) {
    throw new Error('Não consegui carregar as bases.')
  }
  return (await res.json()) as Base[]
}

export async function ask(
  base: string,
  question: string,
  history: HistoryMessage[] = [],
): Promise<ChatResponse> {
  const res = await fetch('/api/chat', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ base, question, history }),
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new Error(data.error ?? 'Erro ao falar com o servidor.')
  }
  return data as ChatResponse
}
