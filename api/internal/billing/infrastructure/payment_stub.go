package infrastructure

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sync"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
)

// StubPaymentProvider — заглушка платёжного провайдера для разработки без ключей
// (PAYMENT_PROVIDER=stub). «Редирект» ведёт сразу на SuccessURL, любой платёж
// считается оплаченным — полный флоу (чекаут → result-поллинг → активация →
// автопродление воркером) работает офлайн.
type StubPaymentProvider struct {
	mu       sync.Mutex
	payments map[string]int64 // paymentID → amount, для сверки суммы в активации
}

func NewStubPaymentProvider() *StubPaymentProvider {
	return &StubPaymentProvider{payments: make(map[string]int64)}
}

func (p *StubPaymentProvider) Name() string { return "stub" }

func (p *StubPaymentProvider) CreatePayment(ctx context.Context, params domain.CreatePaymentParams) (*domain.ProviderPayment, error) {
	paymentID := "stub_" + uuid.NewString()
	p.mu.Lock()
	p.payments[paymentID] = params.Amount
	p.mu.Unlock()

	// Stub не уводит на внешнюю платёжную форму — «редирект» ведёт обратно на
	// result-страницу. Отдаём ОТНОСИТЕЛЬНЫЙ путь (без хоста), чтобы переход шёл
	// на текущий origin фронта и не зависел от APP_BASE_URL: если он не задан
	// (дефолт http://localhost:3000), абсолютный SuccessURL увёл бы прод на локалку.
	confirmationURL := params.SuccessURL
	if u, err := url.Parse(params.SuccessURL); err == nil && u.Path != "" {
		confirmationURL = u.RequestURI() // path + query, без схемы и хоста
	}

	return &domain.ProviderPayment{
		ID:              paymentID,
		Status:          domain.PaymentStatusPending,
		ConfirmationURL: confirmationURL,
		Amount:          params.Amount,
	}, nil
}

func (p *StubPaymentProvider) ChargeRecurrent(ctx context.Context, providerPaymentID, rebillID string) (*domain.ProviderPayment, error) {
	return p.GetPayment(ctx, providerPaymentID)
}

func (p *StubPaymentProvider) GetPayment(ctx context.Context, providerPaymentID string) (*domain.ProviderPayment, error) {
	p.mu.Lock()
	amount, ok := p.payments[providerPaymentID]
	p.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("stub payment not found: %s", providerPaymentID)
	}
	return &domain.ProviderPayment{
		ID:     providerPaymentID,
		Status: domain.PaymentStatusSucceeded,
		Amount: amount,
	}, nil
}

func (p *StubPaymentProvider) GetSavedRebillID(ctx context.Context, customerKey string) (string, error) {
	return "stub-rebill-" + customerKey, nil
}

func (p *StubPaymentProvider) ParseNotification(r *http.Request) (*domain.PaymentNotification, error) {
	return nil, fmt.Errorf("stub provider does not accept notifications")
}
