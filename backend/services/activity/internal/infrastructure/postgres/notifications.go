package postgres

import (
	"context"
	"fmt"

	"mnglib/activity/internal/domain"
)

// NotifyAvailable tells everyone who follows the title, once per episode or chapter.
func (r *Repo) NotifyAvailable(ctx context.Context, catalogID int64, kind string, number float64) error {
	// Content does not check that a chapter belongs to a manga, so the list kind must match.
	listKind := "anime"
	if kind == "chapter" {
		listKind = "manga"
	}
	const query = `
		INSERT INTO notifications (user_id, catalog_id, kind, number)
		SELECT user_id, catalog_id, ?, ? FROM user_lists
		WHERE catalog_id = ? AND kind = ? AND status <> ?
		ON CONFLICT (user_id, catalog_id, kind, number) DO NOTHING`

	err := r.db.WithContext(ctx).Exec(query, kind, number, catalogID, listKind, domain.StatusDropped).Error
	if err != nil {
		return fmt.Errorf("notify followers of %d: %w", catalogID, err)
	}
	return nil
}

// ListNotifications returns the newest first.
func (r *Repo) ListNotifications(ctx context.Context, userID string, limit int) ([]domain.Notification, error) {
	notifications := []domain.Notification{}
	err := r.db.WithContext(ctx).Table("notifications").
		Select("catalog_id, kind, number, created_at").
		Where("user_id = ?", userID).Order("id DESC").Limit(limit).
		Find(&notifications).Error
	if err != nil {
		return nil, fmt.Errorf("list notifications: %w", err)
	}
	return notifications, nil
}
