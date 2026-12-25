package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"tempmail/store"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

// AdminMailHandler: quản trị viên xem và xóa hộp thư của mọi người.
// Chỉ được gắn vào nhóm route có middleware.AdminOnly().
type AdminMailHandler struct {
	store *store.Store
}

func NewAdminMailHandler(s *store.Store) *AdminMailHandler {
	return &AdminMailHandler{store: s}
}

const adminMailPageSize = 50

// searchTerm lấy từ khóa từ query, giới hạn độ dài.
func searchTerm(c *gin.Context, key string) string {
	v := c.Query(key)
	if len(v) > 320 {
		v = v[:320]
	}
	return strings.ToValidUTF8(v, "")
}

// GET /api/admin/mailboxes?q=&msg=&domain_id=&page=
func (h *AdminMailHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	if page < 1 || page > 100000 {
		page = 1
	}
	domainID := 0
	if raw := c.Query("domain_id"); raw != "" {
		var ok bool
		if domainID, ok = parseDomainID(raw); !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Tên miền không hợp lệ"})
			return
		}
	}
	list, total, err := h.store.AdminListMailboxes(c.Request.Context(), searchTerm(c, "q"), searchTerm(c, "msg"), domainID, page, adminMailPageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không tải được danh sách hộp thư"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": list, "total": total, "page": page, "size": adminMailPageSize})
}

// GET /api/admin/mailboxes/:id/emails
func (h *AdminMailHandler) Emails(c *gin.Context) {
	id, err := parseUUID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Mã hộp thư không hợp lệ"})
		return
	}
	emails, err := h.store.AdminListEmails(c.Request.Context(), id, searchTerm(c, "msg"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không tải được thư"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": emails})
}

// GET /api/admin/mailboxes/:id/emails/:email_id
func (h *AdminMailHandler) Email(c *gin.Context) {
	id, err1 := parseUUID(c.Param("id"))
	emailID, err2 := parseUUID(c.Param("email_id"))
	if err1 != nil || err2 != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Mã không hợp lệ"})
		return
	}
	email, err := h.store.GetEmail(c.Request.Context(), emailID, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Không tìm thấy thư"})
		return
	}
	email.RawMessage = ""
	c.JSON(http.StatusOK, gin.H{"email": email})
}

// DELETE /api/admin/mailboxes/:id
func (h *AdminMailHandler) Delete(c *gin.Context) {
	id, err := parseUUID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Mã hộp thư không hợp lệ"})
		return
	}
	err = h.store.AdminDeleteMailbox(c.Request.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Hộp thư không còn tồn tại"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không xóa được hộp thư"})
		return
	}
	c.Status(http.StatusNoContent)
}

// parseDomainID chỉ nhận số nguyên dương trong phạm vi cột INT.
func parseDomainID(raw string) (int, bool) {
	n, err := strconv.ParseInt(raw, 10, 32)
	return int(n), err == nil && n > 0
}

// DELETE /api/admin/mailboxes?domain_id= - xóa hàng loạt hộp thư của một tên miền.
// Bắt buộc có domain_id để không bao giờ xóa nhầm toàn bộ hệ thống.
func (h *AdminMailHandler) DeleteByDomain(c *gin.Context) {
	domainID, ok := parseDomainID(c.Query("domain_id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Hãy chọn tên miền"})
		return
	}
	deleted, err := h.store.AdminDeleteDomainMailboxes(c.Request.Context(), domainID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Không xóa được hộp thư"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": deleted})
}
