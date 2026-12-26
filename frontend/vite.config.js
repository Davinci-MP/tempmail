import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// SEO: thay tiêu đề và mô tả lúc build, không phải sửa index.html.
const SEO_TITLE = 'MailBM888 - Mail tạm thời, nhận mã xác nhận miễn phí'
const SEO_DESC = 'Tạo email tạm thời @mailbm888.com trong một giây, không cần đăng ký. Nhận thư và mã xác nhận ngay trên web.'
const seo = () => ({
  name: 'seo',
  transformIndexHtml: html => html
    .replace(/<html lang="[^"]*"/, '<html lang="vi"')
    .replace(/<title>[\s\S]*?<\/title>/, `<title>${SEO_TITLE}</title>`)
    .replace(/<meta name="description"[^>]*>/, `<meta name="description" content="${SEO_DESC}" />
  <link rel="canonical" href="https://mailbm888.com/" />
  <meta property="og:type" content="website" />
  <meta property="og:url" content="https://mailbm888.com/" />
  <meta property="og:title" content="${SEO_TITLE}" />
  <meta property="og:description" content="${SEO_DESC}" />`),
})

// 开发时把后端接口代理到本地 API（默认 8080，可用 VITE_API_TARGET 覆盖）
const target = process.env.VITE_API_TARGET || 'http://localhost:8080'

export default defineConfig({
  plugins: [vue(), seo()],
  server: {
    port: 5173,
    proxy: {
      '/api': target,
      '/public': target,
      '/health': target,
    },
  },
  build: {
    outDir: 'dist',
    assetsDir: 'assets',
    chunkSizeWarningLimit: 600,
  },
})
