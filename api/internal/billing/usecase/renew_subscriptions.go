package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
	"legalbot/services/internal/pkg/logger"
)

const (
	renewalMaxAttempts  = 3
	renewalRetryEvery   = 24 * time.Hour
	renewalBatchLimit   = 100
	renewalPeriodMonths = 1
)

// RenewSubscriptionsUseCase — автопродление подписок (вызывается тикером).
// Порядок на каждую due-подписку строго фиксирован:
//  1. reconcile висящего pending renewal-invoice (защита от двойного списания
//     при падении между Charge и активацией);
//  2. только потом — новый invoice + Init + Charge;
//  3. после renewalMaxAttempts неудач — даунгрейд на Free.
type RenewSubscriptionsUseCase struct {
	subscriptionRepo domain.SubscriptionRepository
	invoiceRepo      domain.InvoiceRepository
	planRepo         domain.PlanRepository
	customerRepo     domain.CustomerRepository
	paymentProvider  domain.PaymentProvider
	activateUC       *ActivatePaymentUseCase
	appBaseURL       string
}

func NewRenewSubscriptionsUseCase(
	subscriptionRepo domain.SubscriptionRepository,
	invoiceRepo domain.InvoiceRepository,
	planRepo domain.PlanRepository,
	customerRepo domain.CustomerRepository,
	paymentProvider domain.PaymentProvider,
	activateUC *ActivatePaymentUseCase,
	appBaseURL string,
) *RenewSubscriptionsUseCase {
	return &RenewSubscriptionsUseCase{
		subscriptionRepo: subscriptionRepo,
		invoiceRepo:      invoiceRepo,
		planRepo:         planRepo,
		customerRepo:     customerRepo,
		paymentProvider:  paymentProvider,
		activateUC:       activateUC,
		appBaseURL:       appBaseURL,
	}
}

// RunOnce обрабатывает одну пачку due-подписок. Ошибка одной подписки
// не прерывает остальные.
func (uc *RenewSubscriptionsUseCase) RunOnce(ctx context.Context) {
	log := logger.FromCtx(ctx)

	subs, err := uc.subscriptionRepo.FindDueForRenewal(ctx, time.Now(), renewalMaxAttempts, renewalRetryEvery, renewalBatchLimit)
	if err != nil {
		log.Error("renewal_find_due_failed", "err", err.Error())
		return
	}
	if len(subs) == 0 {
		return
	}

	renewed, failed := 0, 0
	for _, sub := range subs {
		if err := uc.renewOne(ctx, sub); err != nil {
			failed++
			log.Warn("renewal_failed", "subscription_id", sub.ID.String(), "user_id", sub.UserID.String(),
				"attempts", sub.RenewalAttempts+1, "err", err.Error())
		} else {
			renewed++
		}
	}
	log.Info("renewal_run_done", "due", len(subs), "renewed", renewed, "failed", failed)
}

func (uc *RenewSubscriptionsUseCase) renewOne(ctx context.Context, sub *domain.Subscription) error {
	log := logger.FromCtx(ctx)

	// 1) Reconcile: висящий pending renewal-invoice дорезолвливаем по GetState.
	// Если он уплачен — подписка продлевается БЕЗ нового Charge.
	if pending, err := uc.invoiceRepo.FindPendingRenewal(ctx, sub.UserID); err != nil {
		return fmt.Errorf("find pending renewal: %w", err)
	} else if pending != nil {
		status, err := uc.activateUC.Resolve(ctx, pending)
		if err != nil {
			return fmt.Errorf("reconcile pending invoice: %w", err)
		}
		switch status.Status {
		case domain.InvoiceStatusPaid:
			log.Info("renewal_reconciled", "invoice_id", pending.ID.String(), "subscription_id", sub.ID.String())
			return nil
		case domain.InvoiceStatusPending:
			// Платёж ещё в обработке у провайдера — не плодим новые списания.
			return nil
		}
		// canceled → идём на новую попытку.
	}

	// 2) Новая попытка списания. BumpRenewalAttempt до Charge — это lease:
	// до retryEvery подписка не попадёт в выборку повторно.
	if err := uc.subscriptionRepo.BumpRenewalAttempt(ctx, sub.ID); err != nil {
		return fmt.Errorf("bump renewal attempt: %w", err)
	}

	plan, err := uc.planRepo.FindByID(ctx, sub.PlanID)
	if err != nil {
		return fmt.Errorf("plan not found: %w", err)
	}
	email, err := uc.customerRepo.GetEmail(ctx, sub.UserID)
	if err != nil {
		return fmt.Errorf("customer not found: %w", err)
	}

	now := time.Now()
	inv := &domain.Invoice{
		ID:        uuid.New(),
		UserID:    sub.UserID,
		PlanID:    plan.ID,
		Amount:    plan.Price,
		Currency:  "RUB",
		Status:    domain.InvoiceStatusPending,
		Provider:  uc.paymentProvider.Name(),
		Purpose:   domain.InvoicePurposeRenewal,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := uc.invoiceRepo.Create(ctx, inv); err != nil {
		return fmt.Errorf("create renewal invoice: %w", err)
	}

	payment, err := uc.paymentProvider.CreatePayment(ctx, domain.CreatePaymentParams{
		Amount:          plan.Price,
		OrderID:         inv.ID.String(),
		Description:     fmt.Sprintf("Продление подписки «%s» на 1 месяц", plan.Name),
		NotificationURL: uc.appBaseURL + "/api/billing/webhook/tkassa",
		CustomerEmail:   email,
	})
	if err != nil {
		uc.cancelInvoice(ctx, inv.ID)
		return uc.afterFailedAttempt(ctx, sub, fmt.Errorf("init renewal payment: %w", err))
	}
	if err := uc.invoiceRepo.SetProviderPaymentID(ctx, inv.ID, payment.ID); err != nil {
		return fmt.Errorf("save provider payment id: %w", err)
	}

	charged, err := uc.paymentProvider.ChargeRecurrent(ctx, payment.ID, sub.RebillID)
	if err != nil || charged.Status != domain.PaymentStatusSucceeded {
		uc.cancelInvoice(ctx, inv.ID)
		if err == nil {
			err = fmt.Errorf("charge status: %s", charged.Status)
		}
		return uc.afterFailedAttempt(ctx, sub, fmt.Errorf("charge recurrent: %w", err))
	}

	// 3) Активация через общее идемпотентное ядро (перепроверка GetState внутри).
	status, err := uc.activateUC.Resolve(ctx, mustReload(ctx, uc.invoiceRepo, inv.ID))
	if err != nil {
		return fmt.Errorf("activate renewal: %w", err)
	}
	if status.Status != domain.InvoiceStatusPaid {
		return uc.afterFailedAttempt(ctx, sub, fmt.Errorf("renewal not confirmed: %s", status.Status))
	}

	log.Info("subscription_renewed", "subscription_id", sub.ID.String(), "user_id", sub.UserID.String(),
		"plan", plan.Slug, "invoice_id", inv.ID.String())
	return nil
}

// afterFailedAttempt: исчерпали попытки — даунгрейд на Free.
func (uc *RenewSubscriptionsUseCase) afterFailedAttempt(ctx context.Context, sub *domain.Subscription, cause error) error {
	if sub.RenewalAttempts+1 < renewalMaxAttempts {
		return cause
	}
	free, err := uc.planRepo.FindBySlug(ctx, "free")
	if err != nil {
		return fmt.Errorf("free plan not found: %w (after: %v)", err, cause)
	}
	if err := uc.subscriptionRepo.DowngradeToFree(ctx, sub.ID, free.ID); err != nil {
		return fmt.Errorf("downgrade to free: %w (after: %v)", err, cause)
	}
	logger.FromCtx(ctx).Info("subscription_downgraded_to_free",
		"subscription_id", sub.ID.String(), "user_id", sub.UserID.String(), "cause", cause.Error())
	return cause
}

func (uc *RenewSubscriptionsUseCase) cancelInvoice(ctx context.Context, id uuid.UUID) {
	if err := uc.invoiceRepo.MarkCanceled(ctx, id); err != nil {
		logger.FromCtx(ctx).Warn("invoice_cancel_failed", "invoice_id", id.String(), "err", err.Error())
	}
}

// mustReload перечитывает invoice (после SetProviderPaymentID) для активации.
func mustReload(ctx context.Context, repo domain.InvoiceRepository, id uuid.UUID) *domain.Invoice {
	inv, err := repo.FindByID(ctx, id)
	if err != nil {
		// Resolve корректно обработает nil-инвойс не получится — возвращаем
		// пустой pending, активация просто не произойдёт и будет reconcile позже.
		return &domain.Invoice{ID: id, Status: domain.InvoiceStatusPending}
	}
	return inv
}
