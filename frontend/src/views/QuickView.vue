<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { copyText } from '../composables/feedback'
import { extractOtp, htmlToText } from '../utils/otp'

const STORE = 'quick-address'
const address = ref('')
const days = ref([])
const updatedAt = ref('')
const emails = ref([])
const email = ref(null)
const input = ref('')
const error = ref('')
const busy = ref(false)
let timer = null
let tick = 0
let loading = false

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
    error.value = ''
    if (isNew) await open(newest)
  } catch (e) {
    if (addr !== address.value) return
    error.value = e.message
    if (e.status === 404) { address.value = ''; input.value = addr }
  } finally {
    loading = false
  }
}

function use(addr) {
  address.value = addr
  input.value = addr
  emails.value = []
  email.value = null
  error.value = ''
  remember(addr)
}

const post = addr => call('/mailboxes', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ address: addr }),
})

async function random() {
  if (busy.value) return
  busy.value = true
  try {
    use((await post('')).address)
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

// Mở địa chỉ đã nhập; chưa có thì tạo mới đúng địa chỉ đó.
async function load() {
  let addr = input.value.trim().toLowerCase()
  if (!addr || busy.value) return
  if (!addr.includes('@') && address.value) addr += `@${address.value.split('@')[1]}`
  busy.value = true
  try {
    try {
      await withAddress('/emails', addr)
    } catch (e) {
      if (e.status !== 404) throw e
      addr = (await post(addr)).address
    }
    use(addr)
    await refresh()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

async function remove(id) {
  const addr = address.value
  if (!id && !window.confirm('Xóa toàn bộ thư trong hộp này?')) return
  try {
    await call(id ? `/emails/${encodeURIComponent(id)}` : '/emails', { method: 'DELETE', headers: { 'X-Quick-Address': addr } })
    if (addr !== address.value) return
    emails.value = id ? emails.value.filter(e => e.id !== id) : []
    if (!id || email.value?.id === id) email.value = null
  } catch (e) {
    error.value = e.message
  }
}

async function loadStats() {
  try {
    days.value = (await call('/stats')).days || []
    updatedAt.value = new Date().toLocaleTimeString('vi-VN', { timeZone: 'Asia/Ho_Chi_Minh' })
  } catch { /* thống kê không bắt buộc */ }
}

const num = n => Number(n || 0).toLocaleString('en-US')
const when = d => new Date(d).toLocaleString('sv-SE', { timeZone: 'Asia/Ho_Chi_Minh' })

onMounted(async () => {
  loadStats()
  let saved = ''
  try { saved = localStorage.getItem(STORE) || '' } catch { /* bỏ qua */ }
  if (saved) { input.value = saved; await load() } else await random()
  timer = setInterval(() => {
    if (document.hidden) return
    tick += 1
    if (tick % 5 === 0) refresh()
    if (tick % 30 === 0) loadStats()
  }, 1000)
})
onBeforeUnmount(() => clearInterval(timer))
</script>

<template>
  <main id="main" class="quick">
    <section v-if="days.length" aria-label="Thống kê">
      <div class="box api"><span>API hôm nay</span><b>{{ num(days[0].api) }}</b></div>
      <div class="days">
        <div v-for="d in days" :key="d.date" class="box day">
          <strong>{{ d.date }}</strong>
          <p><span>Đã nhận</span><b>{{ num(d.received) }}</b></p>
          <p><span>Đã lưu</span><b>{{ num(d.saved) }}</b></p>
        </div>
      </div>
      <p class="note right">Múi giờ Asia/Ho_Chi_Minh · cập nhật {{ updatedAt }}</p>
    </section>

    <form class="box quickbar" @submit.prevent="load">
      <input v-model="input" class="addr" type="text" autocomplete="off" spellcheck="false" aria-label="Địa chỉ email">
      <button type="submit" class="b primary" :disabled="busy">Load</button>
      <button type="button" class="b" :disabled="busy" @click="random">Random</button>
      <button type="button" class="b" :disabled="!address" @click="copyText(address, 'Đã sao chép địa chỉ')">Copy</button>
    </form>
    <p v-if="error" class="err" role="alert">{{ error }}</p>

    <div class="mail">
      <section class="box list" aria-live="polite">
        <header>
          <span>Hộp thư</span>
          <button type="button" class="b danger" :disabled="!emails.length" @click="remove()">Xóa tất cả</button>
        </header>
        <p v-if="!emails.length" class="empty">Đang chờ thư đến…</p>
        <div v-for="e in emails" :key="e.id" class="item" :class="{ on: e.id === email?.id }">
          <button type="button" class="open" @click="open(e.id)">
            <b>{{ e.subject || '(Không có tiêu đề)' }}</b>
            <span>{{ when(e.received_at) }}</span>
          </button>
          <button type="button" class="x" aria-label="Xóa thư" @click="remove(e.id)">×</button>
        </div>
      </section>

      <section class="box view">
        <p v-if="!email" class="empty">Chọn một thư để đọc</p>
        <template v-else>
          <div v-if="otp" class="otp">
            <span>Mã xác thực</span>
            <b>{{ otp }}</b>
            <button type="button" class="b" @click="copyText(otp, `Đã sao chép mã ${otp}`)">Copy</button>
          </div>
          <iframe v-if="srcdoc" :key="email.id" title="Nội dung thư" sandbox="allow-popups allow-popups-to-escape-sandbox" referrerpolicy="no-referrer" :srcdoc="srcdoc" />
          <pre v-else>{{ body || '(Thư trống)' }}</pre>
        </template>
      </section>
    </div>

    <p class="note">Ai biết địa chỉ đều đọc được thư. Đừng dùng cho tài khoản quan trọng.</p>
  </main>
</template>

<style scoped>
.quick { min-height: 100vh; box-sizing: border-box; padding: 24px max(16px, calc((100% - 1060px) / 2)); background: #0f1014; color: #e8e9ee; display: flex; flex-direction: column; gap: 12px; }
.box { background: #171922; border: 1px solid #2a2d3a; border-radius: 12px; }
.api { display: flex; justify-content: space-between; align-items: center; padding: 14px 16px; color: #9a9daa; }
.days { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; margin-top: 10px; }
.day { padding: 14px 16px; color: #9a9daa; }
.day p { display: flex; justify-content: space-between; margin: 8px 0 0; }
.api b, .day p b { color: #00d5a3; font-family: monospace; font-size: 17px; }
.note { margin: 6px 0 0; font-size: 12px; color: #8b8e9b; }
.right { text-align: right; }
.quickbar { display: flex; flex-wrap: wrap; gap: 12px; padding: 20px 24px; }
.addr { flex: 1 1 260px; min-width: 0; padding: 10px 16px; border-radius: 8px; border: 1px solid #2a2d3a; background: #0f1014; color: inherit; font: 15px monospace; }
.b { padding: 10px 18px; border-radius: 8px; border: 1px solid #2a2d3a; background: #20232e; color: #e8e9ee; font-weight: 600; cursor: pointer; }
.b:disabled { opacity: .5; cursor: default; }
.primary { background: #00d5a3; border-color: #00d5a3; color: #06231b; }
.danger { padding: 6px 12px; color: #ff6b6b; border-color: #7a3038; background: transparent; }
.mail { display: grid; grid-template-columns: 320px minmax(0, 1fr); gap: 16px; margin-top: 8px; }
.list { overflow: hidden auto; max-height: 560px; min-height: 340px; }
.list header { display: flex; justify-content: space-between; align-items: center; padding: 12px 14px; border-bottom: 1px solid #2a2d3a; color: #9a9daa; font-weight: 600; }
.item { display: flex; align-items: flex-start; border-bottom: 1px solid #2a2d3a; border-left: 3px solid transparent; }
.item.on { background: #132f2f; border-left-color: #00d5a3; }
.open { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; padding: 12px 14px; border: 0; background: transparent; color: inherit; text-align: left; cursor: pointer; overflow-wrap: anywhere; }
.open span { font-size: 12px; color: #8b8e9b; }
.x { border: 0; background: transparent; color: #8b8e9b; font-size: 20px; padding: 8px 12px; cursor: pointer; }
.view { padding: 24px; display: flex; flex-direction: column; gap: 12px; }
.empty { padding: 16px; margin: 0; color: #8b8e9b; }
.otp { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; color: #9a9daa; }
.otp b { color: #00d5a3; font: 700 28px monospace; letter-spacing: 2px; }
.err { margin: 0; color: #ff6b6b; }
iframe { width: 100%; height: 460px; border: 0; background: #fff; }
pre { margin: 0; padding: 16px; background: #fff; color: #111; white-space: pre-wrap; overflow-wrap: anywhere; }
@media (max-width: 760px) {
  .days, .mail { grid-template-columns: 1fr; }
  .list { min-height: 0; max-height: 320px; }
  .view { padding: 12px; }
}
</style>
