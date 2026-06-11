package infrastructure

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"time"

	"legalbot/services/internal/billing/domain"
	"legalbot/services/internal/pkg/logger"
)

// TKassaProvider — клиент интернет-эквайринга Т-Банка (Т-Касса, API v2).
// Тонкий рукописный клиент по образцу ragclient: нужно всего пять запросов,
// официального Go SDK у Т-Банка нет.
//
// Token-подпись: к корневым параметрам запроса добавляется Password,
// значения конкатенируются в порядке алфавитной сортировки ключей и хешируются
// SHA-256. Вложенные объекты (Receipt, DATA) в подписи не участвуют.
type TKassaProvider struct {
	terminalKey string
	password    string
	baseURL     string // default https://securepay.tinkoff.ru/v2; подменяется в тестах
	taxation    string // usn_income и т.п. — для чека 54-ФЗ
	sendReceipt bool
	httpClient  *http.Client
}

func NewTKassaProvider(terminalKey, password, taxation string, sendReceipt bool) *TKassaProvider {
	return &TKassaProvider{
		terminalKey: terminalKey,
		password:    password,
		baseURL:     "https://securepay.tinkoff.ru/v2",
		taxation:    taxation,
		sendReceipt: sendReceipt,
		httpClient:  &http.Client{Timeout: 15 * time.Second},
	}
}

func (p *TKassaProvider) Name() string { return "tkassa" }

// signToken считает подпись запроса/нотификации по правилам Т-Кассы.
func signToken(params map[string]string, password string) string {
	values := make(map[string]string, len(params)+1)
	for k, v := range params {
		values[k] = v
	}
	values["Password"] = password

	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var buf bytes.Buffer
	for _, k := range keys {
		buf.WriteString(values[k])
	}
	sum := sha256.Sum256(buf.Bytes())
	return hex.EncodeToString(sum[:])
}

// Статусы Т-Кассы → доменный словарь.
func mapTKassaStatus(status string) string {
	switch status {
	case "CONFIRMED":
		return domain.PaymentStatusSucceeded
	case "REJECTED", "CANCELED", "REVERSED", "DEADLINE_EXPIRED", "AUTH_FAIL", "ATTEMPTS_EXPIRED":
		return domain.PaymentStatusCanceled
	default:
		// NEW, FORM_SHOWED, AUTHORIZING, 3DS_CHECKING, 3DS_CHECKED, AUTHORIZED, CONFIRMING...
		return domain.PaymentStatusPending
	}
}

type tkassaReceiptItem struct {
	Name     string `json:"Name"`
	Price    int64  `json:"Price"`
	Quantity int    `json:"Quantity"`
	Amount   int64  `json:"Amount"`
	Tax      string `json:"Tax"`
}

type tkassaReceipt struct {
	Email    string              `json:"Email"`
	Taxation string              `json:"Taxation"`
	Items    []tkassaReceiptItem `json:"Items"`
}

type tkassaResponse struct {
	Success   bool   `json:"Success"`
	ErrorCode string `json:"ErrorCode"`
	Message   string `json:"Message"`
	Details   string `json:"Details"`
	Status    string `json:"Status"`
	// PaymentId в разных методах приходит то строкой, то числом.
	PaymentID   json.Number `json:"PaymentId"`
	PaymentURL  string      `json:"PaymentURL"`
	Amount      int64       `json:"Amount"`
	TerminalKey string      `json:"TerminalKey"`
}

// post отправляет запрос: body — корневые параметры (войдут в Token),
// extra — вложенные объекты (Receipt), в подпись не входят.
func (p *TKassaProvider) post(ctx context.Context, method string, body map[string]string, extra map[string]any) (*tkassaResponse, error) {
	body["TerminalKey"] = p.terminalKey
	body["Token"] = signToken(body, p.password)

	payload := make(map[string]any, len(body)+len(extra))
	for k, v := range body {
		payload[k] = v
	}
	for k, v := range extra {
		payload[k] = v
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal %s: %w", method, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/"+method, bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("build %s request: %w", method, err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tkassa %s: %w", method, err)
	}
	defer resp.Body.Close()

	var out tkassaResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode %s response: %w", method, err)
	}
	if !out.Success {
		logger.FromCtx(ctx).Warn("tkassa_request_failed",
			"method", method, "error_code", out.ErrorCode, "message", out.Message, "details", out.Details)
		return nil, fmt.Errorf("tkassa %s failed: code=%s %s %s", method, out.ErrorCode, out.Message, out.Details)
	}
	return &out, nil
}

func (p *TKassaProvider) CreatePayment(ctx context.Context, params domain.CreatePaymentParams) (*domain.ProviderPayment, error) {
	body := map[string]string{
		"Amount":      strconv.FormatInt(params.Amount, 10),
		"OrderId":     params.OrderID,
		"Description": params.Description,
		// Явно одностадийный платёж — не зависим от настройки терминала.
		"PayType": "O",
	}
	if params.Recurrent {
		body["Recurrent"] = "Y"
		body["CustomerKey"] = params.CustomerKey
	}
	if params.SuccessURL != "" {
		body["SuccessURL"] = params.SuccessURL
	}
	if params.FailURL != "" {
		body["FailURL"] = params.FailURL
	}
	if params.NotificationURL != "" {
		body["NotificationURL"] = params.NotificationURL
	}

	extra := map[string]any{}
	if p.sendReceipt && params.CustomerEmail != "" {
		extra["Receipt"] = tkassaReceipt{
			Email:    params.CustomerEmail,
			Taxation: p.taxation,
			Items: []tkassaReceiptItem{{
				Name:     params.Description,
				Price:    params.Amount,
				Quantity: 1,
				Amount:   params.Amount,
				Tax:      "none",
			}},
		}
	}

	resp, err := p.post(ctx, "Init", body, extra)
	if err != nil {
		return nil, err
	}
	return &domain.ProviderPayment{
		ID:              resp.PaymentID.String(),
		Status:          mapTKassaStatus(resp.Status),
		ConfirmationURL: resp.PaymentURL,
		Amount:          params.Amount,
	}, nil
}

func (p *TKassaProvider) ChargeRecurrent(ctx context.Context, providerPaymentID, rebillID string) (*domain.ProviderPayment, error) {
	resp, err := p.post(ctx, "Charge", map[string]string{
		"PaymentId": providerPaymentID,
		"RebillId":  rebillID,
	}, nil)
	if err != nil {
		return nil, err
	}
	return &domain.ProviderPayment{
		ID:     resp.PaymentID.String(),
		Status: mapTKassaStatus(resp.Status),
		Amount: resp.Amount,
	}, nil
}

func (p *TKassaProvider) GetPayment(ctx context.Context, providerPaymentID string) (*domain.ProviderPayment, error) {
	resp, err := p.post(ctx, "GetState", map[string]string{
		"PaymentId": providerPaymentID,
	}, nil)
	if err != nil {
		return nil, err
	}
	return &domain.ProviderPayment{
		ID:     resp.PaymentID.String(),
		Status: mapTKassaStatus(resp.Status),
		Amount: resp.Amount,
	}, nil
}

type tkassaCard struct {
	CardID   string `json:"CardId"`
	Pan      string `json:"Pan"`
	Status   string `json:"Status"` // A — активна
	RebillID string `json:"RebillId"`
}

func (p *TKassaProvider) GetSavedRebillID(ctx context.Context, customerKey string) (string, error) {
	// GetCardList отвечает массивом, а не стандартным конвертом — отдельный путь.
	body := map[string]string{
		"TerminalKey": p.terminalKey,
		"CustomerKey": customerKey,
	}
	body["Token"] = signToken(body, p.password)
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/GetCardList", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("tkassa GetCardList: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var cards []tkassaCard
	if err := json.Unmarshal(data, &cards); err != nil {
		// Клиент без карт / ошибка — приходит объект с ErrorCode, это не карта.
		return "", nil
	}
	for _, c := range cards {
		if c.Status == "A" && c.RebillID != "" {
			return c.RebillID, nil
		}
	}
	return "", nil
}

// tkassaNotification — тело вебхука. Token считается от всех корневых полей
// кроме самого Token; bool сериализуется как "true"/"false", числа — как есть.
type tkassaNotification struct {
	TerminalKey string `json:"TerminalKey"`
	OrderID     string `json:"OrderId"`
	Success     bool   `json:"Success"`
	Status      string `json:"Status"`
	PaymentID   int64  `json:"PaymentId"`
	ErrorCode   string `json:"ErrorCode"`
	Amount      int64  `json:"Amount"`
	CardID      int64  `json:"CardId"`
	Pan         string `json:"Pan"`
	ExpDate     string `json:"ExpDate"`
	RebillID    int64  `json:"RebillId"`
	Token       string `json:"Token"`
}

func (p *TKassaProvider) ParseNotification(r *http.Request) (*domain.PaymentNotification, error) {
	var n tkassaNotification
	if err := json.NewDecoder(r.Body).Decode(&n); err != nil {
		return nil, fmt.Errorf("decode notification: %w", err)
	}

	params := map[string]string{
		"TerminalKey": n.TerminalKey,
		"OrderId":     n.OrderID,
		"Success":     strconv.FormatBool(n.Success),
		"Status":      n.Status,
		"PaymentId":   strconv.FormatInt(n.PaymentID, 10),
		"ErrorCode":   n.ErrorCode,
		"Amount":      strconv.FormatInt(n.Amount, 10),
	}
	if n.CardID != 0 {
		params["CardId"] = strconv.FormatInt(n.CardID, 10)
	}
	if n.Pan != "" {
		params["Pan"] = n.Pan
	}
	if n.ExpDate != "" {
		params["ExpDate"] = n.ExpDate
	}
	if n.RebillID != 0 {
		params["RebillId"] = strconv.FormatInt(n.RebillID, 10)
	}

	if n.TerminalKey != p.terminalKey || signToken(params, p.password) != n.Token {
		return nil, fmt.Errorf("invalid notification signature")
	}

	rebillID := ""
	if n.RebillID != 0 {
		rebillID = strconv.FormatInt(n.RebillID, 10)
	}
	return &domain.PaymentNotification{
		ProviderPaymentID: strconv.FormatInt(n.PaymentID, 10),
		Status:            mapTKassaStatus(n.Status),
		RebillID:          rebillID,
		CardSummary:       n.Pan,
	}, nil
}
