package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
)

type renewFixture struct {
	uc          *RenewSubscriptionsUseCase
	subRepo     *mockSubscriptionRepo
	invoiceRepo *mockInvoiceRepo
	activation  *mockActivationRepo
	provider    *mockProvider
	sub         *domain.Subscription
	pro         *domain.Plan
	free        *domain.Plan
}

func newRenewFixture(t *testing.T) *renewFixture {
	t.Helper()
	pro := &domain.Plan{ID: uuid.New(), Slug: "pro", Name: "Pro", Price: 199000}
	free := &domain.Plan{ID: uuid.New(), Slug: "free", Name: "Free", Price: 0}
	planRepo := &mockPlanRepo{plans: map[string]*domain.Plan{"pro": pro, "free": free}}

	expired := time.Now().Add(-2 * time.Hour)
	sub := &domain.Subscription{
		ID: uuid.New(), UserID: uuid.New(), PlanID: pro.ID,
		Status: "active", ExpiresAt: &expired,
		AutoRenew: true, RebillID: "rebill-1",
	}
	subRepo := newMockSubscriptionRepo()
	subRepo.Create(context.Background(), sub)
	subRepo.due = []*domain.Subscription{sub}

	invoiceRepo := newMockInvoiceRepo()
	provider := &mockProvider{
		createResp: &domain.ProviderPayment{ID: "pay-renew", Status: domain.PaymentStatusPending},
		chargeResp: &domain.ProviderPayment{ID: "pay-renew", Status: domain.PaymentStatusSucceeded, Amount: 199000},
		getResp: map[string]*domain.ProviderPayment{
			"pay-renew": {ID: "pay-renew", Status: domain.PaymentStatusSucceeded, Amount: 199000},
		},
	}
	activation := &mockActivationRepo{activate: true}
	activateUC := NewActivatePaymentUseCase(invoiceRepo, subRepo, activation, provider)
	uc := NewRenewSubscriptionsUseCase(subRepo, invoiceRepo, planRepo, &mockCustomerRepo{email: "u@example.com"},
		provider, activateUC, "https://app.example")

	return &renewFixture{uc: uc, subRepo: subRepo, invoiceRepo: invoiceRepo,
		activation: activation, provider: provider, sub: sub, pro: pro, free: free}
}

func TestRenewHappyPath(t *testing.T) {
	f := newRenewFixture(t)

	f.uc.RunOnce(context.Background())

	if len(f.subRepo.claimed) != 1 {
		t.Errorf("claimed = %d, want 1 (lease до Charge)", len(f.subRepo.claimed))
	}
	if len(f.provider.charged) != 1 {
		t.Fatalf("charges = %d, want 1", len(f.provider.charged))
	}
	if f.provider.charged[0] != [2]string{"pay-renew", "rebill-1"} {
		t.Errorf("charge args = %v", f.provider.charged[0])
	}
	if len(f.activation.calls) != 1 {
		t.Fatalf("activation calls = %d, want 1", len(f.activation.calls))
	}
	// renewal-инвойс создан с purpose=renewal
	invs, _ := f.invoiceRepo.FindByUserID(context.Background(), f.sub.UserID, 10)
	if len(invs) != 1 || invs[0].Purpose != domain.InvoicePurposeRenewal {
		t.Errorf("invoices = %+v", invs)
	}
	if len(f.subRepo.downgraded) != 0 {
		t.Error("must not downgrade on success")
	}
}

// Анти-двойное-списание: висящий pending renewal-invoice с оплаченным платежом
// дорезолвливается через GetState БЕЗ нового Charge.
func TestRenewReconcilesPendingInvoiceWithoutNewCharge(t *testing.T) {
	f := newRenewFixture(t)
	pending := &domain.Invoice{
		ID: uuid.New(), UserID: f.sub.UserID, PlanID: f.pro.ID,
		Amount: 199000, Status: domain.InvoiceStatusPending,
		Purpose: domain.InvoicePurposeRenewal, ProviderPaymentID: "pay-stuck",
	}
	f.invoiceRepo.Create(context.Background(), pending)
	f.invoiceRepo.pendingRenewal = pending
	f.provider.getResp["pay-stuck"] = &domain.ProviderPayment{
		ID: "pay-stuck", Status: domain.PaymentStatusSucceeded, Amount: 199000,
	}

	f.uc.RunOnce(context.Background())

	if len(f.provider.charged) != 0 {
		t.Fatalf("charges = %d, want 0 (деньги уже списаны)", len(f.provider.charged))
	}
	if len(f.activation.calls) != 1 {
		t.Errorf("activation calls = %d, want 1 (reconcile)", len(f.activation.calls))
	}
	if len(f.subRepo.claimed) != 0 {
		t.Error("reconcile must not claim attempts")
	}
}

// Платёж в обработке у провайдера — не плодим новые списания.
func TestRenewPendingInProgressSkipsCharge(t *testing.T) {
	f := newRenewFixture(t)
	pending := &domain.Invoice{
		ID: uuid.New(), UserID: f.sub.UserID, PlanID: f.pro.ID,
		Amount: 199000, Status: domain.InvoiceStatusPending,
		Purpose: domain.InvoicePurposeRenewal, ProviderPaymentID: "pay-stuck",
	}
	f.invoiceRepo.Create(context.Background(), pending)
	f.invoiceRepo.pendingRenewal = pending
	f.provider.getResp["pay-stuck"] = &domain.ProviderPayment{
		ID: "pay-stuck", Status: domain.PaymentStatusPending,
	}

	f.uc.RunOnce(context.Background())

	if len(f.provider.charged) != 0 || len(f.activation.calls) != 0 {
		t.Error("in-progress payment must not trigger charge or activation")
	}
}

func TestRenewChargeFailureBumpsAttempt(t *testing.T) {
	f := newRenewFixture(t)
	f.provider.chargeResp = nil
	f.provider.chargeErr = errors.New("insufficient funds")

	f.uc.RunOnce(context.Background())

	if len(f.subRepo.claimed) != 1 {
		t.Errorf("claimed = %d, want 1", len(f.subRepo.claimed))
	}
	if len(f.invoiceRepo.canceled) != 1 {
		t.Errorf("canceled invoices = %d, want 1", len(f.invoiceRepo.canceled))
	}
	if len(f.subRepo.downgraded) != 0 {
		t.Error("first failure must not downgrade")
	}
}

func TestRenewFinalFailureDowngradesToFree(t *testing.T) {
	f := newRenewFixture(t)
	f.sub.RenewalAttempts = 2 // третья попытка — последняя
	f.subRepo.due = []*domain.Subscription{f.sub}
	f.provider.chargeResp = nil
	f.provider.chargeErr = errors.New("card expired")

	f.uc.RunOnce(context.Background())

	if len(f.subRepo.downgraded) != 1 {
		t.Fatalf("downgraded = %d, want 1", len(f.subRepo.downgraded))
	}
	if f.subRepo.downgradedPlans[0] != f.free.ID {
		t.Errorf("downgraded to plan %s, want free", f.subRepo.downgradedPlans[0])
	}
}

func TestRenewNothingDue(t *testing.T) {
	f := newRenewFixture(t)
	f.subRepo.due = nil

	f.uc.RunOnce(context.Background())

	if len(f.provider.charged) != 0 || len(f.activation.calls) != 0 || len(f.subRepo.claimed) != 0 {
		t.Error("no due subscriptions — nothing must happen")
	}
}

// Lease занят (конкурентный воркер успел первым) — никаких списаний.
func TestRenewClaimDeniedSkipsCharge(t *testing.T) {
	f := newRenewFixture(t)
	f.subRepo.claimDenied = true

	f.uc.RunOnce(context.Background())

	if len(f.provider.charged) != 0 || len(f.provider.created) != 0 {
		t.Error("denied claim must not create payments or charge")
	}
}

// Запланированный даунгрейд: продление списывает по pending-тарифу.
func TestRenewUsesPendingPlan(t *testing.T) {
	f := newRenewFixture(t)
	cheap := &domain.Plan{ID: uuid.New(), Slug: "lite", Name: "Lite", Price: 99000}
	f.uc.planRepo.(*mockPlanRepo).plans["lite"] = cheap
	f.sub.PendingPlanID = &cheap.ID
	f.subRepo.due = []*domain.Subscription{f.sub}
	f.provider.chargeResp = &domain.ProviderPayment{ID: "pay-renew", Status: domain.PaymentStatusSucceeded, Amount: 99000}
	f.provider.getResp["pay-renew"] = &domain.ProviderPayment{ID: "pay-renew", Status: domain.PaymentStatusSucceeded, Amount: 99000}

	f.uc.RunOnce(context.Background())

	if len(f.provider.created) != 1 {
		t.Fatalf("payments created = %d", len(f.provider.created))
	}
	if f.provider.created[0].Amount != cheap.Price {
		t.Errorf("charged amount = %d, want pending plan price %d", f.provider.created[0].Amount, cheap.Price)
	}
	if len(f.activation.calls) != 1 || f.activation.calls[0].params.PlanID != cheap.ID {
		t.Errorf("activation must switch to pending plan, calls = %+v", f.activation.calls)
	}
}

// Зависший оплаченный инвойс (вебхук не дошёл, юзер не вернулся) — фоновый
// reconcile активирует подписку; протухший без платежа — закрывается.
func TestReconcileStaleInvoices(t *testing.T) {
	f := newRenewFixture(t)
	f.subRepo.due = nil

	paidButStuck := &domain.Invoice{
		ID: uuid.New(), UserID: f.sub.UserID, PlanID: f.pro.ID,
		Amount: 199000, Status: domain.InvoiceStatusPending,
		Purpose: domain.InvoicePurposeInitial, ProviderPaymentID: "pay-lost",
	}
	deadNoPayment := &domain.Invoice{
		ID: uuid.New(), UserID: f.sub.UserID, PlanID: f.pro.ID,
		Amount: 199000, Status: domain.InvoiceStatusPending,
		Purpose: domain.InvoicePurposeInitial, // ProviderPaymentID пуст
	}
	f.invoiceRepo.Create(context.Background(), paidButStuck)
	f.invoiceRepo.Create(context.Background(), deadNoPayment)
	f.invoiceRepo.stalePending = []*domain.Invoice{paidButStuck, deadNoPayment}
	f.provider.getResp["pay-lost"] = &domain.ProviderPayment{
		ID: "pay-lost", Status: domain.PaymentStatusSucceeded, Amount: 199000,
	}

	f.uc.RunOnce(context.Background())

	if len(f.activation.calls) != 1 {
		t.Fatalf("activation calls = %d, want 1 (recovered payment)", len(f.activation.calls))
	}
	if f.activation.calls[0].params.InvoiceID != paidButStuck.ID {
		t.Error("recovered wrong invoice")
	}
	if len(f.invoiceRepo.canceled) != 1 || f.invoiceRepo.canceled[0] != deadNoPayment.ID {
		t.Errorf("dead invoice must be canceled, got %v", f.invoiceRepo.canceled)
	}
}
