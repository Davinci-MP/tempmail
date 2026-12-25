package handler

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"tempmail/model"
	"tempmail/store"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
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

// Tên dành riêng: dùng để xác minh quyền sở hữu tên miền hoặc dễ gây mạo danh.
var quickReserved = map[string]bool{
	"admin": true, "administrator": true, "postmaster": true, "hostmaster": true, "webmaster": true,
	"abuse": true, "root": true, "security": true, "ssl": true, "ssladmin": true, "support": true,
	"info": true, "noreply": true, "no-reply": true, "mailer-daemon": true,
}

var (
	quickLocal = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,63}$`)
	quickLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

// parseAddress kiểm tra địa chỉ người dùng tự nhập và tìm tên miền tương ứng.
func (h *QuickHandler) parseAddress(ctx context.Context, address string) (local, host string, domain *model.Domain, ok bool) {
	local, host, found := strings.Cut(address, "@")
	if !found || !quickLocal.MatchString(local) || quickReserved[local] || len(host) > 253 {
		return "", "", nil, false
	}
	if d, err := h.store.GetDomainByName(ctx, host); err == nil && d.IsActive && d.SupportsSingle && d.BaseDomain == host {
		return local, host, d, true
	}
	label, base, found := strings.Cut(host, ".")
	if !found || !quickLabel.MatchString(label) {
		return "", "", nil, false
	}
	if d, err := h.store.GetDomainByName(ctx, base); err == nil && d.IsActive && d.SupportsWildcard && d.BaseDomain == base {
		return local, host, d, true
	}
	return "", "", nil, false
}

// POST /public/quick/mailboxes - tạo địa chỉ ngẫu nhiên, hoặc địa chỉ người dùng chọn
func (h *QuickHandler) Create(c *gin.Context) {
	ctx := c.Request.Context()
	var req struct {
		Address string `json:"address"`
		Domain  string `json:"domain"` // tên miền được chọn khi tạo ngẫu nhiên
	}
	_ = c.ShouldBindJSON(&req) // không có body = địa chỉ ngẫu nhiên
	address := strings.ToLower(strings.TrimSpace(req.Address))

	guest, err := h.store.QuickGuestID(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không tạo được hộp thư"})
		return
	}

	var domain *model.Domain
	var local, host string
	if address != "" {
		var ok bool
		if local, host, domain, ok = h.parseAddress(ctx, address); !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Địa chỉ không hợp lệ: tên từ 3 ký tự, đúng tên miền của hệ thống"})
			return
		}
	} else {
		if want := strings.ToLower(strings.TrimSpace(req.Domain)); want != "" {
			d, err := h.store.GetDomainByName(ctx, want)
			if err != nil || !d.IsActive || d.BaseDomain != want {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Tên miền này không còn hoạt động"})
				return
			}
			domain = d
		}
		// Ưu tiên tên miền đơn (a@domain). Nếu chỉ có wildcard thì dùng tên miền con (a@xyz.domain).
		if name, err := h.store.GetSetting(ctx, "default_domain"); domain == nil && err == nil && strings.TrimSpace(name) != "" {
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
		host = domain.BaseDomain
		if !domain.SupportsSingle {
			host = store.GenerateRandomAddress()[:6] + "." + host
		}
		// Phần tên 16 ký tự ngẫu nhiên để không đoán được địa chỉ.
		local = (store.GenerateRandomAddress() + store.GenerateRandomAddress())[:16]
	}

	ttl := 30
	if v, err := h.store.GetSetting(ctx, "mailbox_ttl_minutes"); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			ttl = n
		}
	}

	mailbox, err := h.store.CreateMailboxWithLimit(ctx, guest, local, domain.ID, local+"@"+host, ttl, quickMaxActive)
	if errors.Is(err, store.ErrMailboxLimitReached) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Hệ thống đang đầy, vui lòng thử lại sau"})
		return
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		c.JSON(http.StatusConflict, gin.H{"error": "Địa chỉ đã được sử dụng, hãy chọn tên khác"})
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

// DELETE /public/quick/emails/:id - xóa một thư
func (h *QuickHandler) Delete(c *gin.Context) {
	m, ok := h.mailbox(c)
	if !ok {
		return
	}
	id, err := parseUUID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Mã thư không hợp lệ"})
		return
	}
	if err := h.store.DeleteEmail(c.Request.Context(), id, m.ID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Không tìm thấy thư"})
		return
	}
	c.Status(http.StatusNoContent)
}

// DELETE /public/quick/emails - xóa toàn bộ thư trong hộp
func (h *QuickHandler) DeleteAll(c *gin.Context) {
	m, ok := h.mailbox(c)
	if !ok {
		return
	}
	if err := h.store.DeleteMailboxEmails(c.Request.Context(), m.ID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không xóa được thư"})
		return
	}
	c.Status(http.StatusNoContent)
}

// GET /public/quick/domains - các tên miền để người dùng chọn
func (h *QuickHandler) Domains(c *gin.Context) {
	ctx := c.Request.Context()
	all, err := h.store.GetActiveDomains(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không tải được danh sách tên miền"})
		return
	}
	preferred, _ := h.store.GetSetting(ctx, "default_domain")
	preferred = strings.ToLower(strings.TrimSpace(preferred))
	out := make([]gin.H, 0, len(all))
	for _, d := range all {
		if !d.SupportsSingle && !d.SupportsWildcard {
			continue
		}
		item := gin.H{"domain": d.BaseDomain, "single": d.SupportsSingle}
		if d.BaseDomain == preferred {
			out = append([]gin.H{item}, out...)
		} else {
			out = append(out, item)
		}
	}
	c.JSON(http.StatusOK, gin.H{"domains": out})
}
