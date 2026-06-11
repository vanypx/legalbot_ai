package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
	"legalbot/services/internal/pkg/logger"
)

// CreateCheckoutUseCase создаёт счёт и платёж у провайдера, возвращает URL
// платёжной формы. Подписка НЕ трогается до подтверждения оплаты —
// активация происходит в ActivatePaymentUseCase (вебхук/поллинг).
type CreateCheckoutUseCase struct {
	planRepo        domain.PlanRepository
	invoiceRepo     domain.InvoiceRepository
	customerRepo    domain.CustomerRepository
	paymentProvider domain.PaymentProvider
	appBaseURL      string
}

func NewCreateCheckoutUseCase(
	planRepo domain.PlanRepository,
	invoiceRepo domain.InvoiceRepository,
	customerRepo domain.CustomerRepository,
	paymentProvider domain.PaymentProvider,
	appBaseURL string,
) *CreateCheckoutUseCase {
	return &CreateCheckoutUseCase{
		planRepo:        planRepo,
		invoiceRepo:     invoiceRepo,
		customerRepo:    customerRepo,
		paymentProvider: paymentProvider,
		appBaseURL:      appBaseURL,
	}
}

type CreateCheckoutRequest struct {
	UserID   uuid.UUID
	PlanSlug string
}

type CreateCheckoutResponse struct {
	InvoiceID       uuid.UUID `json:"invoice_id"`
	ConfirmationURL string    `json:"confirmation_url"`
}

var ErrFreePlan = errors.New("plan is free, nothing to pay")

func (uc *CreateCheckoutUseCase) Execute(ctx context.Context, req CreateCheckoutRequest) (*CreateCheckoutResponse, error) {
	plan, err := uc.planRepo.FindBySlug(ctx, req.PlanSlug)
	if err != nil {
		return nil, fmt.Errorf("plan not found: %w", err)
	}
	if plan.Price == 0 {
		return nil, ErrFreePlan
	}

	email, err := uc.customerRepo.GetEmail(ctx, req.UserID)
	if err != nil {
		return nil, fmt.Errorf("customer not found: %w", err)
	}

	now := time.Now()
	inv := &domain.Invoice{
		ID:        uuid.New(),
		UserID:    req.UserID,
		PlanID:    plan.ID,
		Amount:    plan.Price,
		Currency:  "RUB",
		Status:    domain.InvoiceStatusPending,
		Provider:  uc.paymentProvider.Name(),
		Purpose:   domain.InvoicePurposeInitial,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := uc.invoiceRepo.Create(ctx, inv); err != nil {
		return nil, fmt.Errorf("create invoice: %w", err)
	}

	resultURL := fmt.Sprintf("%s/payment/result?invoice_id=%s", uc.appBaseURL, inv.ID)
	payment, err := uc.paymentProvider.CreatePayment(ctx, domain.CreatePaymentParams{
		Amount:      plan.Price,
		OrderID:     inv.ID.String(),
		Description: fmt.Sprintf("Подписка «%s» на 1 месяц", plan.Name),
		// Родительский рекуррент-платёж: привязка карты для автопродления.
		Recurrent:       true,
		CustomerKey:     req.UserID.String(),
		SuccessURL:      resultURL,
		FailURL:         resultURL,
		NotificationURL: uc.appBaseURL + "/api/billing/webhook/tkassa",
		CustomerEmail:   email,
	})
	if err != nil {
		// Платёж не создан — счёт закрываем, пользователь попробует ещё раз.
		if cancelErr := uc.invoiceRepo.MarkCanceled(ctx, inv.ID); cancelErr != nil {
			logger.FromCtx(ctx).Warn("invoice_cancel_failed", "invoice_id", inv.ID.String(), "err", cancelErr.Error())
		}
		return nil, fmt.Errorf("create payment: %w", err)
	}

	if err := uc.invoiceRepo.SetProviderPaymentID(ctx, inv.ID, payment.ID); err != nil {
		return nil, fmt.Errorf("save provider payment id: %w", err)
	}

	logger.FromCtx(ctx).Info("checkout_created",
		"invoice_id", inv.ID.String(), "plan", plan.Slug, "amount", plan.Price, "provider_payment_id", payment.ID)

	return &CreateCheckoutResponse{
		InvoiceID:       inv.ID,
		ConfirmationURL: payment.ConfirmationURL,
	}, nil
}
