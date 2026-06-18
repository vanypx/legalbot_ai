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
	// disableRecurrent временно отключает рекуррентную привязку карты на
	// первичном Init (не шлём Recurrent=Y/CustomerKey → обычный платёж). Нужно
	// ТОЛЬКО для прохождения тест-кейса «обычная оплата» при активации терминала
	// Т-Кассы: её валидатор не засчитывает родительский рекуррентный платёж как
	// простую оплату. В проде ОБЯЗАН быть false — иначе не вернётся RebillId и
	// сломается автопродление подписки.
	disableRecurrent bool
	// omitSuccessURL не передаёт SuccessURL/FailURL в Init, чтобы платёжная форма
	// показала ДЕФОЛТНУЮ страницу результата Т-Банка («Оплачено» с кнопкой
	// «В магазин») вместо мгновенного редиректа на наш сайт. Нужно ТОЛЬКО для
	// тест-кейса активации «Получите результат платежа Оплачено». В проде = false
	// (иначе ломается возврат на /payment/result?invoice_id=... с поллингом статуса).
	omitSuccessURL bool
	httpClient     *http.Client
}

func NewTKassaProvider(terminalKey, password, taxation string, sendReceipt, disableRecurrent, omitSuccessURL bool) *TKassaProvider {
	return &TKassaProvider{
		terminalKey:      terminalKey,
		password:         password,
		baseURL:          "https://securepay.tinkoff.ru/v2",
		taxation:         taxation,
		sendReceipt:      sendReceipt,
		disableRecurrent: disableRecurrent,
		omitSuccessURL:   omitSuccessURL,
		httpClient:       &http.Client{Timeout: 15 * time.Second},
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

	// Логируем тело money-moving запросов (Init/Charge) целиком — нужно для
	// разбора с поддержкой Т-Кассы (просят JSON инициации платежа) и аудита
	// списаний. Безопасно: Token — одноразовый SHA-256 (Password из него не
	// восстановить), сам Password в тело запроса не входит. Поллинг GetState и
	// GetCardList не логируем — это шум.
	if method == "Init" || method == "Charge" {
		logger.FromCtx(ctx).Info("tkassa_request", "method", method, "body", string(raw))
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
	// disableRecurrent (флаг терминала для прохождения тест-кейса «обычная
	// оплата») подавляет рекуррент даже если usecase просит подписку.
	if params.Recurrent && !p.disableRecurrent {
		body["Recurrent"] = "Y"
		body["CustomerKey"] = params.CustomerKey
	}
	// omitSuccessURL (флаг терминала для тест-кейса «Оплачено»): не шлём URL'ы —
	// форма покажет дефолтную страницу результата Т-Банка вместо редиректа.
	if !p.omitSuccessURL {
		if params.SuccessURL != "" {
			body["SuccessURL"] = params.SuccessURL
		}
		if params.FailURL != "" {
			body["FailURL"] = params.FailURL
		}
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

// ParseNotification разбирает вебхук и проверяет Token-подпись.
// Token считается от ВСЕХ корневых скалярных полей кроме самого Token
// (bool → "true"/"false", числа — как в JSON, вложенные объекты/массивы
// вроде DATA не участвуют). Разбор через map, а не фиксированную структуру:
// Т-Касса шлёт разные наборы полей, и немоделированное поле не должно
// ломать подпись.
func (p *TKassaProvider) ParseNotification(r *http.Request) (*domain.PaymentNotification, error) {
	dec := json.NewDecoder(r.Body)
	dec.UseNumber() // сохраняем числа как есть, без float-искажений

	var raw map[string]any
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode notification: %w", err)
	}

	token, _ := raw["Token"].(string)
	params := make(map[string]string, len(raw))
	for k, v := range raw {
		if k == "Token" {
			continue
		}
		switch val := v.(type) {
		case string:
			params[k] = val
		case bool:
			params[k] = strconv.FormatBool(val)
		case json.Number:
			params[k] = val.String()
		default:
			// объекты/массивы (DATA и т.п.) в подписи не участвуют
		}
	}

	terminalKey, _ := raw["TerminalKey"].(string)
	if terminalKey != p.terminalKey || token == "" || signToken(params, p.password) != token {
		return nil, fmt.Errorf("invalid notification signature")
	}

	status, _ := raw["Status"].(string)
	pan, _ := raw["Pan"].(string)
	paymentID := ""
	if num, ok := raw["PaymentId"].(json.Number); ok {
		paymentID = num.String()
	} else if s, ok := raw["PaymentId"].(string); ok {
		paymentID = s
	}
	rebillID := ""
	if num, ok := raw["RebillId"].(json.Number); ok {
		rebillID = num.String()
	} else if s, ok := raw["RebillId"].(string); ok {
		rebillID = s
	}

	return &domain.PaymentNotification{
		ProviderPaymentID: paymentID,
		Status:            mapTKassaStatus(status),
		RebillID:          rebillID,
		CardSummary:       pan,
	}, nil
}
