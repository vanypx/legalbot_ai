package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// PlanRepository определяет интерфейс для работы с тарифами
type PlanRepository interface {
	FindByID(ctx context.Context, id uuid.UUID) (*Plan, error)
	FindBySlug(ctx context.Context, slug string) (*Plan, error)
	FindAll(ctx context.Context) ([]*Plan, error)
}

// SubscriptionRepository определяет интерфейс для работы с подписками
type SubscriptionRepository interface {
	Create(ctx context.Context, sub *Subscription) error
	FindByUserID(ctx context.Context, userID uuid.UUID) (*Subscription, error)
	FindByID(ctx context.Context, id uuid.UUID) (*Subscription, error)
	Update(ctx context.Context, sub *Subscription) error
	Cancel(ctx context.Context, id uuid.UUID) error

	// SetAutoRenew включает/выключает автопродление последней подписки пользователя.
	SetAutoRenew(ctx context.Context, userID uuid.UUID, enabled bool) error
	// SaveRebillID досохраняет rebill_id/маску карты и включает автопродление
	// (поздняя нотификация после активации поллингом).
	SaveRebillID(ctx context.Context, subID uuid.UUID, rebillID, cardSummary string) error
	// FindDueForRenewal выбирает подписки к автосписанию: active, auto_renew,
	// rebill_id есть, expires_at <= now, attempts < maxAttempts и с прошлой попытки
	// прошло >= retryInterval (пейсинг ретраев).
	FindDueForRenewal(ctx context.Context, now time.Time, maxAttempts int, retryInterval time.Duration, limit int) ([]*Subscription, error)
	// ClaimRenewalAttempt атомарно захватывает право на попытку списания
	// (attempts+1, last_renewal_at=now, но только если с прошлой попытки прошло
	// >= retryInterval). claimed=false — попытку уже забрал другой инстанс;
	// это lease, защищающий от двойного Charge при конкурентных воркерах.
	ClaimRenewalAttempt(ctx context.Context, subID uuid.UUID, retryInterval time.Duration) (claimed bool, err error)
	// DowngradeToFree переводит подписку на Free (expires_at=NULL, auto_renew=false,
	// pending_plan_id=NULL).
	DowngradeToFree(ctx context.Context, subID uuid.UUID, freePlanID uuid.UUID) error
	// SetPendingPlan планирует смену тарифа по окончании периода (nil — отменить).
	SetPendingPlan(ctx context.Context, userID uuid.UUID, planID *uuid.UUID) error
}

// UsageRepository определяет интерфейс для работы с использованием
type UsageRepository interface {
	Create(ctx context.Context, usage *Usage) error
	GetByUserAndPeriod(ctx context.Context, userID uuid.UUID, resourceType string, start, end time.Time) (*Usage, error)
	Increment(ctx context.Context, userID uuid.UUID, resourceType string, count int) error
}

// InvoiceRepository определяет интерфейс для работы со счетами
type InvoiceRepository interface {
	Create(ctx context.Context, inv *Invoice) error
	FindByID(ctx context.Context, id uuid.UUID) (*Invoice, error)
	FindByProviderPaymentID(ctx context.Context, providerPaymentID string) (*Invoice, error)
	FindByUserID(ctx context.Context, userID uuid.UUID, limit int) ([]*Invoice, error)
	// FindPendingRenewal возвращает висящий pending renewal-invoice подписки
	// с уже созданным платежом у провайдера (для reconcile перед новым Charge).
	FindPendingRenewal(ctx context.Context, userID uuid.UUID) (*Invoice, error)
	// FindStalePending возвращает зависшие pending-инвойсы старше olderThan —
	// для фонового reconcile (оплата прошла, но вебхук не дошёл и пользователь
	// не вернулся на result-страницу) и закрытия протухших чекаутов.
	FindStalePending(ctx context.Context, olderThan time.Time, limit int) ([]*Invoice, error)
	SetProviderPaymentID(ctx context.Context, id uuid.UUID, providerPaymentID string) error
	// MarkCanceled переводит pending → canceled (идемпотентно: WHERE status='pending').
	MarkCanceled(ctx context.Context, id uuid.UUID) error
}

// ActivationParams — параметры атомарной активации оплаченного инвойса.
type ActivationParams struct {
	InvoiceID     uuid.UUID
	UserID        uuid.UUID
	PlanID        uuid.UUID
	PaymentMethod string
	PaidAt        time.Time
	PeriodMonths  int
	// Данные привязки карты (только для initial-платежа; пустые — не трогаем).
	RebillID        string
	CardSummary     string
	EnableAutoRenew bool
}

// PaymentActivationRepository выполняет активацию в одной транзакции:
// invoice pending→paid (FOR UPDATE) + продление/смена подписки + связывание.
// Возвращает activated=false, если invoice уже не pending (идемпотентность —
// гонка вебхука, поллинга и воркера решается здесь).
type PaymentActivationRepository interface {
	ActivatePaid(ctx context.Context, p ActivationParams) (activated bool, err error)
}

// CustomerRepository — минимальный доступ к данным пользователя для чека 54-ФЗ.
// Читает таблицу users напрямую, чтобы не зависеть от auth-модуля
// (billing.Wire обязан выполняться раньше auth.Wire).
type CustomerRepository interface {
	GetEmail(ctx context.Context, userID uuid.UUID) (string, error)
}
