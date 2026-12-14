package app

import (
	"context"
	"fmt"
	"strings"

	"mnglib/content/internal/domain"
)

const reviewQueueLimit = 100

// ReviewItem is what an admin sees; viewers never get these extra fields.
type ReviewItem struct {
	domain.Source
	ExternalURL  string `json:"externalUrl,omitempty"`
	ReviewReason string `json:"reviewReason,omitempty"`
}

// ListForReview returns the oldest sources in one review state.
func (s *Service) ListForReview(ctx context.Context, userID string, status domain.ReviewStatus) ([]ReviewItem, error) {
	if err := s.requireAdmin(ctx, userID); err != nil {
		return nil, err
	}
	return s.sources.ListForReview(ctx, status, reviewQueueLimit)
}

// Moderate records an admin decision about a source.
func (s *Service) Moderate(ctx context.Context, userID string, sourceID int64, to domain.ReviewStatus, reason string) error {
	if err := s.requireAdmin(ctx, userID); err != nil {
		return err
	}
	if domain.ReviewFrom(to) == nil {
		return domain.ErrInvalidTransition
	}
	reason = strings.TrimSpace(reason)
	if to != domain.ReviewApproved && reason == "" {
		return domain.ErrReasonRequired
	}
	source, err := s.sources.GetByID(ctx, sourceID)
	if err != nil {
		return err
	}
	if to == domain.ReviewApproved {
		// Nobody approves their own content, and an unknown owner blocks approval.
		provider, err := s.providers.GetBySlug(ctx, source.ProviderID)
		if err != nil {
			return fmt.Errorf("check source owner: %w", err)
		}
		if provider.OwnerID != nil && *provider.OwnerID == userID {
			return domain.ErrForbidden
		}
	}
	if err := s.sources.Review(ctx, sourceID, to, userID, reason); err != nil {
		return err
	}
	if to == domain.ReviewTakenDown {
		// The decision is stored; a lost event must not undo a takedown.
		// shortcut: publish can be lost on a crash; the outbox (task 5.1) fixes it.
		if err := s.events.PublishSourceTakenDown(ctx, sourceID); err != nil {
			s.logger.Error("publish takedown failed", "sourceId", sourceID, "error", err)
		}
	}
	return nil
}

func (s *Service) requireAdmin(ctx context.Context, userID string) error {
	if userID == "" || s.roles == nil {
		return domain.ErrForbidden
	}
	allowed, err := s.roles.HasRole(ctx, userID, RoleAdmin)
	if err != nil {
		return fmt.Errorf("verify admin role: %w", err)
	}
	if !allowed {
		return domain.ErrForbidden
	}
	return nil
}
