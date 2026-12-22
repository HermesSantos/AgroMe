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
    // The API appends a "Fontes:" line for plain clients; here sources get their own box.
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
  <div class="app">
    <header>
      <div>
        <h1>Contexta</h1>
        <p class="subtitle">{{ base?.company }}</p>
      </div>
      <span class="badge">protótipo com dados públicos</span>
    </header>

    <nav class="tabs">
      <button
        v-for="b in bases"
        :key="b.id"
        :class="{ active: b.id === baseId }"
        :disabled="loading"
        @click="selectBase(b.id)"
      >
        {{ b.label }}
      </button>
    </nav>

    <main ref="listEl" class="messages">
      <div v-if="messages.length === 0" class="empty">
        <p>
          {{
            bases.length
              ? 'Pergunte algo ou escolha uma sugestão:'
              : loadError || 'Nenhuma base encontrada. Coloque uma pasta em docs/ e rode make reset.'
          }}
        </p>
        <div class="suggestions">
          <button v-for="s in base?.suggestions || []" :key="s" @click="send(s)">{{ s }}</button>
        </div>
      </div>

      <div v-for="(m, i) in messages" :key="i" :class="['msg', m.role]">
        <p>{{ m.text }}</p>
        <div v-if="m.sources?.length" class="sources">
          <strong>Fontes</strong>
          <ul>
            <li v-for="s in m.sources" :key="s.title">
              {{ s.title }}
              <span>
                —
                <a
                  v-if="parseSource(s.source).url"
                  :href="parseSource(s.source).url"
                  target="_blank"
                  rel="noopener noreferrer"
                >{{ parseSource(s.source).label }}</a>
                <template v-else>{{ s.source }}</template>
              </span>
            </li>
          </ul>
        </div>
      </div>

      <div v-if="loading" class="msg assistant typing">Consultando a base…</div>
    </main>

    <div v-if="messages.length > 0" class="chips">
      <button v-for="s in base?.suggestions || []" :key="s" :disabled="loading" @click="send(s)">{{ s }}</button>
    </div>

    <form class="composer" @submit.prevent="send()">
      <input v-model="question" :disabled="loading || !bases.length" placeholder="Digite sua dúvida…" autofocus />
      <button type="submit" :disabled="loading || !question.trim() || !bases.length">Enviar</button>
    </form>
  </div>
</template>
