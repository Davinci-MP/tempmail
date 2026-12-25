package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"tempmail/model"
	"tempmail/store"

	"github.com/gin-gonic/gin"
)

// Giới hạn tổng số hộp thư khách đang còn hạn, tránh bị tạo tràn database.
const quickMaxActive = 2000

// QuickHandler phục vụ trang "Nhận mail nhanh" (không cần đăng nhập).
type QuickHandler struct {
	store *store.Store
}

func NewQuickHandler(s *store.Store) *QuickHandler {
	return &QuickHandler{store: s}
}

// POST /public/quick/mailboxes - tạo địa chỉ ngẫu nhiên
func (h *QuickHandler) Create(c *gin.Context) {
	ctx := c.Request.Context()
	guest, err := h.store.QuickGuestID(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không tạo được hộp thư"})
		return
	}

	// Ưu tiên tên miền đơn (a@domain). Nếu chỉ có wildcard thì dùng tên miền con (a@xyz.domain).
	var domain *model.Domain
	if name, err := h.store.GetSetting(ctx, "default_domain"); err == nil && strings.TrimSpace(name) != "" {
		if d, err := h.store.GetDomainByName(ctx, name); err == nil && d.IsActive {
			domain = d
		}
	}
	if domain == nil {
		domain, err = h.store.GetRandomActiveDomainByCapability(ctx, store.DomainCapabilitySingle)
		if err != nil {
			domain, err = h.store.GetRandomActiveDomainByCapability(ctx, store.DomainCapabilityWildcard)
		}
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Chưa có tên miền nào hoạt động"})
			return
		}
	}
	host := domain.BaseDomain
	if !domain.SupportsSingle {
		host = store.GenerateRandomAddress()[:6] + "." + host
	}

	ttl := 30
	if v, err := h.store.GetSetting(ctx, "mailbox_ttl_minutes"); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			ttl = n
		}
	}

	// Phần tên 16 ký tự ngẫu nhiên để không đoán được địa chỉ.
	local := (store.GenerateRandomAddress() + store.GenerateRandomAddress())[:16]
	mailbox, err := h.store.CreateMailboxWithLimit(ctx, guest, local, domain.ID, local+"@"+host, ttl, quickMaxActive)
	if errors.Is(err, store.ErrMailboxLimitReached) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Hệ thống đang đầy, vui lòng thử lại sau"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không tạo được hộp thư"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"address": mailbox.FullAddress, "expires_at": mailbox.ExpiresAt})
}

// Địa chỉ đi trong header để không bị ghi vào log truy cập.
func (h *QuickHandler) mailbox(c *gin.Context) (*model.Mailbox, bool) {
	address := strings.ToLower(strings.TrimSpace(c.GetHeader("X-Quick-Address")))
	if address != "" && len(address) <= 320 {
		if m, err := h.store.QuickMailbox(c.Request.Context(), address); err == nil {
			return m, true
		}
	}
	c.JSON(http.StatusNotFound, gin.H{"error": "Địa chỉ không tồn tại hoặc đã hết hạn"})
	return nil, false
}

// GET /public/quick/emails - danh sách thư
func (h *QuickHandler) List(c *gin.Context) {
	m, ok := h.mailbox(c)
	if !ok {
		return
	}
	emails, _, err := h.store.ListEmails(c.Request.Context(), m.ID, 1, 50)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không tải được thư"})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"address": m.FullAddress, "expires_at": m.ExpiresAt, "data": emails})
}

// GET /public/quick/emails/:id - nội dung một thư
func (h *QuickHandler) Get(c *gin.Context) {
	m, ok := h.mailbox(c)
	if !ok {
		return
	}
	id, err := parseUUID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Mã thư không hợp lệ"})
		return
	}
	email, err := h.store.GetEmail(c.Request.Context(), id, m.ID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Không tìm thấy thư"})
		return
	}
	email.RawMessage = ""
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"email": email})
}
