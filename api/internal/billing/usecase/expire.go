package usecase

import (
	"context"
	"fmt"
	"time"

	"legalbot/services/internal/billing/domain"
	"legalbot/services/internal/pkg/logger"
)

// renewalGrace — окно, в течение которого истёкшая подписка с автопродлением
// не даунгрейдится: продление в руках воркера (3 попытки с шагом ≥24ч).
// Эффективные лимиты в этом окне — Free.
const renewalGrace = 3 * 24 * time.Hour

// SubscriptionResolver — lazy-даунгрейд истёкших подписок в точках чтения
// (CheckLimits, GetUserBilling). Фонового тикера для этого не нужно:
// истечение имеет значение только при обращении.
type SubscriptionResolver struct {
	subscriptionRepo domain.SubscriptionRepository
	planRepo         domain.PlanRepository
}

func NewSubscriptionResolver(subscriptionRepo domain.SubscriptionRepository, planRepo domain.PlanRepository) *SubscriptionResolver {
	return &SubscriptionResolver{subscriptionRepo: subscriptionRepo, planRepo: planRepo}
}

// EnsureCurrent возвращает актуальную подписку:
//   - не истекла → как есть;
//   - истекла, auto_renew и в grace-окне → строка НЕ мутируется (ждём воркер),
//     но возвращается «эффективная» Free-подписка для расчёта лимитов;
//   - истекла без шансов на продление → строка даунгрейдится на Free.
func (s *SubscriptionResolver) EnsureCurrent(ctx context.Context, sub *domain.Subscription) (*domain.Subscription, error) {
	if sub.Status != "active" || sub.ExpiresAt == nil || time.Now().Before(*sub.ExpiresAt) {
		return sub, nil
	}

	free, err := s.planRepo.FindBySlug(ctx, "free")
	if err != nil {
		return nil, fmt.Errorf("free plan not found: %w", err)
	}

	if sub.AutoRenew && sub.RebillID != "" && time.Now().Before(sub.ExpiresAt.Add(renewalGrace)) {
		// Эффективный Free на время grace: копия, БД не трогаем.
		effective := *sub
		effective.PlanID = free.ID
		return &effective, nil
	}

	if err := s.subscriptionRepo.DowngradeToFree(ctx, sub.ID, free.ID); err != nil {
		return nil, fmt.Errorf("downgrade to free: %w", err)
	}
	logger.FromCtx(ctx).Info("subscription_lazy_downgraded",
		"subscription_id", sub.ID.String(), "user_id", sub.UserID.String())

	return s.subscriptionRepo.FindByID(ctx, sub.ID)
}
