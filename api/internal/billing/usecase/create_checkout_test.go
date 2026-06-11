package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
)

func checkoutFixture() (*CreateCheckoutUseCase, *mockInvoiceRepo, *mockProvider, *domain.Plan) {
	pro := &domain.Plan{ID: uuid.New(), Slug: "pro", Name: "Pro", Price: 199000}
	free := &domain.Plan{ID: uuid.New(), Slug: "free", Name: "Free", Price: 0}
	planRepo := &mockPlanRepo{plans: map[string]*domain.Plan{"pro": pro, "free": free}}
	invoiceRepo := newMockInvoiceRepo()
	provider := &mockProvider{
		createResp: &domain.ProviderPayment{
			ID: "pay-1", Status: domain.PaymentStatusPending,
			ConfirmationURL: "https://pay.example/form",
		},
	}
	uc := NewCreateCheckoutUseCase(planRepo, invoiceRepo, &mockCustomerRepo{email: "u@example.com"}, provider, "https://app.example")
	return uc, invoiceRepo, provider, pro
}

func TestCreateCheckoutHappyPath(t *testing.T) {
	uc, invoiceRepo, provider, pro := checkoutFixture()
	userID := uuid.New()

	resp, err := uc.Execute(context.Background(), CreateCheckoutRequest{UserID: userID, PlanSlug: "pro"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.ConfirmationURL != "https://pay.example/form" {
		t.Errorf("ConfirmationURL = %s", resp.ConfirmationURL)
	}

	inv, err := invoiceRepo.FindByID(context.Background(), resp.InvoiceID)
	if err != nil {
		t.Fatalf("invoice not created: %v", err)
	}
	if inv.Status != domain.InvoiceStatusPending || inv.Amount != pro.Price || inv.Purpose != domain.InvoicePurposeInitial {
		t.Errorf("invoice = %+v", inv)
	}
	if inv.ProviderPaymentID != "pay-1" {
		t.Errorf("ProviderPaymentID = %s", inv.ProviderPaymentID)
	}

	if len(provider.created) != 1 {
		t.Fatalf("provider calls = %d", len(provider.created))
	}
	p := provider.created[0]
	if p.Amount != pro.Price || !p.Recurrent || p.CustomerKey != userID.String() {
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
}

func TestCreateCheckoutFreePlanRejected(t *testing.T) {
	uc, _, provider, _ := checkoutFixture()

	_, err := uc.Execute(context.Background(), CreateCheckoutRequest{UserID: uuid.New(), PlanSlug: "free"})
	if !errors.Is(err, ErrFreePlan) {
		t.Fatalf("err = %v, want ErrFreePlan", err)
	}
	if len(provider.created) != 0 {
		t.Error("provider must not be called for free plan")
	}
}

func TestCreateCheckoutUnknownPlan(t *testing.T) {
	uc, _, _, _ := checkoutFixture()
	if _, err := uc.Execute(context.Background(), CreateCheckoutRequest{UserID: uuid.New(), PlanSlug: "nope"}); err == nil {
		t.Fatal("expected error for unknown plan")
	}
}

func TestCreateCheckoutProviderFailureCancelsInvoice(t *testing.T) {
	uc, invoiceRepo, provider, _ := checkoutFixture()
	provider.createResp = nil
	provider.createErr = errors.New("provider down")

	_, err := uc.Execute(context.Background(), CreateCheckoutRequest{UserID: uuid.New(), PlanSlug: "pro"})
	if err == nil {
		t.Fatal("expected error")
	}
	if len(invoiceRepo.canceled) != 1 {
		t.Errorf("canceled invoices = %d, want 1", len(invoiceRepo.canceled))
	}
}
