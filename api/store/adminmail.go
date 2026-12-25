package store

import (
	"context"
	"strings"
	"time"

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

// AdminListMailboxes liệt kê hộp thư còn hạn của mọi tài khoản, mới nhất trước.
func (s *Store) AdminListMailboxes(ctx context.Context, q string, page, size int) ([]AdminMailbox, int, error) {
	// ký tự đại diện trong ô tìm kiếm được hiểu là ký tự thường
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(q)) + "%"
	const from = ` FROM mailboxes m JOIN accounts a ON a.id = m.account_id
		WHERE m.expires_at > NOW() AND (m.full_address ILIKE $1 OR a.username ILIKE $1)`

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*)`+from, pattern).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT m.id, m.full_address, a.username, m.created_at, m.expires_at,
		        (SELECT COUNT(*) FROM emails e WHERE e.mailbox_id = m.id)::INT`+from+
			` ORDER BY m.created_at DESC, m.id LIMIT $2 OFFSET $3`,
		pattern, size, (page-1)*size)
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
