<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { ChevronLeft, ChevronRight, Inbox, Layers, RefreshCw, Trash2 } from '@lucide/vue'
import PageHeader from '../../components/ui/PageHeader.vue'
import BaseModal from '../../components/ui/BaseModal.vue'
import BulkCreateModal from './BulkCreateModal.vue'
import { confirm, toast } from '../../composables/feedback'
import { useSession } from '../../stores/session'
import { htmlToText } from '../../utils/otp'

const session = useSession()
const rows = ref([])
const total = ref(0)
const page = ref(1)
const size = ref(50)
const q = ref('')
const msg = ref('') // lọc theo nội dung thư
const domains = ref([])
const domainId = ref('')
const deleting = ref(false)
const bulkOpen = ref(false)
const loading = ref(false)
const error = ref('')
const box = ref(null) // hộp thư đang mở
const emails = ref([])
const email = ref(null)
const boxLoading = ref(false)
let seq = 0
let debounce = null

const pages = computed(() => Math.max(1, Math.ceil(total.value / size.value)))
const srcdoc = computed(() => email.value?.body_html
  ? `<!doctype html><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data: cid:; style-src 'unsafe-inline'"><base target="_blank">${email.value.body_html}`
  : '')
const when = d => new Date(d).toLocaleString('vi-VN', { timeZone: 'Asia/Ho_Chi_Minh', hour12: false })
const ownerLabel = name => (name === 'quick-guest' ? 'Trang nhận mail (không đăng nhập)' : name)

async function call(path, method = 'GET') {
  const res = await fetch(`/api/admin/mailboxes${path}`, { method, headers: { Authorization: `Bearer ${session.apiKey}` } })
  const data = res.status === 204 ? {} : await res.json().catch(() => ({}))
  if (!res.ok) throw new Error(data.error || `Lỗi ${res.status}`)
  return data
}

async function load(p = page.value) {
  const mine = ++seq
  loading.value = true
  try {
    const d = await call(`?page=${p}&q=${encodeURIComponent(q.value.trim())}&msg=${encodeURIComponent(msg.value.trim())}&domain_id=${domainId.value}`)
    if (mine !== seq) return
    rows.value = d.data || []
    total.value = d.total
    page.value = d.page
    size.value = d.size
    error.value = ''
    // trang cuối vừa bị xóa hết thì lùi lại
    if (!rows.value.length && d.total && p > 1) await load(p - 1)
  } catch (e) {
    if (mine === seq) error.value = e.message
  } finally {
    if (mine === seq) loading.value = false
  }
}

async function loadDomains() {
  try {
    const res = await fetch('/api/domains', { headers: { Authorization: `Bearer ${session.apiKey}` } })
    const data = await res.json()
    domains.value = (Array.isArray(data) ? data : data.domains) || []
  } catch { /* không có danh sách thì chỉ mất bộ lọc */ }
}

async function removeDomain() {
  const d = domains.value.find(x => x.id === domainId.value)
  if (!d || deleting.value) return
  const name = d.base_domain || d.domain
  deleting.value = true
  try {
    // đếm lại không kèm từ khóa: nút này xóa cả tên miền, không chỉ phần đang lọc
    const all = await call(`?domain_id=${d.id}`)
    const ok = await confirm({
      title: 'Xóa hàng loạt',
      message: `Xóa TẤT CẢ hộp thư của ${name}?`,
      detail: `Hiện có ${all.total} hộp thư còn hạn. Mọi hộp và thư của tên miền này sẽ mất, không khôi phục được. Ô tìm kiếm không giới hạn phạm vi xóa.`,
      confirmText: 'Xóa tất cả',
      danger: true,
    })
    if (!ok) return
    const res = await call(`?domain_id=${d.id}`, 'DELETE')
    toast.success(`Đã xóa ${res.deleted} hộp thư của ${name}`)
    box.value = null
    await load(1)
  } catch (e) {
    toast.error(e.message)
  } finally {
    deleting.value = false
  }
}

function search() {
  clearTimeout(debounce)
  debounce = setTimeout(() => load(1), 300)
}

async function openBox(m) {
  box.value = m
  emails.value = []
  email.value = null
  boxLoading.value = true
  try {
    const d = await call(`/${m.id}/emails?msg=${encodeURIComponent(msg.value.trim())}`)
    if (box.value?.id !== m.id) return
    emails.value = d.data || []
    if (emails.value.length) await openEmail(emails.value[0].id)
  } catch (e) {
    toast.error(e.message)
  } finally {
    boxLoading.value = false
  }
}

async function openEmail(id) {
  const boxId = box.value.id
  try {
    const d = await call(`/${boxId}/emails/${id}`)
    if (box.value?.id === boxId) email.value = d.email
  } catch (e) {
    toast.error(e.message)
  }
}

async function remove(m) {
  const ok = await confirm({
    title: 'Xóa hộp thư',
    message: `Xóa hộp thư ${m.full_address}?`,
    detail: 'Toàn bộ thư trong hộp sẽ mất và không khôi phục được.',
    confirmText: 'Xóa',
    danger: true,
  })
  if (!ok) return
  try {
    await call(`/${m.id}`, 'DELETE')
    toast.success('Đã xóa hộp thư')
    if (box.value?.id === m.id) box.value = null
    await load()
  } catch (e) {
    toast.error(e.message)
  }
}

onMounted(() => { loadDomains(); load(1) })
onBeforeUnmount(() => clearTimeout(debounce))
</script>

<template>
  <PageHeader title="Tất cả hộp thư" :sub="`${total} hộp thư còn hạn`">
    <template #actions>
      <button type="button" class="btn btn-primary" @click="bulkOpen = true">
        <Layers aria-hidden="true" />Tạo hàng loạt
      </button>
      <button type="button" class="btn btn-secondary" :disabled="loading" @click="load()">
        <RefreshCw :class="{ spin: loading }" aria-hidden="true" />Làm mới
      </button>
    </template>
  </PageHeader>

  <div class="filters">
    <input v-model="q" class="inp" type="search" placeholder="Địa chỉ hoặc tài khoản" aria-label="Tìm hộp thư" @input="search">
    <input v-model="msg" class="inp" type="search" placeholder="Nội dung thư: tiêu đề, người gửi, mã…" aria-label="Lọc theo nội dung thư" @input="search">
    <select v-model="domainId" class="inp" aria-label="Lọc theo tên miền" @change="load(1)">
      <option value="">Mọi tên miền</option>
      <option v-for="d in domains" :key="d.id" :value="d.id">{{ d.base_domain || d.domain }}</option>
    </select>
  </div>
  <p v-if="error" class="err-t" role="alert">{{ error }}</p>

  <section class="card">
    <p v-if="!rows.length" class="muted pad">{{ loading ? 'Đang tải…' : 'Không có hộp thư nào' }}</p>
    <div v-else class="table-wrap">
      <table class="tbl">
        <thead>
          <tr><th>Địa chỉ</th><th>Tài khoản</th><th class="num">Số thư</th><th>Tạo lúc</th><th>Hết hạn</th><th class="act"><span class="sr-only">Thao tác</span></th></tr>
        </thead>
        <tbody>
          <tr v-for="m in rows" :key="m.id">
            <td><button type="button" class="link mono" @click="openBox(m)">{{ m.full_address }}</button></td>
            <td>{{ ownerLabel(m.owner) }}</td>
            <td class="num">{{ m.email_count }}</td>
            <td class="muted nowrap">{{ when(m.created_at) }}</td>
            <td class="muted nowrap">{{ when(m.expires_at) }}</td>
            <td class="act">
              <button type="button" class="icon-btn icon-btn-sm danger" :aria-label="`Xóa hộp thư ${m.full_address}`" title="Xóa hộp thư" @click="remove(m)">
                <Trash2 aria-hidden="true" />
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="pages > 1" class="pager">
      <span class="small muted">Trang {{ page }} / {{ pages }}</span>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="page <= 1 || loading" @click="load(page - 1)"><ChevronLeft aria-hidden="true" />Trước</button>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="page >= pages || loading" @click="load(page + 1)">Sau<ChevronRight aria-hidden="true" /></button>
    </div>
  </section>

  <div v-if="domainId" class="danger-corner">
    <button type="button" class="bulk" :disabled="deleting" @click="removeDomain">
      <Trash2 aria-hidden="true" />Xóa tất cả thư của tên miền này
    </button>
  </div>

  <BulkCreateModal :open="bulkOpen" :domains="domains" @close="bulkOpen = false" @created="load(1)" />

  <BaseModal :open="!!box" :title="box?.full_address || ''" :icon="Inbox" @close="box = null">
    <p v-if="boxLoading" class="muted">Đang tải…</p>
    <p v-else-if="!emails.length" class="muted">{{ msg.trim() ? 'Không có thư khớp bộ lọc.' : 'Hộp thư này chưa có thư.' }}</p>
    <template v-else>
      <p v-if="msg.trim()" class="small muted">Chỉ hiện thư khớp “{{ msg.trim() }}”</p>
      <div class="mails">
        <button v-for="e in emails" :key="e.id" type="button" class="mail-row" :class="{ on: e.id === email?.id }" @click="openEmail(e.id)">
          <strong>{{ e.subject || '(Không có tiêu đề)' }}</strong>
          <span class="small muted">{{ e.sender }} · {{ when(e.received_at) }}</span>
        </button>
      </div>
      <template v-if="email">
        <iframe v-if="srcdoc" :key="email.id" title="Nội dung thư" sandbox="allow-popups allow-popups-to-escape-sandbox" referrerpolicy="no-referrer" :srcdoc="srcdoc" />
        <pre v-else>{{ email.body_text || htmlToText(email.body_html || '') || '(Thư trống)' }}</pre>
      </template>
    </template>
  </BaseModal>
</template>

<style scoped>
.filters { display: flex; flex-wrap: wrap; gap: 10px; margin-bottom: 12px; }
.filters > * { flex: 1 1 200px; width: auto; min-width: 0; }
.filters select { flex: 0 1 220px; }
.danger-corner { display: flex; justify-content: flex-end; margin-top: 28px; }
.bulk { display: inline-flex; align-items: center; gap: 6px; padding: 5px 10px; border: 1px solid transparent; border-radius: 8px; background: none; color: #c0392b; font-size: 12px; cursor: pointer; opacity: .75; }
.bulk:hover:not(:disabled) { opacity: 1; border-color: currentColor; }
.bulk:disabled { cursor: default; opacity: .4; }
.bulk svg { width: 14px; height: 14px; }
.pad { padding: 20px; }
.link { border: 0; background: none; padding: 0; color: inherit; text-decoration: underline; cursor: pointer; text-align: left; }
.mails { display: flex; flex-direction: column; max-height: 180px; overflow-y: auto; margin-bottom: 12px; }
.mail-row { display: flex; flex-direction: column; flex: none; text-align: left; padding: 8px 10px; border: 0; border-radius: 8px; background: transparent; color: inherit; cursor: pointer; overflow-wrap: anywhere; }
.mail-row:hover, .mail-row.on { background: rgba(128, 128, 128, .14); }
iframe { width: 100%; height: 360px; border: 0; border-radius: 8px; background: #fff; }
pre { white-space: pre-wrap; overflow-wrap: anywhere; max-height: 360px; overflow-y: auto; }
</style>
