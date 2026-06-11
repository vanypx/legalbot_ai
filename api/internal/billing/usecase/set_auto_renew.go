package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
	"legalbot/services/internal/pkg/logger"
)

// SetAutoRenewUseCase — переключатель автопродления.
// Выключить можно всегда; включить — только при привязанной карте (rebill_id).
type SetAutoRenewUseCase struct {
	subscriptionRepo domain.SubscriptionRepository
}

func NewSetAutoRenewUseCase(subscriptionRepo domain.SubscriptionRepository) *SetAutoRenewUseCase {
	return &SetAutoRenewUseCase{subscriptionRepo: subscriptionRepo}
}

var ErrNoLinkedCard = errors.New("no linked card for auto-renew")

func (uc *SetAutoRenewUseCase) Execute(ctx context.Context, userID uuid.UUID, enabled bool) error {
	if enabled {
		sub, err := uc.subscriptionRepo.FindByUserID(ctx, userID)
		if err != nil {
			return fmt.Errorf("subscription not found: %w", err)
		}
		if sub.RebillID == "" {
			return ErrNoLinkedCard
		}
	}
	if err := uc.subscriptionRepo.SetAutoRenew(ctx, userID, enabled); err != nil {
		return fmt.Errorf("set auto renew: %w", err)
	}
	logger.FromCtx(ctx).Info("auto_renew_changed", "user_id", userID.String(), "enabled", enabled)
	return nil
}
