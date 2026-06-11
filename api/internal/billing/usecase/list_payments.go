package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
)

type ListPaymentsUseCase struct {
	invoiceRepo domain.InvoiceRepository
	planRepo    domain.PlanRepository
}

func NewListPaymentsUseCase(invoiceRepo domain.InvoiceRepository, planRepo domain.PlanRepository) *ListPaymentsUseCase {
	return &ListPaymentsUseCase{invoiceRepo: invoiceRepo, planRepo: planRepo}
}

type PaymentItem struct {
	ID        uuid.UUID  `json:"id"`
	PlanSlug  string     `json:"plan_slug"`
	PlanName  string     `json:"plan_name"`
	Amount    int64      `json:"amount"` // в копейках
	Currency  string     `json:"currency"`
	Status    string     `json:"status"`  // pending | paid | canceled
	Purpose   string     `json:"purpose"` // initial | renewal
	CreatedAt time.Time  `json:"created_at"`
	PaidAt    *time.Time `json:"paid_at,omitempty"`
}

func (uc *ListPaymentsUseCase) Execute(ctx context.Context, userID uuid.UUID) ([]PaymentItem, error) {
	invoices, err := uc.invoiceRepo.FindByUserID(ctx, userID, 50)
	if err != nil {
		return nil, fmt.Errorf("list invoices: %w", err)
	}

	plans, err := uc.planRepo.FindAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	byID := make(map[uuid.UUID]*domain.Plan, len(plans))
	for _, p := range plans {
		byID[p.ID] = p
	}

	items := make([]PaymentItem, 0, len(invoices))
	for _, inv := range invoices {
		item := PaymentItem{
			ID:        inv.ID,
			Amount:    inv.Amount,
			Currency:  inv.Currency,
			Status:    inv.Status,
			Purpose:   inv.Purpose,
			CreatedAt: inv.CreatedAt,
			PaidAt:    inv.PaidAt,
		}
		if p, ok := byID[inv.PlanID]; ok {
			item.PlanSlug = p.Slug
			item.PlanName = p.Name
		}
		items = append(items, item)
	}
	return items, nil
}
