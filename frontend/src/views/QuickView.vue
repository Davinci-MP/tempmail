<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Check, Copy, Inbox, Mail, MailOpen, Shuffle, Trash2, X, ArrowRight } from '@lucide/vue'
import { copyText } from '../composables/feedback'
import ParticleText from '../components/ParticleText.vue'
import { extractOtp, htmlToText } from '../utils/otp'

const STORE = 'quick-address'
const address = ref('')
const days = ref([])
const updatedAt = ref('')
const emails = ref([])
const email = ref(null)
const input = ref('') // phần tên trước @
const domain = ref('') // tên miền đang chọn
const domains = ref([])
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
    if (e.status === 404) { address.value = ''; fill(addr) }
  } finally {
    loading = false
  }
}

// Tách địa chỉ ra ô tên và danh sách tên miền.
function fill(addr) {
  const [name, host = ''] = addr.split('@')
  const match = domains.value.find(d => host === d.domain) || domains.value.find(d => host.endsWith(`.${d.domain}`))
  // tên miền con: giữ nguyên địa chỉ đầy đủ trong ô tên để không mất phần con
  input.value = match && host === match.domain ? name : addr
  if (match) domain.value = match.domain
}

async function loadDomains() {
  let ok = false
  try {
    domains.value = (await call('/domains')).domains || []
    ok = true
  } catch { /* vẫn dùng được bằng địa chỉ đầy đủ */ }
  if (!domain.value) domain.value = (domains.value.find(d => d.single) || domains.value[0])?.domain || ''
  return ok
}

// Địa chỉ đã nhớ thuộc tên miền đã gỡ và không còn mở được thì bỏ đi.
async function isStale(addr) {
  const host = addr.split('@')[1] || ''
  if (domains.value.some(d => host === d.domain || host.endsWith(`.${d.domain}`))) return false
  try {
    await withAddress('/emails', addr)
    return false
  } catch (e) {
    return e.status === 404
  }
}

function use(addr) {
  address.value = addr
  fill(addr)
  emails.value = []
  email.value = null
  error.value = ''
  remember(addr)
}

const post = body => call('/mailboxes', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify(body),
})

async function random() {
  if (busy.value) return
  busy.value = true
  try {
    use((await post({ domain: domain.value })).address)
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
  if (!addr.includes('@')) {
    const picked = domains.value.find(d => d.domain === domain.value)
    if (!picked) { error.value = 'Hãy chọn tên miền'; return }
    // tên miền chỉ có đa tầng: thêm một tên miền con ngẫu nhiên
    const host = picked.single ? picked.domain : `${Math.random().toString(36).slice(2, 8).padEnd(6, '0')}.${picked.domain}`
    addr = `${addr}@${host}`
  }
  busy.value = true
  try {
    try {
      await withAddress('/emails', addr)
    } catch (e) {
      if (e.status !== 404) throw e
      addr = (await post({ address: addr })).address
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

const copied = ref('')
let copiedTimer = null
async function copy(text, message, key) {
  if (!(await copyText(text, message))) return
  copied.value = key
  clearTimeout(copiedTimer)
  copiedTimer = setTimeout(() => { copied.value = '' }, 1500)
}
const initial = sender => (String(sender || '').replace(/^[^\p{L}\p{N}]+/u, '')[0] || '?').toUpperCase()
const hue = sender => [...String(sender || '')].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 7)

// Quầng sáng đi theo chuột
function glow(e) {
  const el = e.currentTarget
  const box = el.getBoundingClientRect()
  el.style.setProperty('--mx', `${e.clientX - box.left}px`)
  el.style.setProperty('--my', `${e.clientY - box.top}px`)
}

const num = n => Number(n || 0).toLocaleString('en-US')
const when = d => new Date(d).toLocaleString('sv-SE', { timeZone: 'Asia/Ho_Chi_Minh' })

onMounted(async () => {
  document.title = 'MailBM888 - Mail tạm thời, nhận mã xác nhận miễn phí'
  loadStats()
  const listed = await loadDomains()
  let saved = ''
  try { saved = localStorage.getItem(STORE) || '' } catch { /* bỏ qua */ }
  if (saved && listed && await isStale(saved)) { saved = ''; remember('') }
  // Khách mới thấy ô trống: chỉ tạo hộp khi bấm Random hoặc Load.
  if (saved) { fill(saved); input.value = saved; await load() }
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
  <main id="main" class="q" @pointermove.passive="glow">
    <div class="glow" aria-hidden="true" />
    <div class="wrap">
      <header class="top">
        <div class="brand"><span class="logo"><Mail aria-hidden="true" /></span><span>Mail<em>BM888</em></span></div>
        <span class="live"><i />Tự cập nhật</span>
      </header>

      <section class="hero">
        <ParticleText text="MAILBM888" />
        <h1>Hộp thư tạm thời</h1>
        <p>Tạo địa chỉ trong một giây, nhận mã xác thực ngay tại đây.</p>
        <form class="compose" @submit.prevent="load">
          <input v-model="input" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="Nhập tên hoặc dán địa chỉ cũ" aria-label="Tên hộp thư">
          <select v-model="domain" @change="input = input.split('@')[0]" :disabled="!domains.length" aria-label="Tên miền">
            <option v-for="d in domains" :key="d.domain" :value="d.domain">@{{ d.single ? '' : '*.' }}{{ d.domain }}</option>
          </select>
          <button type="submit" class="btn2 go" :disabled="busy">Load <ArrowRight aria-hidden="true" /></button>
        </form>
        <p v-if="address" class="current">{{ address }}</p>
        <div class="actions">
          <button type="button" class="btn2" :disabled="!address" @click="copy(address, 'Đã sao chép địa chỉ', 'addr')">
            <component :is="copied === 'addr' ? Check : Copy" aria-hidden="true" />Copy
          </button>
          <button type="button" class="btn2" :disabled="busy" @click="random"><Shuffle aria-hidden="true" />Lấy Mail Random</button>
        </div>
        <p v-if="error" class="err" role="alert">{{ error }}</p>
      </section>

      <div class="mail">
        <section class="panel list" aria-live="polite">
          <header>
            <span>Hộp thư <b v-if="emails.length" class="count">{{ emails.length }}</b></span>
            <button type="button" class="ghost" :disabled="!emails.length" @click="remove()"><Trash2 aria-hidden="true" />Xóa tất cả</button>
          </header>
          <div class="scroll">
            <div v-if="!emails.length" class="empty">
              <span class="ring"><Inbox aria-hidden="true" /></span>
              <b>{{ address ? 'Đang chờ thư đến' : 'Chưa có hộp thư' }}</b>
              <small>{{ address ? 'Thư mới sẽ tự hiện sau vài giây' : 'Bấm Lấy Mail Random để tạo mới, hoặc dán địa chỉ cũ rồi bấm Load' }}</small>
            </div>
            <div v-for="e in emails" :key="e.id" class="item" :class="{ on: e.id === email?.id }">
              <button type="button" class="open" @click="open(e.id)">
                <span class="avatar" :style="{ '--h': hue(e.sender) }" aria-hidden="true">{{ initial(e.sender) }}</span>
                <span class="meta">
                  <b>{{ e.subject || '(Không có tiêu đề)' }}</b>
                  <small>{{ e.sender }}</small>
                  <small>{{ when(e.received_at) }}</small>
                </span>
              </button>
              <button type="button" class="del" aria-label="Xóa thư" title="Xóa thư" @click="remove(e.id)"><X aria-hidden="true" /></button>
            </div>
          </div>
        </section>

        <section class="panel view">
          <div v-if="!email" class="empty">
            <span class="ring"><MailOpen aria-hidden="true" /></span>
            <b>Chưa chọn thư</b>
            <small>Nội dung thư sẽ hiển thị ở đây</small>
          </div>
          <template v-else>
            <div class="subject">
              <h2>{{ email.subject || '(Không có tiêu đề)' }}</h2>
              <small>{{ email.sender }} · {{ when(email.received_at) }}</small>
            </div>
            <div v-if="otp" class="otp">
              <div><small>Mã xác thực</small><b>{{ otp }}</b></div>
              <button type="button" class="btn2 go" @click="copy(otp, `Đã sao chép mã ${otp}`, 'otp')">
                <component :is="copied === 'otp' ? Check : Copy" aria-hidden="true" />Copy mã
              </button>
            </div>
            <iframe v-if="srcdoc" :key="email.id" title="Nội dung thư" sandbox="allow-popups allow-popups-to-escape-sandbox" referrerpolicy="no-referrer" :srcdoc="srcdoc" />
            <pre v-else>{{ body || '(Thư trống)' }}</pre>
          </template>
        </section>
      </div>

      <section v-if="days.length" class="stats" aria-label="Thống kê">
        <div class="stat accent"><small>API hôm nay</small><b>{{ num(days[0].api) }}</b><small>lượt gọi</small></div>
        <div v-for="d in days" :key="d.date" class="stat">
          <small>{{ d.date }}</small>
          <p><span>Đã nhận</span><b>{{ num(d.received) }}</b></p>
          <p><span>Đã lưu</span><b>{{ num(d.saved) }}</b></p>
        </div>
      </section>

      <section class="about">
        <h2>Email tạm thời MailBM888 dùng thế nào?</h2>
        <ol>
          <li>Bấm <b>Lấy Mail Random</b> để lấy địa chỉ mới, hoặc nhập tên bạn muốn (hay dán địa chỉ cũ) rồi bấm <b>Load</b>.</li>
          <li>Khi địa chỉ đã hiện trên trang, bấm <b>Copy</b> và dán vào nơi cần đăng ký.</li>
          <li>Thư và mã xác nhận tự hiện ở hộp thư sau vài giây.</li>
        </ol>
        <p>Muốn nhận mã lần sau, hãy lưu lại địa chỉ, mở đúng địa chỉ đó trước rồi mới yêu cầu gửi mã.</p>
        <p>Đây là hộp thư công khai: ai biết địa chỉ đều đọc được, và quản trị viên cũng xem được. Không dùng cho ngân hàng, ví, sàn giao dịch hay tài khoản quan trọng, và không dùng để lừa đảo hay gửi rác.</p>
        <h2 class="more">Bài viết hữu ích</h2>
        <ul>
          <li><a href="/bai-viet/mail-tam-thoi-la-gi.html">Mail tạm thời là gì? Cách dùng email tạm miễn phí</a></li>
          <li><a href="/bai-viet/nhan-ma-xac-nhan-bang-mail-tam.html">Cách nhận mã xác nhận (OTP, code) bằng mail tạm</a></li>
          <li><a href="/bai-viet/email-ao-mail-10-phut.html">Email ảo, mail 10 phút: khác nhau thế nào?</a></li>
          <li><a href="/bai-viet/khi-nao-khong-nen-dung-mail-tam.html">Khi nào không nên dùng mail tạm? Lưu ý an toàn</a></li>
        </ul>
      </section>

      <footer>
        <span>Ai biết địa chỉ đều đọc được thư. Đừng dùng cho tài khoản quan trọng.</span>
        <span v-if="updatedAt">Asia/Ho_Chi_Minh · cập nhật {{ updatedAt }}</span>
      </footer>
    </div>
  </main>
</template>

<style scoped>
.q { --bg: #0a0b10; --panel: rgba(22, 24, 34, .82); --line: rgba(255, 255, 255, .08); --text: #eef0f6; --muted: #8c91a6; --a: #2ee6b6; --b: #5b8cff;
  min-height: 100vh; box-sizing: border-box; padding: 20px 16px 32px; color: var(--text);
  background: radial-gradient(900px 420px at 50% -80px, rgba(91, 140, 255, .22), transparent 70%), radial-gradient(600px 360px at 85% 10%, rgba(46, 230, 182, .12), transparent 70%), var(--bg); }
.q { position: relative; isolation: isolate; }
.glow { position: absolute; inset: 0; z-index: -1; pointer-events: none; background: radial-gradient(340px circle at var(--mx, -400px) var(--my, -400px), rgba(46, 230, 182, .13), transparent 70%); }
.wrap { max-width: 1080px; margin: 0 auto; display: flex; flex-direction: column; gap: 20px; }
svg { width: 16px; height: 16px; flex: none; }
button { font: inherit; cursor: pointer; }
button:disabled { opacity: .45; cursor: default; }
button:focus-visible, input:focus-visible { outline: 2px solid var(--b); outline-offset: 2px; }
small { font-size: 12px; color: var(--muted); }

.top { display: flex; justify-content: space-between; align-items: center; }
.brand { display: flex; align-items: center; gap: 10px; font-weight: 700; font-size: 17px; }
.brand em { font-style: normal; color: var(--a); }
.logo { display: grid; place-items: center; width: 34px; height: 34px; border-radius: 10px; background: linear-gradient(135deg, var(--a), var(--b)); color: #07121a; }
.live { display: flex; align-items: center; gap: 8px; padding: 6px 12px; border: 1px solid var(--line); border-radius: 99px; font-size: 12px; color: var(--muted); }
.live i { width: 7px; height: 7px; border-radius: 50%; background: var(--a); box-shadow: 0 0 10px var(--a); }

.hero { text-align: center; padding: 16px 0 4px; }
.hero h1 { margin: 4px 0 0; font-size: clamp(20px, 3vw, 28px); letter-spacing: -.5px; color: var(--text); }
.hero > p { margin: 8px 0 20px; color: var(--muted); }
.compose { display: flex; gap: 8px; max-width: 640px; margin: 0 auto; padding: 8px; border: 1px solid var(--line); border-radius: 16px; background: var(--panel); box-shadow: 0 20px 50px rgba(0, 0, 0, .35); }
.compose:focus-within { border-color: rgba(91, 140, 255, .6); }
.compose input { flex: 1; min-width: 0; padding: 0 12px; border: 0; background: transparent; color: var(--text); font: 500 16px ui-monospace, SFMono-Regular, Consolas, monospace; }
.compose input:focus { outline: none; }
.compose select { max-width: 45%; padding: 0 10px; border: 1px solid var(--line); border-radius: 11px; background: #1c1f2b; color: var(--text); font: 600 14px inherit; font-family: inherit; cursor: pointer; }
.current { margin: 14px 0 0; color: var(--a); font: 600 15px ui-monospace, SFMono-Regular, Consolas, monospace; overflow-wrap: anywhere; }
.actions { display: flex; justify-content: center; gap: 10px; margin-top: 12px; }
.btn2 { display: inline-flex; align-items: center; justify-content: center; gap: 8px; min-height: 42px; padding: 0 18px; border: 1px solid var(--line); border-radius: 11px; background: rgba(255, 255, 255, .05); color: var(--text); font-weight: 600; transition: background .15s, transform .15s; }
.btn2:not(:disabled):hover { background: rgba(255, 255, 255, .11); transform: translateY(-1px); }
.btn2.go, .btn2.go:not(:disabled):hover { border: 0; color: #06141a; background: linear-gradient(135deg, var(--a), var(--b)); }
.err { margin: 14px 0 0; color: #ff8080; }

.mail { display: grid; grid-template-columns: 340px minmax(0, 1fr); gap: 16px; }
.panel { border: 1px solid var(--line); border-radius: 18px; background: var(--panel); overflow: hidden; min-height: 440px; display: flex; flex-direction: column; }
.list { max-height: 620px; }
.list > header { display: flex; justify-content: space-between; align-items: center; padding: 12px 12px 12px 18px; border-bottom: 1px solid var(--line); font-weight: 600; }
.count { display: inline-block; min-width: 20px; margin-left: 4px; padding: 1px 6px; border-radius: 99px; background: rgba(46, 230, 182, .16); color: var(--a); font-size: 12px; text-align: center; }
.ghost { display: inline-flex; align-items: center; gap: 6px; padding: 6px 10px; border: 0; border-radius: 8px; background: transparent; color: var(--muted); font-size: 13px; }
.ghost:not(:disabled):hover { background: rgba(255, 107, 107, .12); color: #ff8080; }
.scroll { flex: 1; overflow-y: auto; padding: 8px; display: flex; flex-direction: column; gap: 4px; }
.item { display: flex; align-items: flex-start; border-radius: 12px; border: 1px solid transparent; }
.item:hover { background: rgba(255, 255, 255, .04); }
.item.on { background: rgba(91, 140, 255, .13); border-color: rgba(91, 140, 255, .35); }
.open { flex: 1; min-width: 0; display: flex; gap: 12px; padding: 12px 4px 12px 12px; border: 0; background: transparent; color: inherit; text-align: left; }
.avatar { display: grid; place-items: center; flex: none; width: 36px; height: 36px; border-radius: 50%; font-weight: 700; background: hsl(var(--h) 60% 45% / .28); color: hsl(var(--h) 80% 78%); }
.meta { min-width: 0; display: flex; flex-direction: column; gap: 2px; }
.meta > * { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.del { display: grid; place-items: center; width: 32px; height: 32px; margin: 8px 6px 0 0; border: 0; border-radius: 8px; background: transparent; color: var(--muted); }
.del:hover { background: rgba(255, 107, 107, .14); color: #ff8080; }
.empty { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; padding: 32px 16px; text-align: center; }
.ring { display: grid; place-items: center; width: 60px; height: 60px; border-radius: 50%; background: rgba(91, 140, 255, .1); color: var(--b); margin-bottom: 4px; }
.ring svg { width: 26px; height: 26px; }

.view { padding: 0; }
.subject { padding: 18px 22px; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
.subject h2 { margin: 0 0 4px; font-size: 19px; color: var(--text); }
.otp { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: 12px; margin: 16px 16px 0; padding: 14px 18px; border: 1px solid rgba(46, 230, 182, .3); border-radius: 14px; background: rgba(46, 230, 182, .08); }
.otp div { display: flex; flex-direction: column; }
.otp b { font: 700 32px ui-monospace, SFMono-Regular, Consolas, monospace; letter-spacing: 5px; color: var(--a); }
iframe, pre { margin: 16px; border: 0; border-radius: 12px; background: #fff; color: #141620; }
iframe { width: calc(100% - 32px); flex: 1; min-height: 420px; }
pre { padding: 18px; white-space: pre-wrap; overflow-wrap: anywhere; font-family: inherit; }

.stats { display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px; }
.about { margin-top: 32px; font-size: 14px; line-height: 1.7; opacity: .75; }
.about h2 { font-size: 18px; margin-bottom: 8px; }
.about ol { padding-left: 20px; list-style: decimal; }
.about p { margin-top: 8px; }
.about .more { margin-top: 20px; }
.about ul { padding-left: 20px; list-style: disc; }
.about a { color: var(--a); }
.stat { padding: 14px 16px; border: 1px solid var(--line); border-radius: 14px; background: var(--panel); display: flex; flex-direction: column; gap: 4px; }
.stat p { display: flex; justify-content: space-between; margin: 0; font-size: 13px; color: var(--muted); }
.stat p b { color: var(--text); font-variant-numeric: tabular-nums; }
.stat.accent > b { font-size: 26px; color: var(--a); font-variant-numeric: tabular-nums; }
footer { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 8px; font-size: 12px; color: var(--muted); }

@media (max-width: 820px) {
  .mail { grid-template-columns: 1fr; }
  .compose { flex-wrap: wrap; }
  .compose input { flex-basis: 100%; min-height: 42px; }
  .compose select { flex: 1; max-width: none; min-height: 42px; }
  .panel { min-height: 300px; }
  .list { max-height: 380px; }
  .stats { grid-template-columns: 1fr 1fr; }
}
@media (prefers-reduced-motion: reduce) { .btn2 { transition: none; } }
</style>
