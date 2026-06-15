package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
)

type checkoutFix struct {
	uc          *CreateCheckoutUseCase
	invoiceRepo *mockInvoiceRepo
	subRepo     *mockSubscriptionRepo
	provider    *mockProvider
	pro         *domain.Plan
	ent         *domain.Plan
}

func checkoutFixture() *checkoutFix {
	pro := &domain.Plan{ID: uuid.New(), Slug: "pro", Name: "Pro", Price: 199000}
	ent := &domain.Plan{ID: uuid.New(), Slug: "enterprise", Name: "Enterprise", Price: 999000}
	free := &domain.Plan{ID: uuid.New(), Slug: "free", Name: "Free", Price: 0}
	planRepo := &mockPlanRepo{plans: map[string]*domain.Plan{"pro": pro, "enterprise": ent, "free": free}}
	invoiceRepo := newMockInvoiceRepo()
	subRepo := newMockSubscriptionRepo()
	provider := &mockProvider{
		createResp: &domain.ProviderPayment{
			ID: "pay-1", Status: domain.PaymentStatusPending,
			ConfirmationURL: "https://pay.example/form",
		},
	}
	uc := NewCreateCheckoutUseCase(planRepo, invoiceRepo, &mockCustomerRepo{email: "u@example.com"}, subRepo, provider, "https://app.example", false)
	return &checkoutFix{uc: uc, invoiceRepo: invoiceRepo, subRepo: subRepo, provider: provider, pro: pro, ent: ent}
}

func TestCreateCheckoutHappyPath(t *testing.T) {
	f := checkoutFixture()
	userID := uuid.New()

	resp, err := f.uc.Execute(context.Background(), CreateCheckoutRequest{UserID: userID, PlanSlug: "pro"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.ConfirmationURL != "https://pay.example/form" || resp.Scheduled {
		t.Errorf("resp = %+v", resp)
	}

	inv, err := f.invoiceRepo.FindByID(context.Background(), *resp.InvoiceID)
	if err != nil {
		t.Fatalf("invoice not created: %v", err)
	}
	if inv.Status != domain.InvoiceStatusPending || inv.Amount != f.pro.Price || inv.Purpose != domain.InvoicePurposeInitial {
		t.Errorf("invoice = %+v", inv)
	}
	if inv.ProviderPaymentID != "pay-1" {
		t.Errorf("ProviderPaymentID = %s", inv.ProviderPaymentID)
	}

	if len(f.provider.created) != 1 {
		t.Fatalf("provider calls = %d", len(f.provider.created))
	}
	p := f.provider.created[0]
	if p.Amount != f.pro.Price || !p.Recurrent || p.CustomerKey != userID.String() {
		t.Errorf("CreatePayment params = %+v", p)
	}
	if p.OrderID != resp.InvoiceID.String() {
		t.Errorf("OrderID = %s, want invoice id", p.OrderID)
	}
	if !strings.Contains(p.SuccessURL, "/payment/result?invoice_id=") {
		t.Errorf("SuccessURL = %s", p.SuccessURL)
	}
	if p.CustomerEmail != "u@example.com" {
		t.Errorf("CustomerEmail = %s", p.CustomerEmail)
	}
	if p.NotificationURL != "https://app.example/api/billing/webhook/tkassa" {
		t.Errorf("NotificationURL = %s", p.NotificationURL)
	}
}

// Локальный APP_BASE_URL (http://) — NotificationURL не отправляется.
func TestCreateCheckoutNoNotificationURLForHTTP(t *testing.T) {
	f := checkoutFixture()
	f.uc.appBaseURL = "http://localhost:3000"

	if _, err := f.uc.Execute(context.Background(), CreateCheckoutRequest{UserID: uuid.New(), PlanSlug: "pro"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := f.provider.created[0].NotificationURL; got != "" {
		t.Errorf("NotificationURL = %q, want empty for http base", got)
	}
}

// Даунгрейд активной платной подписки: без оплаты, планируется pending_plan.
func TestCreateCheckoutDowngradeScheduled(t *testing.T) {
	f := checkoutFixture()
	userID := uuid.New()
	future := time.Now().Add(15 * 24 * time.Hour)
	f.subRepo.Create(context.Background(), &domain.Subscription{
		ID: uuid.New(), UserID: userID, PlanID: f.ent.ID,
		Status: "active", ExpiresAt: &future,
	})

	resp, err := f.uc.Execute(context.Background(), CreateCheckoutRequest{UserID: userID, PlanSlug: "pro"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !resp.Scheduled || resp.EffectiveAt == nil {
		t.Fatalf("resp = %+v, want scheduled", resp)
	}
	if len(f.provider.created) != 0 {
		t.Error("downgrade must not create a payment")
	}
	if len(f.subRepo.pendingPlanSet) != 1 || f.subRepo.pendingPlanSet[0] == nil || *f.subRepo.pendingPlanSet[0] != f.pro.ID {
		t.Errorf("pendingPlanSet = %v, want pro id", f.subRepo.pendingPlanSet)
	}
}

// Обычная покупка платного тарифа (без активной платной подписки) — сразу оплата.
func TestCreateCheckoutImmediate(t *testing.T) {
	f := checkoutFixture()
	resp, err := f.uc.Execute(context.Background(), CreateCheckoutRequest{UserID: uuid.New(), PlanSlug: "pro"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.Scheduled || resp.ConfirmationURL == "" {
		t.Errorf("resp = %+v, want immediate checkout", resp)
	}
	if len(f.provider.created) != 1 {
		t.Error("purchase must create a payment")
	}
}

// Тариф в разработке (enterprise) нельзя оформить даже прямым вызовом API.
func TestCreateCheckoutComingSoonRejected(t *testing.T) {
	f := checkoutFixture()
	_, err := f.uc.Execute(context.Background(), CreateCheckoutRequest{UserID: uuid.New(), PlanSlug: "enterprise"})
	if !errors.Is(err, ErrPlanUnavailable) {
		t.Fatalf("err = %v, want ErrPlanUnavailable", err)
	}
	if len(f.provider.created) != 0 {
		t.Error("coming-soon plan must not create a payment")
	}
}

// Покупка более дешёвого тарифа с ИСТЁКШЕЙ подпиской — обычная покупка.
func TestCreateCheckoutExpiredSubBuysImmediately(t *testing.T) {
	f := checkoutFixture()
	userID := uuid.New()
	past := time.Now().Add(-24 * time.Hour)
	f.subRepo.Create(context.Background(), &domain.Subscription{
		ID: uuid.New(), UserID: userID, PlanID: f.ent.ID,
		Status: "active", ExpiresAt: &past,
	})

	resp, err := f.uc.Execute(context.Background(), CreateCheckoutRequest{UserID: userID, PlanSlug: "pro"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.Scheduled {
		t.Error("expired subscription must not schedule, must pay now")
	}
}

// Stub-провайдер на проде «подтверждает» любой платёж — оформление должно быть
// заблокировано, чтобы Pro не выдавался бесплатно.
func TestCreateCheckoutStubBlockedInProduction(t *testing.T) {
	pro := &domain.Plan{ID: uuid.New(), Slug: "pro", Name: "Pro", Price: 199000}
	planRepo := &mockPlanRepo{plans: map[string]*domain.Plan{"pro": pro}}
	provider := &mockProvider{name: "stub"}
	uc := NewCreateCheckoutUseCase(planRepo, newMockInvoiceRepo(), &mockCustomerRepo{email: "u@example.com"},
		newMockSubscriptionRepo(), provider, "https://app.example", true /* isProduction */)

	_, err := uc.Execute(context.Background(), CreateCheckoutRequest{UserID: uuid.New(), PlanSlug: "pro"})
	if !errors.Is(err, ErrPaymentUnavailable) {
		t.Fatalf("err = %v, want ErrPaymentUnavailable", err)
	}
	if len(provider.created) != 0 {
		t.Error("blocked checkout must not create a payment")
	}
}

// В dev stub работает как раньше — guard не срабатывает.
func TestCreateCheckoutStubAllowedInDev(t *testing.T) {
	pro := &domain.Plan{ID: uuid.New(), Slug: "pro", Name: "Pro", Price: 199000}
	planRepo := &mockPlanRepo{plans: map[string]*domain.Plan{"pro": pro}}
	provider := &mockProvider{
		name:       "stub",
		createResp: &domain.ProviderPayment{ID: "stub-1", Status: domain.PaymentStatusPending, ConfirmationURL: "/payment/result?invoice_id=x"},
	}
	uc := NewCreateCheckoutUseCase(planRepo, newMockInvoiceRepo(), &mockCustomerRepo{email: "u@example.com"},
		newMockSubscriptionRepo(), provider, "https://app.example", false /* dev */)

	if _, err := uc.Execute(context.Background(), CreateCheckoutRequest{UserID: uuid.New(), PlanSlug: "pro"}); err != nil {
		t.Fatalf("stub in dev must work: %v", err)
	}
}

func TestCreateCheckoutFreePlanRejected(t *testing.T) {
	f := checkoutFixture()

	_, err := f.uc.Execute(context.Background(), CreateCheckoutRequest{UserID: uuid.New(), PlanSlug: "free"})
	if !errors.Is(err, ErrFreePlan) {
		t.Fatalf("err = %v, want ErrFreePlan", err)
	}
	if len(f.provider.created) != 0 {
		t.Error("provider must not be called for free plan")
	}
}

func TestCreateCheckoutUnknownPlan(t *testing.T) {
	f := checkoutFixture()
	if _, err := f.uc.Execute(context.Background(), CreateCheckoutRequest{UserID: uuid.New(), PlanSlug: "nope"}); err == nil {
		t.Fatal("expected error for unknown plan")
	}
}

func TestCreateCheckoutProviderFailureCancelsInvoice(t *testing.T) {
	f := checkoutFixture()
	f.provider.createResp = nil
	f.provider.createErr = errors.New("provider down")

	_, err := f.uc.Execute(context.Background(), CreateCheckoutRequest{UserID: uuid.New(), PlanSlug: "pro"})
	if err == nil {
		t.Fatal("expected error")
	}
	if len(f.invoiceRepo.canceled) != 1 {
		t.Errorf("canceled invoices = %d, want 1", len(f.invoiceRepo.canceled))
	}
}
