<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import CopyButton from '../components/ui/CopyButton.vue'
import { extractOtp, htmlToText } from '../utils/otp'

const STORE = 'quick-address'
const address = ref('')
const expiresAt = ref('')
const emails = ref([])
const email = ref(null)
const input = ref('')
const error = ref('')
const busy = ref(false)
const now = ref(Date.now())
let timer = null
let tick = 0
let loading = false

const left = computed(() => {
  const s = Math.max(0, Math.floor((new Date(expiresAt.value) - now.value) / 1000))
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
})
const otp = computed(() => email.value && extractOtp({ subject: email.value.subject, text: email.value.body_text, html: email.value.body_html }))
const body = computed(() => email.value?.body_text || htmlToText(email.value?.body_html || ''))
// Thư HTML chạy trong iframe không cho script, chặn tải tài nguyên từ xa.
const srcdoc = computed(() => email.value?.body_html
  ? `<!doctype html><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data: cid:; style-src 'unsafe-inline'"><base target="_blank">${email.value.body_html}`
  : '')

const remember = v => { try { v ? localStorage.setItem(STORE, v) : localStorage.removeItem(STORE) } catch { /* bỏ qua */ } }

async function call(path, options = {}) {
  let res
  try {
    res = await fetch(`/public/quick${path}`, { cache: 'no-store', ...options })
  } catch {
    throw new Error('Không kết nối được máy chủ')
  }
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    const e = new Error(res.status === 429 ? 'Bạn thao tác quá nhanh, chờ một phút rồi thử lại' : data.error || `Lỗi ${res.status}`)
    e.status = res.status
    throw e
  }
  return data
}
const withAddress = (path, addr) => call(path, { headers: { 'X-Quick-Address': addr } })

async function open(id) {
  const addr = address.value
  try {
    const data = await withAddress(`/emails/${encodeURIComponent(id)}`, addr)
    if (addr === address.value) email.value = data.email
  } catch (e) {
    error.value = e.message
  }
}

async function refresh() {
  const addr = address.value
  if (!addr || loading) return
  loading = true
  try {
    const data = await withAddress('/emails', addr)
    if (addr !== address.value) return
    const newest = data.data?.[0]?.id
    const isNew = newest && newest !== emails.value[0]?.id
    emails.value = data.data || []
    expiresAt.value = data.expires_at
    error.value = ''
    if (isNew) await open(newest)
  } catch (e) {
    if (addr !== address.value) return
    error.value = e.message
    if (e.status === 404) { use(''); error.value = e.message }
  } finally {
    loading = false
  }
}

function use(addr) {
  address.value = addr
  emails.value = []
  email.value = null
  error.value = ''
  remember(addr)
}

async function create() {
  if (busy.value) return
  busy.value = true
  try {
    const data = await call('/mailboxes', { method: 'POST' })
    use(data.address)
    expiresAt.value = data.expires_at
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

async function load() {
  const addr = input.value.trim().toLowerCase()
  if (!addr) return
  try {
    await withAddress('/emails', addr)
    use(addr)
    input.value = ''
    await refresh()
  } catch (e) {
    error.value = e.message
  }
}

onMounted(async () => {
  let saved = ''
  try { saved = localStorage.getItem(STORE) || '' } catch { /* bỏ qua */ }
  if (saved) { use(saved); await refresh() }
  if (!address.value) await create()
  timer = setInterval(() => {
    now.value = Date.now()
    if (++tick % 5 === 0 && !document.hidden) refresh()
  }, 1000)
})
onBeforeUnmount(() => clearInterval(timer))
</script>

<template>
  <main id="main" class="quick">
    <h1>Nhận mail nhanh</h1>

    <section class="card pad">
      <template v-if="address">
        <div class="row">
          <b class="mono addr">{{ address }}</b>
          <CopyButton :text="address" label="Sao chép địa chỉ" toast-text="Đã sao chép địa chỉ" show-label />
        </div>
        <p class="muted small">Tự xóa sau {{ left }} · Thư mới tự hiện sau vài giây</p>
      </template>
      <div class="row">
        <button type="button" class="btn btn-primary" :disabled="busy" @click="create">Địa chỉ mới</button>
        <form class="row grow" @submit.prevent="load">
          <input v-model="input" class="inp grow" type="email" placeholder="Nhập địa chỉ cũ để xem lại" aria-label="Địa chỉ cũ">
          <button type="submit" class="btn btn-secondary">Xem thư</button>
        </form>
      </div>
      <p v-if="error" class="err" role="alert">{{ error }}</p>
    </section>

    <section class="card pad" aria-live="polite">
      <p v-if="!emails.length" class="muted">Đang chờ thư đến…</p>
      <button v-for="e in emails" :key="e.id" type="button" class="item" :class="{ on: e.id === email?.id }" @click="open(e.id)">
        <b>{{ e.subject || '(Không có tiêu đề)' }}</b>
        <span class="muted small">{{ e.sender }} · {{ new Date(e.received_at).toLocaleTimeString('vi-VN') }}</span>
      </button>
    </section>

    <section v-if="email" class="card pad">
      <div v-if="otp" class="row otp">
        <span class="small muted">Mã xác thực</span>
        <b class="mono">{{ otp }}</b>
        <CopyButton :text="otp" label="Sao chép mã" :toast-text="`Đã sao chép mã ${otp}`" show-label />
      </div>
      <h2>{{ email.subject || '(Không có tiêu đề)' }}</h2>
      <iframe v-if="srcdoc" :key="email.id" title="Nội dung thư" sandbox="allow-popups allow-popups-to-escape-sandbox" referrerpolicy="no-referrer" :srcdoc="srcdoc" />
      <pre v-else>{{ body || '(Thư trống)' }}</pre>
    </section>

    <p class="muted small">Ai biết địa chỉ đều đọc được thư. Đừng dùng cho tài khoản quan trọng.</p>
  </main>
</template>

<style scoped>
.quick { max-width: 680px; margin: 0 auto; padding: 24px 16px; display: flex; flex-direction: column; gap: 14px; }
.pad { padding: 16px; display: flex; flex-direction: column; gap: 10px; }
.row { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; }
.grow { flex: 1; min-width: 0; }
.addr { font-size: 18px; overflow-wrap: anywhere; }
.otp b { font-size: 28px; letter-spacing: 2px; }
.item { display: flex; flex-direction: column; gap: 2px; text-align: left; padding: 10px; border: 0; border-radius: 8px; background: transparent; color: inherit; cursor: pointer; overflow-wrap: anywhere; }
.item:hover, .item.on { background: rgba(128, 128, 128, .14); }
.err { color: #c0392b; }
iframe { width: 100%; height: 420px; border: 0; border-radius: 8px; background: #fff; }
pre { white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
