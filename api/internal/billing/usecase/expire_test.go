package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
)

func expireFixture() (*SubscriptionResolver, *mockSubscriptionRepo, *domain.Plan, *domain.Plan) {
	pro := &domain.Plan{ID: uuid.New(), Slug: "pro", Name: "Pro", Price: 199000, MaxRequests: 500}
	free := &domain.Plan{ID: uuid.New(), Slug: "free", Name: "Free", Price: 0, MaxRequests: 10}
	planRepo := &mockPlanRepo{plans: map[string]*domain.Plan{"pro": pro, "free": free}}
	subRepo := newMockSubscriptionRepo()
	return NewSubscriptionResolver(subRepo, planRepo), subRepo, pro, free
}

func TestEnsureCurrentActiveUntouched(t *testing.T) {
	resolver, _, pro, _ := expireFixture()
	future := time.Now().Add(24 * time.Hour)
	sub := &domain.Subscription{ID: uuid.New(), PlanID: pro.ID, Status: "active", ExpiresAt: &future}

	got, err := resolver.EnsureCurrent(context.Background(), sub)
	if err != nil {
		t.Fatalf("EnsureCurrent: %v", err)
	}
	if got.PlanID != pro.ID {
		t.Error("active subscription must be untouched")
	}
}

func TestEnsureCurrentFreeInfiniteUntouched(t *testing.T) {
	resolver, subRepo, _, free := expireFixture()
	sub := &domain.Subscription{ID: uuid.New(), PlanID: free.ID, Status: "active", ExpiresAt: nil}

	got, err := resolver.EnsureCurrent(context.Background(), sub)
	if err != nil {
		t.Fatalf("EnsureCurrent: %v", err)
	}
	if got.PlanID != free.ID || len(subRepo.downgraded) != 0 {
		t.Error("infinite Free must be untouched")
	}
}

// Истёкший Pro с auto_renew в grace-окне: эффективные лимиты Free,
// но строка подписки НЕ мутируется (продление в руках воркера).
func TestEnsureCurrentGraceWindowNoMutation(t *testing.T) {
	resolver, subRepo, pro, free := expireFixture()
	expired := time.Now().Add(-1 * time.Hour)
	sub := &domain.Subscription{
		ID: uuid.New(), PlanID: pro.ID, Status: "active", ExpiresAt: &expired,
		AutoRenew: true, RebillID: "rebill-1",
	}
	subRepo.Create(context.Background(), sub)

	got, err := resolver.EnsureCurrent(context.Background(), sub)
	if err != nil {
		t.Fatalf("EnsureCurrent: %v", err)
	}
	if got.PlanID != free.ID {
		t.Error("effective plan in grace must be Free")
	}
	if len(subRepo.downgraded) != 0 {
		t.Error("subscription row must not be mutated in grace window")
	}
	stored, _ := subRepo.FindByID(context.Background(), sub.ID)
	if stored.PlanID != pro.ID {
		t.Error("stored subscription must keep paid plan during grace")
	}
}

// Истёкший без автопродления — реальный даунгрейд строки.
func TestEnsureCurrentExpiredNoAutoRenewDowngrades(t *testing.T) {
	resolver, subRepo, pro, free := expireFixture()
	expired := time.Now().Add(-1 * time.Hour)
	sub := &domain.Subscription{
		ID: uuid.New(), PlanID: pro.ID, Status: "active", ExpiresAt: &expired,
		AutoRenew: false,
	}
	subRepo.Create(context.Background(), sub)

	got, err := resolver.EnsureCurrent(context.Background(), sub)
	if err != nil {
		t.Fatalf("EnsureCurrent: %v", err)
	}
	if len(subRepo.downgraded) != 1 {
		t.Fatal("expected real downgrade")
	}
	if got.PlanID != free.ID {
		t.Errorf("got plan %s, want free", got.PlanID)
	}
}

// Grace прошёл (3 дня) — даунгрейд даже при auto_renew.
func TestEnsureCurrentAfterGraceDowngrades(t *testing.T) {
	resolver, subRepo, pro, _ := expireFixture()
	expired := time.Now().Add(-4 * 24 * time.Hour)
	sub := &domain.Subscription{
		ID: uuid.New(), PlanID: pro.ID, Status: "active", ExpiresAt: &expired,
		AutoRenew: true, RebillID: "rebill-1",
	}
	subRepo.Create(context.Background(), sub)

	if _, err := resolver.EnsureCurrent(context.Background(), sub); err != nil {
		t.Fatalf("EnsureCurrent: %v", err)
	}
	if len(subRepo.downgraded) != 1 {
		t.Error("expected downgrade after grace window")
	}
}

// Интеграция с CheckLimits: истёкший Pro получает лимиты Free, а не жёсткий блок.
func TestCheckLimitsExpiredProGetsFreeLimits(t *testing.T) {
	pro := &domain.Plan{ID: uuid.New(), Slug: "pro", Name: "Pro", MaxRequests: 500, MaxDocs: 100}
	free := &domain.Plan{ID: uuid.New(), Slug: "free", Name: "Free", MaxRequests: 10, MaxDocs: 5}
	planRepo := &mockPlanRepo{plans: map[string]*domain.Plan{"pro": pro, "free": free}}
	subRepo := newMockSubscriptionRepo()

	expired := time.Now().Add(-1 * time.Hour)
	userID := uuid.New()
	subRepo.Create(context.Background(), &domain.Subscription{
		ID: uuid.New(), UserID: userID, PlanID: pro.ID, Status: "active", ExpiresAt: &expired,
	})

	resolver := NewSubscriptionResolver(subRepo, planRepo)
	uc := NewCheckLimitsUseCase(subRepo, &mockUsageRepo{}, planRepo, resolver)

	resp, err := uc.Execute(context.Background(), CheckLimitsRequest{
		UserID: userID, ResourceType: "requests", Amount: 1,
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !resp.Allowed {
		t.Errorf("expired pro must degrade to free limits, got: %+v", resp)
	}
	if resp.Limit != free.MaxRequests {
		t.Errorf("Limit = %d, want %d (free)", resp.Limit, free.MaxRequests)
	}
}

type mockUsageRepo struct{ count int }

func (m *mockUsageRepo) Create(ctx context.Context, usage *domain.Usage) error { return nil }
func (m *mockUsageRepo) GetByUserAndPeriod(ctx context.Context, userID uuid.UUID, resourceType string, start, end time.Time) (*domain.Usage, error) {
	return &domain.Usage{Count: m.count}, nil
}
func (m *mockUsageRepo) Increment(ctx context.Context, userID uuid.UUID, resourceType string, count int) error {
	return nil
}
