<script setup>
// Chữ ghép từ hạt vuông: rê chuột thì hạt bị đẩy ra rồi tự gom về.
import { onBeforeUnmount, onMounted, ref } from 'vue'
// Phông rộng, hình học (giấy phép OFL), đóng gói kèm trang nên không gọi CDN
import '@fontsource/unbounded/latin-800.css'

const props = defineProps({ text: { type: String, required: true } })
const canvas = ref(null)
const RADIUS = 90
const COLORS = ['#eef0f6', '#2ee6b6', '#5b8cff']
let ctx, observer, raf = 0, dots = [], width = 0, height = 0
let mouse = { x: -999, y: -999 }
const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches

function build() {
  const el = canvas.value
  if (!el || !el.clientWidth) return
  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  width = el.clientWidth
  height = el.clientHeight
  el.width = width * dpr
  el.height = height * dpr
  ctx = el.getContext('2d', { willReadFrequently: true })
  ctx.setTransform(1, 0, 0, 1, 0, 0)
  ctx.clearRect(0, 0, el.width, el.height)
  // vẽ chữ một lần để lấy mẫu vị trí các hạt
  const font = size => `800 ${size}px Unbounded, "Arial Black", Arial, sans-serif`
  ctx.font = font(100)
  const size = Math.min(height * 0.95, (width * 0.94 * 100) / ctx.measureText(props.text).width)
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  ctx.font = font(size)
  ctx.textAlign = 'center'
  ctx.textBaseline = 'middle'
  ctx.fillStyle = '#fff'
  ctx.fillText(props.text, width / 2, height / 2)
  const data = ctx.getImageData(0, 0, el.width, el.height).data
  const gap = width < 520 ? 3 : 4
  dots = []
  for (let y = 0; y < height; y += gap) {
    for (let x = 0; x < width; x += gap) {
      if (data[(Math.floor(y * dpr) * el.width + Math.floor(x * dpr)) * 4 + 3] < 128) continue
      const r = Math.random()
      dots.push({
        hx: x, hy: y, vx: 0, vy: 0,
        x: still ? x : x + (Math.random() - 0.5) * 120,
        y: still ? y : y + (Math.random() - 0.5) * 120,
        s: (width < 520 ? 0.9 : 1.2) + Math.random() * 1.3,
        c: r < 0.72 ? 0 : r < 0.9 ? 1 : 2,
      })
    }
  }
  wake()
}

function frame() {
  let moving = false
  ctx.clearRect(0, 0, width, height)
  for (let c = 0; c < COLORS.length; c++) {
    ctx.fillStyle = COLORS[c]
    for (const d of dots) {
      if (d.c !== c) continue
      const dx = d.x - mouse.x
      const dy = d.y - mouse.y
      const dist = Math.hypot(dx, dy)
      if (!still && dist < RADIUS && dist > 0.1) {
        const force = (1 - dist / RADIUS) * 3.2
        d.vx += (dx / dist) * force
        d.vy += (dy / dist) * force
      }
      d.vx = (d.vx + (d.hx - d.x) * 0.045) * 0.84
      d.vy = (d.vy + (d.hy - d.y) * 0.045) * 0.84
      d.x += d.vx
      d.y += d.vy
      if (Math.abs(d.vx) + Math.abs(d.vy) > 0.02) moving = true
      ctx.fillRect(d.x, d.y, d.s, d.s)
    }
  }
  // đứng yên thì dừng vẽ cho đỡ tốn máy
  raf = moving ? requestAnimationFrame(frame) : 0
}
function wake() { if (!raf && ctx) raf = requestAnimationFrame(frame) }

function move(e) {
  const box = canvas.value.getBoundingClientRect()
  mouse = { x: e.clientX - box.left, y: e.clientY - box.top }
  wake()
}
function leave() { mouse = { x: -999, y: -999 }; wake() }

onMounted(async () => {
  // chờ phông tải xong rồi mới lấy mẫu chữ
  await document.fonts?.load('800 100px Unbounded').catch(() => {})
  if (!canvas.value) return
  observer = new ResizeObserver(() => { if (canvas.value.clientWidth !== width) build() })
  observer.observe(canvas.value)
  build()
  window.addEventListener('pointermove', move, { passive: true })
  window.addEventListener('pointerup', leave, { passive: true })
  document.addEventListener('mouseleave', leave)
})
onBeforeUnmount(() => {
  cancelAnimationFrame(raf)
  observer?.disconnect()
  window.removeEventListener('pointermove', move)
  window.removeEventListener('pointerup', leave)
  document.removeEventListener('mouseleave', leave)
})
</script>

<template>
  <canvas ref="canvas" class="particles" aria-hidden="true" />
</template>

<style scoped>
.particles { display: block; width: 100%; height: clamp(90px, 18vw, 190px); }
</style>
