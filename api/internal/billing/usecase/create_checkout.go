package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
	"legalbot/services/internal/pkg/logger"
)

// CreateCheckoutUseCase — выбор тарифа пользователем.
//   - Апгрейд (дороже текущего) или покупка с Free/истёкшей подписки — счёт +
//     платёж у провайдера, редирект на форму; при активации остаток старого
//     периода конвертируется в дни нового тарифа (см. PostgresActivationRepository).
//   - Даунгрейд (дешевле текущего активного платного) — без оплаты сейчас:
//     планируется pending_plan, воркер спишет по новому тарифу по окончании
//     оплаченного периода.
//
// Подписка НЕ трогается до подтверждения оплаты — активация в ActivatePaymentUseCase.
type CreateCheckoutUseCase struct {
	planRepo         domain.PlanRepository
	invoiceRepo      domain.InvoiceRepository
	customerRepo     domain.CustomerRepository
	subscriptionRepo domain.SubscriptionRepository
	paymentProvider  domain.PaymentProvider
	appBaseURL       string
	// isProduction блокирует оформление через stub-провайдер на проде:
	// stub считает любой платёж успешным, иначе любой бесплатно получил бы Pro.
	isProduction bool
}

func NewCreateCheckoutUseCase(
	planRepo domain.PlanRepository,
	invoiceRepo domain.InvoiceRepository,
	customerRepo domain.CustomerRepository,
	subscriptionRepo domain.SubscriptionRepository,
	paymentProvider domain.PaymentProvider,
	appBaseURL string,
	isProduction bool,
) *CreateCheckoutUseCase {
	return &CreateCheckoutUseCase{
		planRepo:         planRepo,
		invoiceRepo:      invoiceRepo,
		customerRepo:     customerRepo,
		subscriptionRepo: subscriptionRepo,
		paymentProvider:  paymentProvider,
		appBaseURL:       appBaseURL,
		isProduction:     isProduction,
	}
}

type CreateCheckoutRequest struct {
	UserID   uuid.UUID
	PlanSlug string
}

type CreateCheckoutResponse struct {
	InvoiceID       *uuid.UUID `json:"invoice_id,omitempty"`
	ConfirmationURL string     `json:"confirmation_url,omitempty"`
	// Scheduled=true — оплата не требуется: даунгрейд вступит в силу EffectiveAt.
	Scheduled   bool       `json:"scheduled,omitempty"`
	EffectiveAt *time.Time `json:"effective_at,omitempty"`
}

var ErrFreePlan = errors.New("plan is free, nothing to pay")

// ErrPaymentUnavailable — реальный платёжный провайдер не настроен на проде
// (работает только stub). Оформление подписки блокируется, чтобы не выдавать
// платный тариф без оплаты.
var ErrPaymentUnavailable = errors.New("payment provider is not configured")

// ErrPlanUnavailable — тариф ещё в разработке, оформить нельзя. Защита от
// прямого API-запроса в обход неактивной кнопки на фронте.
var ErrPlanUnavailable = errors.New("plan is not available for purchase")

// unavailablePlanSlugs — тарифы в разработке (синхронно с фронтом:
// comingSoonSlugs в subscription.vue). Убери slug отсюда при запуске тарифа.
var unavailablePlanSlugs = map[string]bool{"enterprise": true}

// notificationURL: Т-Касса требует доступный извне URL — локальный http://
// не отправляем (активация пройдёт поллингом/reconcile-воркером).
func notificationURL(appBaseURL string) string {
	if strings.HasPrefix(appBaseURL, "https://") {
		return appBaseURL + "/api/billing/webhook/tkassa"
	}
	return ""
}

func (uc *CreateCheckoutUseCase) Execute(ctx context.Context, req CreateCheckoutRequest) (*CreateCheckoutResponse, error) {
	// На проде stub-провайдер «подтверждает» любой платёж → подписка
	// активировалась бы без оплаты. Блокируем оформление до настройки Т-Кассы.
	if uc.isProduction && uc.paymentProvider.Name() == "stub" {
		logger.FromCtx(ctx).Error("checkout_blocked_stub_in_production", "user_id", req.UserID.String())
		return nil, ErrPaymentUnavailable
	}

	plan, err := uc.planRepo.FindBySlug(ctx, req.PlanSlug)
	if err != nil {
		return nil, fmt.Errorf("plan not found: %w", err)
	}
	if unavailablePlanSlugs[plan.Slug] {
		return nil, ErrPlanUnavailable
	}
	if plan.Price == 0 {
		return nil, ErrFreePlan
	}

	// Даунгрейд активной платной подписки → планируем смену, не списываем.
	if sub, err := uc.subscriptionRepo.FindByUserID(ctx, req.UserID); err == nil &&
		sub.Status == "active" && sub.ExpiresAt != nil && time.Now().Before(*sub.ExpiresAt) {
		if current, err := uc.planRepo.FindByID(ctx, sub.PlanID); err == nil &&
			current.Price > plan.Price {
			if err := uc.subscriptionRepo.SetPendingPlan(ctx, req.UserID, &plan.ID); err != nil {
				return nil, fmt.Errorf("schedule plan change: %w", err)
			}
			logger.FromCtx(ctx).Info("plan_downgrade_scheduled",
				"user_id", req.UserID.String(), "from", current.Slug, "to", plan.Slug,
				"effective_at", sub.ExpiresAt)
			return &CreateCheckoutResponse{Scheduled: true, EffectiveAt: sub.ExpiresAt}, nil
		}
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
		NotificationURL: notificationURL(uc.appBaseURL),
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
		InvoiceID:       &inv.ID,
		ConfirmationURL: payment.ConfirmationURL,
	}, nil
}

// CancelPlanChangeUseCase — отмена запланированного даунгрейда.
type CancelPlanChangeUseCase struct {
	subscriptionRepo domain.SubscriptionRepository
}

func NewCancelPlanChangeUseCase(subscriptionRepo domain.SubscriptionRepository) *CancelPlanChangeUseCase {
	return &CancelPlanChangeUseCase{subscriptionRepo: subscriptionRepo}
}

func (uc *CancelPlanChangeUseCase) Execute(ctx context.Context, userID uuid.UUID) error {
	if err := uc.subscriptionRepo.SetPendingPlan(ctx, userID, nil); err != nil {
		return fmt.Errorf("cancel plan change: %w", err)
	}
	logger.FromCtx(ctx).Info("plan_change_canceled", "user_id", userID.String())
	return nil
}
