package handler

import (
	"net/http"

	"legalbot/services/internal/billing/domain"
	"legalbot/services/internal/billing/usecase"
	"legalbot/services/internal/pkg/logger"
)

// TKassaWebhookHandler принимает нотификации Т-Кассы.
// Роут публичный (без cookie-auth) — аутентичность гарантирует Token-подпись
// нотификации; статус платежа всё равно перепроверяется через GetState.
type TKassaWebhookHandler struct {
	provider   domain.PaymentProvider
	activateUC *usecase.ActivatePaymentUseCase
}

func NewTKassaWebhookHandler(provider domain.PaymentProvider, activateUC *usecase.ActivatePaymentUseCase) *TKassaWebhookHandler {
	return &TKassaWebhookHandler{provider: provider, activateUC: activateUC}
}

func (h *TKassaWebhookHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/billing/webhook/tkassa", h.handleNotification)
}

func (h *TKassaWebhookHandler) handleNotification(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	log := logger.FromCtx(r.Context())

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	n, err := h.provider.ParseNotification(r)
	if err != nil {
		log.Warn("tkassa_webhook_rejected", "err", err.Error())
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if err := h.activateUC.HandleNotification(r.Context(), n); err != nil {
		// 500 → Т-Касса повторит нотификацию позже.
		log.Error("tkassa_webhook_failed", "provider_payment_id", n.ProviderPaymentID, "err", err.Error())
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Т-Касса ждёт тело "OK", иначе считает доставку неудачной.
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}
