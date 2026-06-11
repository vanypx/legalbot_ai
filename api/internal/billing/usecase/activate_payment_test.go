package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
)

type activateFixture struct {
	uc          *ActivatePaymentUseCase
	invoiceRepo *mockInvoiceRepo
	subRepo     *mockSubscriptionRepo
	activation  *mockActivationRepo
	provider    *mockProvider
	invoice     *domain.Invoice
	userID      uuid.UUID
}

func newActivateFixture(t *testing.T) *activateFixture {
	t.Helper()
	userID := uuid.New()
	inv := &domain.Invoice{
		ID:                uuid.New(),
		UserID:            userID,
		PlanID:            uuid.New(),
		Amount:            199000,
		Currency:          "RUB",
		Status:            domain.InvoiceStatusPending,
		Provider:          "mock",
		ProviderPaymentID: "pay-1",
		Purpose:           domain.InvoicePurposeInitial,
	}
	invoiceRepo := newMockInvoiceRepo()
	invoiceRepo.Create(context.Background(), inv)

	provider := &mockProvider{
		getResp: map[string]*domain.ProviderPayment{
			"pay-1": {ID: "pay-1", Status: domain.PaymentStatusSucceeded, Amount: 199000},
		},
	}
	activation := &mockActivationRepo{activate: true}
	subRepo := newMockSubscriptionRepo()
	uc := NewActivatePaymentUseCase(invoiceRepo, subRepo, activation, provider)
	return &activateFixture{uc: uc, invoiceRepo: invoiceRepo, subRepo: subRepo,
		activation: activation, provider: provider, invoice: inv, userID: userID}
}

func TestActivateViaNotificationSavesRebill(t *testing.T) {
	f := newActivateFixture(t)

	err := f.uc.HandleNotification(context.Background(), &domain.PaymentNotification{
		ProviderPaymentID: "pay-1",
		Status:            domain.PaymentStatusSucceeded,
		RebillID:          "rebill-77",
		CardSummary:       "430000******0777",
	})
	if err != nil {
		t.Fatalf("HandleNotification: %v", err)
	}

	if len(f.activation.calls) != 1 {
		t.Fatalf("activation calls = %d, want 1", len(f.activation.calls))
	}
	p := f.activation.calls[0].params
	if p.RebillID != "rebill-77" || !p.EnableAutoRenew || p.CardSummary != "430000******0777" {
		t.Errorf("activation params = %+v", p)
	}
	if p.PeriodMonths != 1 || p.PlanID != f.invoice.PlanID {
		t.Errorf("activation params = %+v", p)
	}
}

func TestActivateIdempotentOnPaidInvoice(t *testing.T) {
	f := newActivateFixture(t)
	f.invoiceRepo.invoices[f.invoice.ID].Status = domain.InvoiceStatusPaid

	resp, err := f.uc.PollForUser(context.Background(), f.userID, f.invoice.ID)
	if err != nil {
		t.Fatalf("PollForUser: %v", err)
	}
	if resp.Status != domain.InvoiceStatusPaid {
		t.Errorf("Status = %s", resp.Status)
	}
	if len(f.activation.calls) != 0 {
		t.Error("activation must not be called for paid invoice")
	}
}

func TestLateNotificationSavesRebillOnPaidInvoice(t *testing.T) {
	f := newActivateFixture(t)
	subID := uuid.New()
	f.subRepo.Create(context.Background(), &domain.Subscription{ID: subID, UserID: f.userID, Status: "active"})
	paid := f.invoiceRepo.invoices[f.invoice.ID]
	paid.Status = domain.InvoiceStatusPaid
	paid.SubscriptionID = &subID

	err := f.uc.HandleNotification(context.Background(), &domain.PaymentNotification{
		ProviderPaymentID: "pay-1",
		Status:            domain.PaymentStatusSucceeded,
		RebillID:          "rebill-late",
		CardSummary:       "430000******0777",
	})
	if err != nil {
		t.Fatalf("HandleNotification: %v", err)
	}
	if f.subRepo.savedRebill[subID] != "rebill-late" {
		t.Errorf("late rebill not saved: %v", f.subRepo.savedRebill)
	}
	if len(f.activation.calls) != 0 {
		t.Error("activation must not run again")
	}
}

func TestActivateViaPollingFallsBackToGetCardList(t *testing.T) {
	f := newActivateFixture(t)
	f.provider.savedRebillID = "rebill-from-cardlist"

	resp, err := f.uc.PollForUser(context.Background(), f.userID, f.invoice.ID)
	if err != nil {
		t.Fatalf("PollForUser: %v", err)
	}
	if resp.Status != domain.InvoiceStatusPaid {
		t.Errorf("Status = %s", resp.Status)
	}
	p := f.activation.calls[0].params
	if p.RebillID != "rebill-from-cardlist" || !p.EnableAutoRenew {
		t.Errorf("activation params = %+v", p)
	}
}

func TestActivateViaPollingWithoutRebillDisablesAutoRenew(t *testing.T) {
	f := newActivateFixture(t)
	f.provider.savedRebillID = "" // например, оплата через СБП

	if _, err := f.uc.PollForUser(context.Background(), f.userID, f.invoice.ID); err != nil {
		t.Fatalf("PollForUser: %v", err)
	}
	p := f.activation.calls[0].params
	if p.EnableAutoRenew || p.RebillID != "" {
		t.Errorf("activation params = %+v, want auto_renew disabled", p)
	}
}

func TestActivateAmountMismatchRefused(t *testing.T) {
	f := newActivateFixture(t)
	f.provider.getResp["pay-1"].Amount = 100 // не совпадает с 199000

	if _, err := f.uc.PollForUser(context.Background(), f.userID, f.invoice.ID); err == nil {
		t.Fatal("expected amount mismatch error")
	}
	if len(f.activation.calls) != 0 {
		t.Error("activation must not be called on amount mismatch")
	}
}

func TestActivateCanceledPayment(t *testing.T) {
	f := newActivateFixture(t)
	f.provider.getResp["pay-1"].Status = domain.PaymentStatusCanceled

	resp, err := f.uc.PollForUser(context.Background(), f.userID, f.invoice.ID)
	if err != nil {
		t.Fatalf("PollForUser: %v", err)
	}
	if resp.Status != domain.InvoiceStatusCanceled {
		t.Errorf("Status = %s, want canceled", resp.Status)
	}
	if len(f.invoiceRepo.canceled) != 1 {
		t.Error("invoice must be marked canceled")
	}
}

func TestActivatePendingPaymentNoMutation(t *testing.T) {
	f := newActivateFixture(t)
	f.provider.getResp["pay-1"].Status = domain.PaymentStatusPending

	resp, err := f.uc.PollForUser(context.Background(), f.userID, f.invoice.ID)
	if err != nil {
		t.Fatalf("PollForUser: %v", err)
	}
	if resp.Status != domain.InvoiceStatusPending {
		t.Errorf("Status = %s", resp.Status)
	}
	if len(f.activation.calls) != 0 || len(f.invoiceRepo.canceled) != 0 {
		t.Error("pending payment must not mutate anything")
	}
}

func TestPollForeignInvoiceNotFound(t *testing.T) {
	f := newActivateFixture(t)
	if _, err := f.uc.PollForUser(context.Background(), uuid.New(), f.invoice.ID); !errors.Is(err, ErrInvoiceNotFound) {
		t.Fatalf("err = %v, want ErrInvoiceNotFound", err)
	}
}

func TestNotificationUnknownPaymentIsOK(t *testing.T) {
	f := newActivateFixture(t)
	err := f.uc.HandleNotification(context.Background(), &domain.PaymentNotification{
		ProviderPaymentID: "unknown",
		Status:            domain.PaymentStatusSucceeded,
	})
	if err != nil {
		t.Fatalf("unknown payment must not error (stop retries): %v", err)
	}
}

func TestActivateRespectsPaidAt(t *testing.T) {
	f := newActivateFixture(t)
	before := time.Now()

	if _, err := f.uc.PollForUser(context.Background(), f.userID, f.invoice.ID); err != nil {
		t.Fatalf("PollForUser: %v", err)
	}
	p := f.activation.calls[0].params
	if p.PaidAt.Before(before) || p.PaidAt.After(time.Now()) {
		t.Errorf("PaidAt = %v", p.PaidAt)
	}
}
