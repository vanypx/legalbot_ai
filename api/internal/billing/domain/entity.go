package domain

import (
	"time"

	"github.com/google/uuid"
)

// Plan представляет тарифный план
type Plan struct {
	ID          uuid.UUID
	Slug        string
	Name        string
	Price       int64 // в копейках
	MaxRequests int   // лимит запросов в месяц
	MaxDocs     int   // лимит документов
	Features    []string
	CreatedAt   time.Time
}

// Subscription представляет подписку пользователя
type Subscription struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	PlanID    uuid.UUID
	Status    string     // active, cancelled, expired
	StartedAt time.Time
	ExpiresAt *time.Time // nil = бесконечная подписка (Free)
	CreatedAt time.Time
	UpdatedAt time.Time

	// Автопродление. Инвариант: AutoRenew == true только при непустом RebillID —
	// rebill_id приходит исключительно в нотификации Т-Кассы (GetState его не отдаёт).
	AutoRenew       bool
	RebillID        string     // идентификатор привязанной карты для Charge
	CardSummary     string     // маска карты для UI («•••• 4477»)
	RenewalAttempts int        // неудачные попытки автосписания подряд
	LastRenewalAt   *time.Time // время последней попытки (пейсинг ретраев ≥24ч)

	// Запланированный даунгрейд: по окончании оплаченного периода воркер
	// спишет уже по этому тарифу. Любая успешная активация платежа сбрасывает.
	PendingPlanID *uuid.UUID
}

// Usage представляет использование ресурсов
type Usage struct {
	ID            uuid.UUID
	UserID        uuid.UUID
	ResourceType  string // requests, documents, tokens
	Count         int
	PeriodStart   time.Time
	PeriodEnd     time.Time
	CreatedAt     time.Time
}

// Статусы инвойса.
const (
	InvoiceStatusPending  = "pending"
	InvoiceStatusPaid     = "paid"
	InvoiceStatusCanceled = "canceled"
)

// Назначение инвойса: initial — первый платёж (привязка карты),
// renewal — автосписание воркером продления.
const (
	InvoicePurposeInitial = "initial"
	InvoicePurposeRenewal = "renewal"
)

// Invoice представляет счёт на оплату подписки. Создаётся до платежа (pending),
// при подтверждении оплаты переводится в paid и линкуется с подпиской.
type Invoice struct {
	ID                uuid.UUID
	UserID            uuid.UUID
	PlanID            uuid.UUID
	SubscriptionID    *uuid.UUID // nil до активации
	Amount            int64      // в копейках
	Currency          string     // RUB
	Status            string     // pending | paid | canceled
	Provider          string     // tkassa | stub
	ProviderPaymentID string     // PaymentId у провайдера
	Purpose           string     // initial | renewal
	PaymentMethod     string     // маска карты и т.п. (опционально)
	CreatedAt         time.Time
	UpdatedAt         time.Time
	PaidAt            *time.Time
}

