<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Copy, Download, Layers } from '@lucide/vue'
import BaseModal from '../../components/ui/BaseModal.vue'
import { api } from '../../api/client'
import { copyText } from '../../composables/feedback'

const MAX = 500
const props = defineProps({ open: Boolean, domains: { type: Array, default: () => [] } })
const emit = defineEmits(['close', 'created'])

const count = ref(10)
const prefix = ref('')
const domainId = ref('')
const running = ref(false)
const made = ref([])
const error = ref('')
let stop = false

const usable = computed(() => props.domains.filter(d => d.is_active !== false && d.supports_single !== false))
const list = computed(() => made.value.join('\n'))
const invalid = computed(() => {
  const n = Number(count.value)
  if (!Number.isInteger(n) || n < 1 || n > MAX) return `Số lượng từ 1 đến ${MAX}`
  if (prefix.value && !/^[a-z0-9][a-z0-9._-]{0,19}$/.test(prefix.value)) return 'Tiền tố chỉ gồm chữ thường, số, . _ - (tối đa 20 ký tự)'
  return ''
})

watch(() => props.open, open => {
  if (!open) { stop = true; return }
  error.value = ''
  if (!usable.value.some(d => d.id === domainId.value)) domainId.value = usable.value[0]?.id || ''
})
onBeforeUnmount(() => { stop = true })

// Phần ngẫu nhiên để không ai đoán được địa chỉ của nhau.
function random() {
  const chars = 'abcdefghijklmnopqrstuvwxyz0123456789'
  return Array.from(crypto.getRandomValues(new Uint8Array(10)), b => chars[b % chars.length]).join('')
}
const sleep = ms => new Promise(r => setTimeout(r, ms))

async function run() {
  if (running.value || invalid.value || !domainId.value) return
  running.value = true
  stop = false
  error.value = ''
  made.value = []
  const total = Number(count.value)
  let retries = 0
  try {
    while (made.value.length < total && !stop) {
      try {
        const m = await api.createMailbox({ address: prefix.value + random(), mode: 'single', domain_id: domainId.value })
        made.value.push(m.full_address)
        retries = 0
      } catch (e) {
        retries += 1
        // gửi quá nhanh thì chờ, trùng tên thì thử tên khác
        if (e.status === 429 && retries <= 7) await sleep(10000)
        else if (e.status === 409 && /already taken/.test(e.message) && retries <= 5) continue
        else if (e.status === 409) throw new Error('Đã đạt số hộp thư tối đa mỗi người dùng. Tăng giới hạn trong Cài đặt hệ thống.')
        else throw e
      }
    }
  } catch (e) {
    error.value = e.message
  } finally {
    running.value = false
    if (made.value.length) emit('created')
  }
}

function download() {
  const a = document.createElement('a')
  a.href = URL.createObjectURL(new Blob([list.value + '\n'], { type: 'text/plain' }))
  a.download = `mail-${made.value.length}.txt`
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 1000)
}
</script>

<template>
  <BaseModal :open="open" title="Tạo hộp thư hàng loạt" :icon="Layers" @close="emit('close')">
    <form class="form" @submit.prevent="run">
      <label>Số lượng<input v-model.number="count" class="inp" type="number" min="1" :max="MAX" :disabled="running"></label>
      <label>Tiền tố (tuỳ chọn)<input v-model.trim="prefix" class="inp" placeholder="vd: shop." autocomplete="off" :disabled="running"></label>
      <label>Tên miền
        <select v-model="domainId" class="inp" :disabled="running">
          <option v-for="d in usable" :key="d.id" :value="d.id">@{{ d.base_domain || d.domain }}</option>
        </select>
      </label>
    </form>
    <p v-if="invalid" class="err-t">{{ invalid }}</p>
    <p v-if="error" class="err-t" role="alert">{{ error }}</p>
    <div class="actions">
      <button v-if="!running" type="button" class="btn btn-primary" :disabled="!!invalid || !domainId" @click="run">Tạo</button>
      <button v-else type="button" class="btn btn-secondary" @click="stop = true">Dừng</button>
      <span v-if="running || made.length" class="small muted" aria-live="polite">Đã tạo {{ made.length }} hộp</span>
    </div>
    <template v-if="made.length">
      <textarea class="inp out" readonly rows="8" :value="list" aria-label="Danh sách địa chỉ đã tạo" />
      <div class="actions">
        <button type="button" class="btn btn-secondary btn-sm" @click="copyText(list, 'Đã sao chép danh sách')"><Copy aria-hidden="true" />Sao chép</button>
        <button type="button" class="btn btn-secondary btn-sm" @click="download"><Download aria-hidden="true" />Tải file .txt</button>
      </div>
    </template>
  </BaseModal>
</template>

<style scoped>
.form { display: grid; gap: 10px; }
.form label { display: grid; gap: 4px; font-size: 13px; }
.actions { display: flex; align-items: center; gap: 10px; margin-top: 12px; }
.out { width: 100%; height: auto; margin-top: 12px; padding: 8px 10px; font-family: monospace; font-size: 13px; line-height: 1.6; }
</style>
