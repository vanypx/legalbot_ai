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

// ActivatePaymentUseCase — общее ядро активации оплаты для вебхука, поллинга
// с result-страницы и воркера продления. Статус платежа всегда перепроверяется
// через GetPayment (телу нотификации не доверяем), активация атомарна и
// идемпотентна (PaymentActivationRepository).
//
// Инвариант RebillId: auto_renew включается только при сохранённом rebill_id.
// Он приходит исключительно в нотификации; при активации поллингом —
// fallback GetSavedRebillID (GetCardList).
type ActivatePaymentUseCase struct {
	invoiceRepo      domain.InvoiceRepository
	subscriptionRepo domain.SubscriptionRepository
	activationRepo   domain.PaymentActivationRepository
	paymentProvider  domain.PaymentProvider
}

func NewActivatePaymentUseCase(
	invoiceRepo domain.InvoiceRepository,
	subscriptionRepo domain.SubscriptionRepository,
	activationRepo domain.PaymentActivationRepository,
	paymentProvider domain.PaymentProvider,
) *ActivatePaymentUseCase {
	return &ActivatePaymentUseCase{
		invoiceRepo:      invoiceRepo,
		subscriptionRepo: subscriptionRepo,
		activationRepo:   activationRepo,
		paymentProvider:  paymentProvider,
	}
}

type PaymentStatusResponse struct {
	InvoiceID uuid.UUID  `json:"invoice_id"`
	Status    string     `json:"status"` // pending | paid | canceled
	PaidAt    *time.Time `json:"paid_at,omitempty"`
}

var ErrInvoiceNotFound = errors.New("invoice not found")

// HandleNotification обрабатывает проверенную (подпись) нотификацию провайдера.
// Неизвестный платёж — не ошибка: отвечаем OK, чтобы провайдер перестал ретраить.
func (uc *ActivatePaymentUseCase) HandleNotification(ctx context.Context, n *domain.PaymentNotification) error {
	inv, err := uc.invoiceRepo.FindByProviderPaymentID(ctx, n.ProviderPaymentID)
	if err != nil {
		logger.FromCtx(ctx).Warn("notification_unknown_payment", "provider_payment_id", n.ProviderPaymentID)
		return nil
	}

	// Поздняя нотификация после активации поллингом: invoice уже paid,
	// но rebill_id ещё не сохранён — иначе он потеряется навсегда
	// (GetState его не возвращает).
	if inv.Status != domain.InvoiceStatusPending {
		if n.RebillID != "" && inv.SubscriptionID != nil {
			if sub, err := uc.subscriptionRepo.FindByID(ctx, *inv.SubscriptionID); err == nil && sub.RebillID == "" {
				if err := uc.subscriptionRepo.SaveRebillID(ctx, sub.ID, n.RebillID, n.CardSummary); err != nil {
					return fmt.Errorf("save rebill id: %w", err)
				}
				logger.FromCtx(ctx).Info("rebill_id_saved_late", "subscription_id", sub.ID.String())
			}
		}
		return nil
	}

	_, err = uc.resolve(ctx, inv, n.RebillID, n.CardSummary)
	return err
}

// PollForUser — поллинг статуса с result-страницы (с проверкой владельца).
func (uc *ActivatePaymentUseCase) PollForUser(ctx context.Context, userID, invoiceID uuid.UUID) (*PaymentStatusResponse, error) {
	inv, err := uc.invoiceRepo.FindByID(ctx, invoiceID)
	if err != nil || inv.UserID != userID {
		return nil, ErrInvoiceNotFound
	}
	if inv.Status != domain.InvoiceStatusPending {
		return &PaymentStatusResponse{InvoiceID: inv.ID, Status: inv.Status, PaidAt: inv.PaidAt}, nil
	}
	return uc.resolve(ctx, inv, "", "")
}

// Resolve дорезолвливает pending-invoice по статусу у провайдера
// (используется воркером продления при reconcile).
func (uc *ActivatePaymentUseCase) Resolve(ctx context.Context, inv *domain.Invoice) (*PaymentStatusResponse, error) {
	if inv.Status != domain.InvoiceStatusPending {
		return &PaymentStatusResponse{InvoiceID: inv.ID, Status: inv.Status, PaidAt: inv.PaidAt}, nil
	}
	return uc.resolve(ctx, inv, "", "")
}

func (uc *ActivatePaymentUseCase) resolve(ctx context.Context, inv *domain.Invoice, rebillID, cardSummary string) (*PaymentStatusResponse, error) {
	log := logger.FromCtx(ctx)

	if inv.ProviderPaymentID == "" {
		// Платёж у провайдера так и не был создан — счёт мёртвый.
		return &PaymentStatusResponse{InvoiceID: inv.ID, Status: domain.InvoiceStatusPending}, nil
	}

	payment, err := uc.paymentProvider.GetPayment(ctx, inv.ProviderPaymentID)
	if err != nil {
		return nil, fmt.Errorf("get payment state: %w", err)
	}

	switch payment.Status {
	case domain.PaymentStatusSucceeded:
		if payment.Amount != 0 && payment.Amount != inv.Amount {
			log.Error("payment_amount_mismatch",
				"invoice_id", inv.ID.String(), "invoice_amount", inv.Amount, "payment_amount", payment.Amount)
			return nil, fmt.Errorf("payment amount mismatch")
		}

		enableAutoRenew := rebillID != ""
		if inv.Purpose == domain.InvoicePurposeInitial && rebillID == "" {
			// Активация поллингом: rebill_id из нотификации недоступен —
			// пробуем достать привязанную карту через GetCardList.
			if saved, err := uc.paymentProvider.GetSavedRebillID(ctx, inv.UserID.String()); err == nil && saved != "" {
				rebillID = saved
				enableAutoRenew = true
			} else {
				// Например, оплата через СБП — карта не привязана.
				log.Info("rebill_id_unavailable", "invoice_id", inv.ID.String())
			}
		}

		paidAt := time.Now()
		activated, err := uc.activationRepo.ActivatePaid(ctx, domain.ActivationParams{
			InvoiceID:       inv.ID,
			UserID:          inv.UserID,
			PlanID:          inv.PlanID,
			PaymentMethod:   cardSummary,
			PaidAt:          paidAt,
			PeriodMonths:    1,
			RebillID:        rebillID,
			CardSummary:     cardSummary,
			EnableAutoRenew: enableAutoRenew,
		})
		if err != nil {
			return nil, fmt.Errorf("activate paid invoice: %w", err)
		}
		if activated {
			log.Info("subscription_activated",
				"invoice_id", inv.ID.String(), "user_id", inv.UserID.String(),
				"purpose", inv.Purpose, "auto_renew", enableAutoRenew)
		}
		return &PaymentStatusResponse{InvoiceID: inv.ID, Status: domain.InvoiceStatusPaid, PaidAt: &paidAt}, nil

	case domain.PaymentStatusCanceled:
		if err := uc.invoiceRepo.MarkCanceled(ctx, inv.ID); err != nil {
			return nil, fmt.Errorf("mark invoice canceled: %w", err)
		}
		return &PaymentStatusResponse{InvoiceID: inv.ID, Status: domain.InvoiceStatusCanceled}, nil

	default:
		return &PaymentStatusResponse{InvoiceID: inv.ID, Status: domain.InvoiceStatusPending}, nil
	}
}
