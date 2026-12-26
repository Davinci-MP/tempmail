// Cloudflare Email Worker: chuyển thư đến về máy chủ TempMail qua HTTPS.
// Cần một biến bí mật (Secret) tên INBOUND_KEY, trùng với INBOUND_KEY trong .env.
const ENDPOINT = 'https://mail.vextech.vn/public/inbound'

export default {
  async email(message, env) {
    if (message.rawSize > 10 * 1024 * 1024) {
      message.setReject('Message too large')
      return
    }
    const res = await fetch(ENDPOINT, {
      method: 'POST',
      headers: {
        'Content-Type': 'message/rfc822',
        'X-Inbound-Key': env.INBOUND_KEY,
        'X-Envelope-From': message.from,
        'X-Envelope-To': message.to,
      },
      body: await new Response(message.raw).arrayBuffer(),
    })
    if (res.ok) return
    if (res.status === 422) {
      message.setReject('Address not accepted')
      return
    }
    // Lỗi khác (sai khoá, máy chủ tắt…): báo lỗi để thấy trong log của Worker.
    throw new Error(`inbound failed: ${res.status}`)
  },
}
