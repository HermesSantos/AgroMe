<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { ask, listBases, type Base, type Source } from './api'

interface Message {
  role: 'user' | 'assistant' | 'error'
  text: string
  sources?: Source[]
}

const bases = ref<Base[]>([])
const baseId = ref('')
const loadError = ref('')
const question = ref('')
const messages = ref<Message[]>([])
const loading = ref(false)
const listEl = ref<HTMLElement | null>(null)

const base = computed<Base | undefined>(() => bases.value.find((b) => b.id === baseId.value))

onMounted(async () => {
  try {
    bases.value = await listBases()
    baseId.value = bases.value[0]?.id ?? ''
  } catch (e) {
    loadError.value = (e as Error).message
  }
})

function selectBase(id: string) {
  if (loading.value || id === baseId.value) return
  baseId.value = id
  messages.value = []
  question.value = ''
}

function clearChat() {
  if (loading.value) return
  messages.value = []
  question.value = ''
}

async function send(text = question.value) {
  const q = text.trim()
  if (!q || loading.value || !baseId.value) return
  const history = messages.value
    .filter((m): m is Message & { role: 'user' | 'assistant' } => m.role !== 'error')
    .slice(-6)
    .map((m) => ({ role: m.role, content: m.text }))
  question.value = ''
  messages.value.push({ role: 'user', text: q })
  loading.value = true
  scrollDown()
  try {
    const res = await ask(baseId.value, q, history)
    const answer = res.answer.split('\n\nFontes:')[0]
    messages.value.push({ role: 'assistant', text: answer, sources: res.sources })
  } catch (e) {
    messages.value.push({ role: 'error', text: (e as Error).message })
  } finally {
    loading.value = false
    scrollDown()
  }
}

function parseSource(raw: string): { label: string; url?: string } {
  const m = raw.match(/^(.*?)\s*\((https?:\/\/[^)]+)\)\s*$/)
  if (m) return { label: m[1].trim(), url: m[2] }
  return { label: raw }
}

async function scrollDown() {
  await nextTick()
  listEl.value?.scrollTo({ top: listEl.value.scrollHeight, behavior: 'smooth' })
}
</script>

<template>
  <div class="shell">
    <aside class="sidebar">
      <div class="brand">
        <div class="brand-mark" aria-hidden="true">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z" />
          </svg>
        </div>
        <div>
          <h1>Contexta</h1>
          <span class="brand-tag">Assistente RAG</span>
        </div>
      </div>

      <div class="sidebar-section">
        <span class="section-label">Bases de conhecimento</span>
        <nav class="base-list">
          <button
            v-for="b in bases"
            :key="b.id"
            :class="['base-item', { active: b.id === baseId }]"
            :disabled="loading"
            @click="selectBase(b.id)"
          >
            <span class="base-dot" />
            <span class="base-name">{{ b.label }}</span>
          </button>
        </nav>
      </div>

      <div class="sidebar-footer">
        <span class="badge">Protótipo com dados públicos</span>
      </div>
    </aside>

    <div class="workspace">
      <header class="topbar">
        <div class="topbar-info">
          <h2>{{ base?.label || 'Selecione uma base' }}</h2>
          <p v-if="base?.company" class="subtitle">{{ base.company }}</p>
        </div>
        <button
          v-if="messages.length > 0"
          class="clear-btn"
          :disabled="loading"
          @click="clearChat"
        >
          Nova conversa
        </button>
      </header>

      <main ref="listEl" class="messages">
        <div v-if="messages.length === 0" class="empty">
          <div class="empty-hero">
            <div class="empty-icon" aria-hidden="true">
              <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="11" cy="11" r="8" />
                <path d="m21 21-4.3-4.3" />
              </svg>
            </div>
            <h3>Como posso ajudar?</h3>
            <p>
              {{
                bases.length
                  ? `Pergunte sobre ${base?.label} ou escolha uma sugestão abaixo.`
                  : loadError || 'Nenhuma base encontrada. Coloque uma pasta em docs/ e rode make reset.'
              }}
            </p>
          </div>

          <div v-if="base?.suggestions?.length" class="suggestions">
            <button v-for="s in base.suggestions" :key="s" @click="send(s)">
              <span>{{ s }}</span>
              <svg class="arrow" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M5 12h14" />
                <path d="m12 5 7 7-7 7" />
              </svg>
            </button>
          </div>
        </div>

        <div v-else class="thread">
          <div v-for="(m, i) in messages" :key="i" :class="['msg', m.role]">
            <div v-if="m.role === 'assistant'" class="avatar" aria-hidden="true">C</div>
            <div class="bubble">
              <p>{{ m.text }}</p>
              <div v-if="m.sources?.length" class="sources">
                <strong>Fontes</strong>
                <ul>
                  <li v-for="s in m.sources" :key="s.title">
                    <span class="source-title">{{ s.title }}</span>
                    <span class="source-sep"> — </span>
                    <a
                      v-if="parseSource(s.source).url"
                      :href="parseSource(s.source).url"
                      target="_blank"
                      rel="noopener noreferrer"
                    >{{ parseSource(s.source).label }}</a>
                    <span v-else class="source-text">{{ s.source }}</span>
                  </li>
                </ul>
              </div>
            </div>
          </div>

          <div v-if="loading" class="msg assistant">
            <div class="avatar" aria-hidden="true">C</div>
            <div class="bubble typing">
              <span class="dot" />
              <span class="dot" />
              <span class="dot" />
            </div>
          </div>
        </div>
      </main>

      <div class="composer-wrap">
        <div v-if="messages.length > 0 && base?.suggestions?.length" class="chips">
          <button v-for="s in base.suggestions" :key="s" :disabled="loading" @click="send(s)">
            {{ s }}
          </button>
        </div>

        <form class="composer" @submit.prevent="send()">
          <input
            v-model="question"
            :disabled="loading || !bases.length"
            placeholder="Digite sua dúvida…"
            autofocus
          />
          <button
            type="submit"
            class="send-btn"
            :disabled="loading || !question.trim() || !bases.length"
            aria-label="Enviar"
          >
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M5 12h14" />
              <path d="m12 5 7 7-7 7" />
            </svg>
          </button>
        </form>
      </div>
    </div>
  </div>
</template>
