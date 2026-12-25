package store

import (
	"context"

	"tempmail/model"

	"github.com/google/uuid"
)

// Tài khoản khách cho trang "Nhận mail nhanh". is_active = FALSE nên không ai
// đăng nhập được bằng API key của nó, và người dùng thật không thể chiếm tên này.
const quickGuestName = "quick-guest"

// QuickGuestID trả về ID tài khoản khách, tạo mới nếu chưa có.
func (s *Store) QuickGuestID(ctx context.Context) (uuid.UUID, error) {
	var id uuid.UUID
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO accounts (username, api_key, is_active) VALUES ($1, $2, FALSE)
		 ON CONFLICT (username) DO NOTHING`,
		quickGuestName, generateAPIKey()); err != nil {
		return id, err
	}
	err := s.pool.QueryRow(ctx,
		`SELECT id FROM accounts WHERE username = $1 AND is_active = FALSE`,
		quickGuestName).Scan(&id)
	return id, err
}

// QuickMailbox chỉ tìm hộp thư còn hạn của tài khoản khách, nên hộp thư của
// người dùng có tài khoản không bao giờ bị đọc qua đường công khai.
func (s *Store) QuickMailbox(ctx context.Context, fullAddress string) (*model.Mailbox, error) {
	var m model.Mailbox
	err := s.pool.QueryRow(ctx,
		`SELECT m.id, m.account_id, m.address, m.domain_id, m.full_address, m.created_at, m.expires_at
		 FROM mailboxes m JOIN accounts a ON a.id = m.account_id
		 WHERE m.full_address = $1 AND m.expires_at > NOW()
		   AND a.username = $2 AND a.is_active = FALSE`,
		fullAddress, quickGuestName,
	).Scan(&m.ID, &m.AccountID, &m.Address, &m.DomainID, &m.FullAddress, &m.CreatedAt, &m.ExpiresAt)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// DeleteMailboxEmails xóa toàn bộ thư của một hộp thư, giữ lại địa chỉ.
func (s *Store) DeleteMailboxEmails(ctx context.Context, mailboxID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM emails WHERE mailbox_id = $1`, mailboxID)
	return err
}
