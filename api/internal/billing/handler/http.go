package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/usecase"
	"legalbot/services/internal/middleware"
)

type BillingHandler struct {
	checkLimitsUC    *usecase.CheckLimitsUseCase
	recordUsageUC    *usecase.RecordUsageUseCase
	getUserBillingUC *usecase.GetUserBillingUseCase
	createCheckoutUC *usecase.CreateCheckoutUseCase
	activateUC       *usecase.ActivatePaymentUseCase
	listPaymentsUC   *usecase.ListPaymentsUseCase
	listPlansUC      *usecase.ListPlansUseCase
	setAutoRenewUC   *usecase.SetAutoRenewUseCase
	cancelPlanUC     *usecase.CancelPlanChangeUseCase
}

func NewBillingHandler(
	checkLimitsUC *usecase.CheckLimitsUseCase,
	recordUsageUC *usecase.RecordUsageUseCase,
	getUserBillingUC *usecase.GetUserBillingUseCase,
	createCheckoutUC *usecase.CreateCheckoutUseCase,
	activateUC *usecase.ActivatePaymentUseCase,
	listPaymentsUC *usecase.ListPaymentsUseCase,
	listPlansUC *usecase.ListPlansUseCase,
	setAutoRenewUC *usecase.SetAutoRenewUseCase,
	cancelPlanUC *usecase.CancelPlanChangeUseCase,
) *BillingHandler {
	return &BillingHandler{
		checkLimitsUC:    checkLimitsUC,
		recordUsageUC:    recordUsageUC,
		getUserBillingUC: getUserBillingUC,
		createCheckoutUC: createCheckoutUC,
		activateUC:       activateUC,
		listPaymentsUC:   listPaymentsUC,
		listPlansUC:      listPlansUC,
		setAutoRenewUC:   setAutoRenewUC,
		cancelPlanUC:     cancelPlanUC,
	}
}

func (h *BillingHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/billing/me", h.handleMe)
	mux.HandleFunc("/api/billing/plans", h.handlePlans)
	mux.HandleFunc("/api/billing/checkout", h.handleCheckout)
	mux.HandleFunc("/api/billing/payments", h.handleListPayments)
	mux.HandleFunc("/api/billing/payments/", h.handlePaymentStatus) // subtree: /api/billing/payments/{id}
	mux.HandleFunc("/api/billing/auto-renew", h.handleAutoRenew)
	mux.HandleFunc("/api/billing/cancel-plan-change", h.handleCancelPlanChange)
}

func (h *BillingHandler) handleMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := currentBillingUserID(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	resp, err := h.getUserBillingUC.Execute(r.Context(), userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, resp)
}

func (h *BillingHandler) handlePlans(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	items, err := h.listPlansUC.Execute(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, items)
}

func (h *BillingHandler) handleCheckout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := currentBillingUserID(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var body struct {
		PlanSlug string `json:"plan_slug"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.PlanSlug == "" {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	resp, err := h.createCheckoutUC.Execute(r.Context(), usecase.CreateCheckoutRequest{
		UserID:   userID,
		PlanSlug: body.PlanSlug,
	})
	if err != nil {
		if errors.Is(err, usecase.ErrFreePlan) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if errors.Is(err, usecase.ErrPaymentUnavailable) {
			http.Error(w, "payment temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		if errors.Is(err, usecase.ErrPlanUnavailable) {
			http.Error(w, "plan is not available", http.StatusConflict)
			return
		}
		http.Error(w, "checkout failed", http.StatusBadGateway)
		return
	}
	writeJSON(w, resp)
}

func (h *BillingHandler) handleListPayments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := currentBillingUserID(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	items, err := h.listPaymentsUC.Execute(r.Context(), userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, items)
}

// handlePaymentStatus — поллинг статуса оплаты с result-страницы.
// GET /api/billing/payments/{invoice_id}
func (h *BillingHandler) handlePaymentStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := currentBillingUserID(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	idStr := strings.TrimPrefix(r.URL.Path, "/api/billing/payments/")
	invoiceID, err := uuid.Parse(idStr)
	if err != nil {
		http.Error(w, "invalid invoice id", http.StatusBadRequest)
		return
	}

	resp, err := h.activateUC.PollForUser(r.Context(), userID, invoiceID)
	if err != nil {
		if errors.Is(err, usecase.ErrInvoiceNotFound) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		http.Error(w, "status check failed", http.StatusBadGateway)
		return
	}
	writeJSON(w, resp)
}

func (h *BillingHandler) handleAutoRenew(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := currentBillingUserID(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	if err := h.setAutoRenewUC.Execute(r.Context(), userID, body.Enabled); err != nil {
		if errors.Is(err, usecase.ErrNoLinkedCard) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// handleCancelPlanChange — отмена запланированного даунгрейда тарифа.
func (h *BillingHandler) handleCancelPlanChange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := currentBillingUserID(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if err := h.cancelPlanUC.Execute(r.Context(), userID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func currentBillingUserID(r *http.Request) (uuid.UUID, bool) {
	userIDStr, ok := middleware.GetUserID(r.Context())
	if !ok || userIDStr == "" {
		return uuid.Nil, false
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return uuid.Nil, false
	}
	return userID, true
}
