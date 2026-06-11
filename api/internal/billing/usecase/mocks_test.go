package usecase

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
)

// Ручные моки для тестов usecase-слоя.

type mockPlanRepo struct {
	plans map[string]*domain.Plan // by slug
}

func (m *mockPlanRepo) FindBySlug(ctx context.Context, slug string) (*domain.Plan, error) {
	if p, ok := m.plans[slug]; ok {
		return p, nil
	}
	return nil, fmt.Errorf("plan not found")
}

func (m *mockPlanRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.Plan, error) {
	for _, p := range m.plans {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, fmt.Errorf("plan not found")
}

func (m *mockPlanRepo) FindAll(ctx context.Context) ([]*domain.Plan, error) {
	var out []*domain.Plan
	for _, p := range m.plans {
		out = append(out, p)
	}
	return out, nil
}

type mockInvoiceRepo struct {
	invoices       map[uuid.UUID]*domain.Invoice
	pendingRenewal *domain.Invoice
	stalePending   []*domain.Invoice
	canceled       []uuid.UUID
}

func newMockInvoiceRepo() *mockInvoiceRepo {
	return &mockInvoiceRepo{invoices: map[uuid.UUID]*domain.Invoice{}}
}

func (m *mockInvoiceRepo) Create(ctx context.Context, inv *domain.Invoice) error {
	cp := *inv
	m.invoices[inv.ID] = &cp
	return nil
}

func (m *mockInvoiceRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.Invoice, error) {
	if inv, ok := m.invoices[id]; ok {
		cp := *inv
		return &cp, nil
	}
	return nil, fmt.Errorf("invoice not found")
}

func (m *mockInvoiceRepo) FindByProviderPaymentID(ctx context.Context, providerPaymentID string) (*domain.Invoice, error) {
	for _, inv := range m.invoices {
		if inv.ProviderPaymentID == providerPaymentID {
			cp := *inv
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("invoice not found")
}

func (m *mockInvoiceRepo) FindByUserID(ctx context.Context, userID uuid.UUID, limit int) ([]*domain.Invoice, error) {
	var out []*domain.Invoice
	for _, inv := range m.invoices {
		if inv.UserID == userID {
			cp := *inv
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (m *mockInvoiceRepo) FindPendingRenewal(ctx context.Context, userID uuid.UUID) (*domain.Invoice, error) {
	if m.pendingRenewal != nil && m.pendingRenewal.UserID == userID {
		cp := *m.pendingRenewal
		return &cp, nil
	}
	return nil, nil
}

func (m *mockInvoiceRepo) FindStalePending(ctx context.Context, olderThan time.Time, limit int) ([]*domain.Invoice, error) {
	return m.stalePending, nil
}

func (m *mockInvoiceRepo) SetProviderPaymentID(ctx context.Context, id uuid.UUID, providerPaymentID string) error {
	if inv, ok := m.invoices[id]; ok {
		inv.ProviderPaymentID = providerPaymentID
	}
	return nil
}

func (m *mockInvoiceRepo) MarkCanceled(ctx context.Context, id uuid.UUID) error {
	m.canceled = append(m.canceled, id)
	if inv, ok := m.invoices[id]; ok && inv.Status == domain.InvoiceStatusPending {
		inv.Status = domain.InvoiceStatusCanceled
	}
	return nil
}

type mockCustomerRepo struct{ email string }

func (m *mockCustomerRepo) GetEmail(ctx context.Context, userID uuid.UUID) (string, error) {
	return m.email, nil
}

type mockSubscriptionRepo struct {
	subs            map[uuid.UUID]*domain.Subscription // by sub ID
	due             []*domain.Subscription
	savedRebill     map[uuid.UUID]string
	autoRenewSet    *bool
	claimed         []uuid.UUID
	claimDenied     bool // ClaimRenewalAttempt вернёт false (lease занят)
	downgraded      []uuid.UUID
	downgradedPlans []uuid.UUID
	pendingPlanSet  []*uuid.UUID
}

func newMockSubscriptionRepo() *mockSubscriptionRepo {
	return &mockSubscriptionRepo{
		subs:        map[uuid.UUID]*domain.Subscription{},
		savedRebill: map[uuid.UUID]string{},
	}
}

func (m *mockSubscriptionRepo) Create(ctx context.Context, sub *domain.Subscription) error {
	cp := *sub
	m.subs[sub.ID] = &cp
	return nil
}

func (m *mockSubscriptionRepo) FindByUserID(ctx context.Context, userID uuid.UUID) (*domain.Subscription, error) {
	for _, s := range m.subs {
		if s.UserID == userID {
			cp := *s
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("subscription not found")
}

func (m *mockSubscriptionRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.Subscription, error) {
	if s, ok := m.subs[id]; ok {
		cp := *s
		return &cp, nil
	}
	return nil, fmt.Errorf("subscription not found")
}

func (m *mockSubscriptionRepo) Update(ctx context.Context, sub *domain.Subscription) error {
	cp := *sub
	m.subs[sub.ID] = &cp
	return nil
}

func (m *mockSubscriptionRepo) Cancel(ctx context.Context, id uuid.UUID) error { return nil }

func (m *mockSubscriptionRepo) SetAutoRenew(ctx context.Context, userID uuid.UUID, enabled bool) error {
	m.autoRenewSet = &enabled
	return nil
}

func (m *mockSubscriptionRepo) SaveRebillID(ctx context.Context, subID uuid.UUID, rebillID, cardSummary string) error {
	m.savedRebill[subID] = rebillID
	if s, ok := m.subs[subID]; ok {
		s.RebillID = rebillID
		s.CardSummary = cardSummary
		s.AutoRenew = true
	}
	return nil
}

func (m *mockSubscriptionRepo) FindDueForRenewal(ctx context.Context, now time.Time, maxAttempts int, retryInterval time.Duration, limit int) ([]*domain.Subscription, error) {
	return m.due, nil
}

func (m *mockSubscriptionRepo) ClaimRenewalAttempt(ctx context.Context, subID uuid.UUID, retryInterval time.Duration) (bool, error) {
	if m.claimDenied {
		return false, nil
	}
	m.claimed = append(m.claimed, subID)
	if s, ok := m.subs[subID]; ok {
		s.RenewalAttempts++
	}
	return true, nil
}

func (m *mockSubscriptionRepo) SetPendingPlan(ctx context.Context, userID uuid.UUID, planID *uuid.UUID) error {
	m.pendingPlanSet = append(m.pendingPlanSet, planID)
	for _, s := range m.subs {
		if s.UserID == userID {
			s.PendingPlanID = planID
		}
	}
	return nil
}

func (m *mockSubscriptionRepo) DowngradeToFree(ctx context.Context, subID uuid.UUID, freePlanID uuid.UUID) error {
	m.downgraded = append(m.downgraded, subID)
	m.downgradedPlans = append(m.downgradedPlans, freePlanID)
	if s, ok := m.subs[subID]; ok {
		s.PlanID = freePlanID
		s.ExpiresAt = nil
		s.AutoRenew = false
	}
	return nil
}

type activationCall struct {
	params domain.ActivationParams
}

type mockActivationRepo struct {
	calls    []activationCall
	activate bool // что вернуть
	err      error
}

func (m *mockActivationRepo) ActivatePaid(ctx context.Context, p domain.ActivationParams) (bool, error) {
	m.calls = append(m.calls, activationCall{params: p})
	return m.activate, m.err
}

type mockProvider struct {
	name           string
	created        []domain.CreatePaymentParams
	createResp     *domain.ProviderPayment
	createErr      error
	charged        [][2]string // {paymentID, rebillID}
	chargeResp     *domain.ProviderPayment
	chargeErr      error
	getResp        map[string]*domain.ProviderPayment
	getErr         error
	savedRebillID  string
	savedRebillErr error
}

func (m *mockProvider) Name() string {
	if m.name == "" {
		return "mock"
	}
	return m.name
}

func (m *mockProvider) CreatePayment(ctx context.Context, p domain.CreatePaymentParams) (*domain.ProviderPayment, error) {
	m.created = append(m.created, p)
	return m.createResp, m.createErr
}

func (m *mockProvider) ChargeRecurrent(ctx context.Context, providerPaymentID, rebillID string) (*domain.ProviderPayment, error) {
	m.charged = append(m.charged, [2]string{providerPaymentID, rebillID})
	return m.chargeResp, m.chargeErr
}

func (m *mockProvider) GetPayment(ctx context.Context, providerPaymentID string) (*domain.ProviderPayment, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	if p, ok := m.getResp[providerPaymentID]; ok {
		return p, nil
	}
	return nil, fmt.Errorf("payment not found")
}

func (m *mockProvider) GetSavedRebillID(ctx context.Context, customerKey string) (string, error) {
	return m.savedRebillID, m.savedRebillErr
}

func (m *mockProvider) ParseNotification(r *http.Request) (*domain.PaymentNotification, error) {
	return nil, fmt.Errorf("not implemented in mock")
}
