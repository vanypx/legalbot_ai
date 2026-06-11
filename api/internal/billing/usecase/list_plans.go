package usecase

import (
	"context"
	"fmt"

	"legalbot/services/internal/billing/domain"
)

type ListPlansUseCase struct {
	planRepo domain.PlanRepository
}

func NewListPlansUseCase(planRepo domain.PlanRepository) *ListPlansUseCase {
	return &ListPlansUseCase{planRepo: planRepo}
}

type PlanItem struct {
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Price       int64    `json:"price"` // в копейках
	MaxRequests int      `json:"max_requests"`
	MaxDocs     int      `json:"max_docs"`
	Features    []string `json:"features"`
}

func (uc *ListPlansUseCase) Execute(ctx context.Context) ([]PlanItem, error) {
	plans, err := uc.planRepo.FindAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	items := make([]PlanItem, 0, len(plans))
	for _, p := range plans {
		items = append(items, PlanItem{
			Slug:        p.Slug,
			Name:        p.Name,
			Price:       p.Price,
			MaxRequests: p.MaxRequests,
			MaxDocs:     p.MaxDocs,
			Features:    p.Features,
		})
	}
	return items, nil
}
