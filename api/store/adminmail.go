package store

import (
	"context"
	"strings"
	"time"

	"tempmail/model"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// AdminMailbox là một dòng trong trang "Tất cả hộp thư".
type AdminMailbox struct {
	ID          uuid.UUID `json:"id"`
	FullAddress string    `json:"full_address"`
	Owner       string    `json:"owner"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   time.Time `json:"expires_at"`
	EmailCount  int       `json:"email_count"`
}

// likePattern coi ký tự đại diện trong ô tìm kiếm là ký tự thường.
func likePattern(q string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(q)) + "%"
}

// emailMatches so khớp tiêu đề, người gửi và phần chữ của thư (bỏ thẻ HTML).
func emailMatches(param string) string {
	return `(e.subject ILIKE ` + param + ` OR e.sender ILIKE ` + param + ` OR
		(CASE WHEN e.body_text <> '' THEN e.body_text
		      ELSE regexp_replace(e.body_html, '<[^>]*>', ' ', 'g') END) ILIKE ` + param + `)`
}

// AdminListEmails liệt kê thư của một hộp, chỉ giữ thư khớp msg nếu có.
func (s *Store) AdminListEmails(ctx context.Context, mailboxID uuid.UUID, msg string) ([]model.EmailSummary, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT e.id, e.sender, e.subject, e.size_bytes, e.received_at FROM emails e
		 WHERE e.mailbox_id = $1 AND ($2 = '%%' OR `+emailMatches("$2")+`)
		 ORDER BY e.received_at DESC LIMIT 100`,
		mailboxID, likePattern(msg))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.EmailSummary])
}

// AdminListMailboxes liệt kê hộp thư còn hạn của mọi tài khoản, mới nhất trước.
func (s *Store) AdminListMailboxes(ctx context.Context, q, msg string, domainID, page, size int) ([]AdminMailbox, int, error) {
	pattern, content := likePattern(q), likePattern(msg)
	from := ` FROM mailboxes m JOIN accounts a ON a.id = m.account_id
		WHERE m.expires_at > NOW() AND (m.full_address ILIKE $1 OR a.username ILIKE $1)
		AND ($2 = '%%' OR EXISTS (SELECT 1 FROM emails e WHERE e.mailbox_id = m.id AND ` + emailMatches("$2") + `))
		AND ($3 = 0 OR m.domain_id = $3)`

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*)`+from, pattern, content, domainID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT m.id, m.full_address, a.username, m.created_at, m.expires_at,
		        (SELECT COUNT(*) FROM emails e WHERE e.mailbox_id = m.id)::INT`+from+
			` ORDER BY m.created_at DESC, m.id LIMIT $4 OFFSET $5`,
		pattern, content, domainID, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[AdminMailbox])
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// AdminDeleteMailbox xóa hộp thư của bất kỳ tài khoản nào (thư bị xóa theo).
func (s *Store) AdminDeleteMailbox(ctx context.Context, mailboxID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM mailboxes WHERE id = $1`, mailboxID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// AdminDeleteDomainMailboxes xóa mọi hộp thư của một tên miền, kể cả hộp đã hết
// hạn chưa được dọn (chúng cũng chặn việc xóa tên miền).
func (s *Store) AdminDeleteDomainMailboxes(ctx context.Context, domainID int) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM mailboxes WHERE domain_id = $1`, domainID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
