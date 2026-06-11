package domain

import (
	"context"
	"net/http"
)

// Статусы платежа у провайдера (доменный словарь; адаптеры мапят свои статусы сюда).
const (
	PaymentStatusPending   = "pending"
	PaymentStatusSucceeded = "succeeded"
	PaymentStatusCanceled  = "canceled"
)

// CreatePaymentParams — параметры создания платежа.
type CreatePaymentParams struct {
	Amount      int64  // в копейках
	OrderID     string // наш invoice ID (у Т-Кассы OrderId ≤ 36 символов)
	Description string
	// Recurrent помечает родительский платёж рекуррента: провайдер привяжет
	// карту к CustomerKey и пришлёт rebill_id в нотификации.
	Recurrent       bool
	CustomerKey     string
	SuccessURL      string
	FailURL         string
	NotificationURL string
	CustomerEmail   string // для чека 54-ФЗ
}

// ProviderPayment — состояние платежа у провайдера.
type ProviderPayment struct {
	ID              string // PaymentId у провайдера
	Status          string // см. PaymentStatus*
	ConfirmationURL string // куда редиректить пользователя (только при создании)
	Amount          int64  // в копейках — для сверки с invoice.Amount
}

// PaymentNotification — разобранная и проверенная (подпись!) нотификация провайдера.
type PaymentNotification struct {
	ProviderPaymentID string
	Status            string // см. PaymentStatus*
	RebillID          string // только в нотификации родительского рекуррент-платежа
	CardSummary       string // маска карты (Pan)
}

// PaymentProvider определяет интерфейс для платёжных провайдеров.
type PaymentProvider interface {
	Name() string // tkassa | stub
	CreatePayment(ctx context.Context, p CreatePaymentParams) (*ProviderPayment, error)
	// ChargeRecurrent списывает с привязанной карты без участия пользователя
	// (платёж должен быть предварительно создан через CreatePayment без Recurrent).
	ChargeRecurrent(ctx context.Context, providerPaymentID, rebillID string) (*ProviderPayment, error)
	// GetPayment — источник правды о статусе: активация всегда перепроверяет
	// платёж здесь, телу нотификации не доверяем.
	GetPayment(ctx context.Context, providerPaymentID string) (*ProviderPayment, error)
	// GetSavedRebillID возвращает rebill_id привязанной карты клиента
	// (fallback при активации поллингом — GetState rebill_id не отдаёт). "" если нет.
	GetSavedRebillID(ctx context.Context, customerKey string) (string, error)
	// ParseNotification разбирает вебхук и проверяет его подпись.
	ParseNotification(r *http.Request) (*PaymentNotification, error)
}
