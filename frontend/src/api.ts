export interface Source {
  title: string
  source: string
}

export interface ChatResponse {
  answer: string
  sources: Source[]
}

export async function ask(base: string, question: string): Promise<ChatResponse> {
  const res = await fetch('/api/chat', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ base, question }),
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new Error(data.error ?? 'Erro ao falar com o servidor.')
  }
  return data as ChatResponse
}
