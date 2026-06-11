package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
)

type GetUserBillingUseCase struct {
	subscriptionRepo domain.SubscriptionRepository
	planRepo         domain.PlanRepository
	usageRepo        domain.UsageRepository
	resolver         *SubscriptionResolver
}

func NewGetUserBillingUseCase(
	subscriptionRepo domain.SubscriptionRepository,
	planRepo domain.PlanRepository,
	usageRepo domain.UsageRepository,
	resolver *SubscriptionResolver,
) *GetUserBillingUseCase {
	return &GetUserBillingUseCase{
		subscriptionRepo: subscriptionRepo,
		planRepo:         planRepo,
		usageRepo:        usageRepo,
		resolver:         resolver,
	}
}

type UserBillingResponse struct {
	PlanSlug      string     `json:"plan_slug"`
	PlanName      string     `json:"plan_name"`
	Status        string     `json:"status"`
	UsedRequests  int        `json:"used_requests"`
	LimitRequests int        `json:"limit_requests"`
	ExpiresAt     *time.Time `json:"expires_at"`
	AutoRenew     bool       `json:"auto_renew"`
	CardSummary   string     `json:"card_summary,omitempty"`
	PlanPrice     int64      `json:"plan_price"` // в копейках — для «спишется N ₽»
	// Запланированный даунгрейд (вступит в силу с expires_at).
	PendingPlanSlug string `json:"pending_plan_slug,omitempty"`
	PendingPlanName string `json:"pending_plan_name,omitempty"`
}

func (uc *GetUserBillingUseCase) Execute(ctx context.Context, userID uuid.UUID) (*UserBillingResponse, error) {
	sub, err := uc.subscriptionRepo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("subscription not found: %w", err)
	}

	sub, err = uc.resolver.EnsureCurrent(ctx, sub)
	if err != nil {
		return nil, fmt.Errorf("resolve subscription: %w", err)
	}

	plan, err := uc.planRepo.FindByID(ctx, sub.PlanID)
	if err != nil {
		return nil, fmt.Errorf("plan not found: %w", err)
	}

	periodStart := time.Now().AddDate(0, -1, 0)
	periodEnd := time.Now()
	used := 0
	if usage, _ := uc.usageRepo.GetByUserAndPeriod(ctx, userID, "requests", periodStart, periodEnd); usage != nil {
		used = usage.Count
	}

	resp := &UserBillingResponse{
		PlanSlug:      plan.Slug,
		PlanName:      plan.Name,
		Status:        sub.Status,
		UsedRequests:  used,
		LimitRequests: plan.MaxRequests,
		ExpiresAt:     sub.ExpiresAt,
		AutoRenew:     sub.AutoRenew,
		CardSummary:   sub.CardSummary,
		PlanPrice:     plan.Price,
	}
	if sub.PendingPlanID != nil {
		if pending, err := uc.planRepo.FindByID(ctx, *sub.PendingPlanID); err == nil {
			resp.PendingPlanSlug = pending.Slug
			resp.PendingPlanName = pending.Name
		}
	}
	return resp, nil
}
