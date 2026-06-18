package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"legalbot/services/internal/billing/domain"
)

// Параметры из примера формирования Token в документации Т-Кассы.
// Эталон — явная строка конкатенации после алфавитной сортировки ключей
// (Amount, Description, OrderId, Password, TerminalKey):
// "19200Подарочная карта на 1000 рублей21090usaf8fw8fsw21gMerchantTerminalKey".
func TestSignToken(t *testing.T) {
	got := signToken(map[string]string{
		"TerminalKey": "MerchantTerminalKey",
		"Amount":      "19200",
		"OrderId":     "21090",
		"Description": "Подарочная карта на 1000 рублей",
	}, "usaf8fw8fsw21g")

	want := "0024a00af7c350a3a67ca168ce06502aa72772456662e38696d48b56ee9c97d9"
	if got != want {
		t.Errorf("signToken = %s, want %s", got, want)
	}
}

func testProvider(baseURL string) *TKassaProvider {
	p := NewTKassaProvider("TestTerminal", "secret", "usn_income", true, false, false)
	if baseURL != "" {
		p.baseURL = baseURL
	}
	return p
}

func notificationBody(t *testing.T, p *TKassaProvider, n map[string]any) *bytes.Reader {
	t.Helper()
	params := map[string]string{}
	for k, v := range n {
		switch val := v.(type) {
		case string:
			params[k] = val
		case bool:
			params[k] = strconv.FormatBool(val)
		case int64:
			params[k] = strconv.FormatInt(val, 10)
		case int:
			params[k] = strconv.Itoa(val)
		}
	}
	n["Token"] = signToken(params, p.password)
	raw, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(raw)
}

func TestParseNotification(t *testing.T) {
	p := testProvider("")

	payload := map[string]any{
		"TerminalKey": "TestTerminal",
		"OrderId":     "9c3e2c8f-0001-4a5b-9d56-aaaabbbbcccc",
		"Success":     true,
		"Status":      "CONFIRMED",
		"PaymentId":   int64(123456789),
		"ErrorCode":   "0",
		"Amount":      int64(199000),
		"CardId":      int64(987654),
		"Pan":         "430000******0777",
		"ExpDate":     "1230",
		"RebillId":    int64(555000111),
	}

	req := httptest.NewRequest(http.MethodPost, "/webhook", notificationBody(t, p, payload))
	n, err := p.ParseNotification(req)
	if err != nil {
		t.Fatalf("ParseNotification: %v", err)
	}
	if n.ProviderPaymentID != "123456789" {
		t.Errorf("ProviderPaymentID = %s", n.ProviderPaymentID)
	}
	if n.Status != domain.PaymentStatusSucceeded {
		t.Errorf("Status = %s, want succeeded", n.Status)
	}
	if n.RebillID != "555000111" {
		t.Errorf("RebillID = %s", n.RebillID)
	}
	if n.CardSummary != "430000******0777" {
		t.Errorf("CardSummary = %s", n.CardSummary)
	}
}

// Немоделированное корневое поле (Т-Касса шлёт разные наборы) не должно
// ломать проверку подписи — Token считается по всем скалярным полям из map.
func TestParseNotificationUnknownFieldKeepsSignatureValid(t *testing.T) {
	p := testProvider("")

	payload := map[string]any{
		"TerminalKey": "TestTerminal",
		"OrderId":     "order-2",
		"Success":     true,
		"Status":      "CONFIRMED",
		"PaymentId":   int64(42),
		"ErrorCode":   "0",
		"Amount":      int64(1000),
		"Rrn":         "330512127406", // поле, которого нет в нашей модели
	}

	req := httptest.NewRequest(http.MethodPost, "/webhook", notificationBody(t, p, payload))
	n, err := p.ParseNotification(req)
	if err != nil {
		t.Fatalf("ParseNotification with unknown field: %v", err)
	}
	if n.ProviderPaymentID != "42" || n.Status != domain.PaymentStatusSucceeded {
		t.Errorf("notification = %+v", n)
	}
}

func TestParseNotificationBadSignature(t *testing.T) {
	p := testProvider("")

	payload := map[string]any{
		"TerminalKey": "TestTerminal",
		"OrderId":     "order-1",
		"Success":     true,
		"Status":      "CONFIRMED",
		"PaymentId":   int64(42),
		"ErrorCode":   "0",
		"Amount":      int64(1000),
		"Token":       "deadbeef",
	}
	raw, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(raw))
	if _, err := p.ParseNotification(req); err == nil {
		t.Fatal("expected signature error, got nil")
	}
}

func TestCreatePayment(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Init" {
			t.Errorf("path = %s, want /Init", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatal(err)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"Success":    true,
			"Status":     "NEW",
			"PaymentId":  "700001",
			"PaymentURL": "https://securepay.tinkoff.ru/pay/700001",
		})
	}))
	defer srv.Close()

	p := testProvider(srv.URL)
	payment, err := p.CreatePayment(context.Background(), domain.CreatePaymentParams{
		Amount:          199000,
		OrderID:         "inv-1",
		Description:     "Подписка Pro на 1 месяц",
		Recurrent:       true,
		CustomerKey:     "user-1",
		SuccessURL:      "https://app/payment/result?invoice_id=inv-1",
		FailURL:         "https://app/payment/result?invoice_id=inv-1",
		NotificationURL: "https://app/api/billing/webhook/tkassa",
		CustomerEmail:   "u@example.com",
	})
	if err != nil {
		t.Fatalf("CreatePayment: %v", err)
	}

	if payment.ID != "700001" || payment.Status != domain.PaymentStatusPending {
		t.Errorf("payment = %+v", payment)
	}
	if payment.ConfirmationURL != "https://securepay.tinkoff.ru/pay/700001" {
		t.Errorf("ConfirmationURL = %s", payment.ConfirmationURL)
	}

	for k, want := range map[string]string{
		"Amount": "199000", "OrderId": "inv-1", "Recurrent": "Y",
		"CustomerKey": "user-1", "PayType": "O", "TerminalKey": "TestTerminal",
	} {
		if gotBody[k] != want {
			t.Errorf("Init body[%s] = %v, want %s", k, gotBody[k], want)
		}
	}
	if gotBody["Token"] == nil || gotBody["Token"] == "" {
		t.Error("Init body has no Token")
	}
	receipt, ok := gotBody["Receipt"].(map[string]any)
	if !ok {
		t.Fatal("Init body has no Receipt")
	}
	if receipt["Email"] != "u@example.com" || receipt["Taxation"] != "usn_income" {
		t.Errorf("Receipt = %v", receipt)
	}
}

// disableRecurrent=true должен подавить Recurrent/CustomerKey в Init даже
// когда usecase просит подписку — это путь для тест-кейса «обычная оплата».
func TestCreatePaymentDisableRecurrent(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&gotBody)
		json.NewEncoder(w).Encode(map[string]any{
			"Success": true, "Status": "NEW", "PaymentId": "700009",
			"PaymentURL": "https://securepay.tinkoff.ru/pay/700009",
		})
	}))
	defer srv.Close()

	p := NewTKassaProvider("TestTerminal", "secret", "usn_income", true, true /* disableRecurrent */, false)
	p.baseURL = srv.URL
	if _, err := p.CreatePayment(context.Background(), domain.CreatePaymentParams{
		Amount: 199000, OrderID: "inv-9", Description: "Подписка Pro",
		Recurrent: true, CustomerKey: "user-9", CustomerEmail: "u@example.com",
	}); err != nil {
		t.Fatalf("CreatePayment: %v", err)
	}
	if _, ok := gotBody["Recurrent"]; ok {
		t.Errorf("Recurrent должен отсутствовать при disableRecurrent=true, got %v", gotBody["Recurrent"])
	}
	if _, ok := gotBody["CustomerKey"]; ok {
		t.Errorf("CustomerKey должен отсутствовать при disableRecurrent=true, got %v", gotBody["CustomerKey"])
	}
}

// omitSuccessURL=true должен убрать SuccessURL/FailURL из Init, чтобы форма
// показала дефолтную страницу результата Т-Банка (тест-кейс «Оплачено»).
func TestCreatePaymentOmitSuccessURL(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&gotBody)
		json.NewEncoder(w).Encode(map[string]any{
			"Success": true, "Status": "NEW", "PaymentId": "700010",
			"PaymentURL": "https://securepay.tinkoff.ru/pay/700010",
		})
	}))
	defer srv.Close()

	p := NewTKassaProvider("TestTerminal", "secret", "usn_income", true, false, true /* omitSuccessURL */)
	p.baseURL = srv.URL
	if _, err := p.CreatePayment(context.Background(), domain.CreatePaymentParams{
		Amount: 199000, OrderID: "inv-10", Description: "Подписка Pro",
		SuccessURL:    "https://app/payment/result?invoice_id=inv-10",
		FailURL:       "https://app/payment/result?invoice_id=inv-10",
		CustomerEmail: "u@example.com",
	}); err != nil {
		t.Fatalf("CreatePayment: %v", err)
	}
	if _, ok := gotBody["SuccessURL"]; ok {
		t.Errorf("SuccessURL должен отсутствовать при omitSuccessURL=true, got %v", gotBody["SuccessURL"])
	}
	if _, ok := gotBody["FailURL"]; ok {
		t.Errorf("FailURL должен отсутствовать при omitSuccessURL=true, got %v", gotBody["FailURL"])
	}
}

func TestChargeAndGetState(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case "/Charge":
			if body["RebillId"] != "555" || body["PaymentId"] != "700002" {
				t.Errorf("Charge body = %v", body)
			}
			json.NewEncoder(w).Encode(map[string]any{
				"Success": true, "Status": "CONFIRMED", "PaymentId": "700002", "Amount": float64(199000),
			})
		case "/GetState":
			json.NewEncoder(w).Encode(map[string]any{
				"Success": true, "Status": "REJECTED", "PaymentId": "700003", "Amount": float64(50),
			})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	p := testProvider(srv.URL)

	charged, err := p.ChargeRecurrent(context.Background(), "700002", "555")
	if err != nil {
		t.Fatalf("ChargeRecurrent: %v", err)
	}
	if charged.Status != domain.PaymentStatusSucceeded || charged.Amount != 199000 {
		t.Errorf("charged = %+v", charged)
	}

	state, err := p.GetPayment(context.Background(), "700003")
	if err != nil {
		t.Fatalf("GetPayment: %v", err)
	}
	if state.Status != domain.PaymentStatusCanceled {
		t.Errorf("state.Status = %s, want canceled", state.Status)
	}
}

func TestErrorResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"Success": false, "ErrorCode": "9999", "Message": "Неверные параметры", "Details": "Amount missing",
		})
	}))
	defer srv.Close()

	p := testProvider(srv.URL)
	if _, err := p.GetPayment(context.Background(), "1"); err == nil {
		t.Fatal("expected error on Success=false")
	}
}
