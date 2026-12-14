package postgres

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"mnglib/content/internal/app"
)

type Outbox struct {
	db *gorm.DB
}

var _ app.Outbox = (*Outbox)(nil)

func NewOutbox(db *gorm.DB) *Outbox {
	return &Outbox{db: db}
}

func (o *Outbox) Pending(ctx context.Context, limit int) ([]app.Event, error) {
	var events []app.Event
	err := o.db.WithContext(ctx).Table("outbox").Select("id, subject, payload").
		Order("id").Limit(limit).Find(&events).Error
	if err != nil {
		return nil, fmt.Errorf("list pending events: %w", err)
	}
	return events, nil
}

func (o *Outbox) Delete(ctx context.Context, id int64) error {
	if err := o.db.WithContext(ctx).Exec("DELETE FROM outbox WHERE id = ?", id).Error; err != nil {
		return fmt.Errorf("delete event %d: %w", id, err)
	}
	return nil
}
