package config

import (
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Port          string
	DatabaseURL   string
	JWTSecret     string
	Env           string
	RAGServiceURL string
	IngestAPIKey  string

	// Платежи (Т-Касса). PaymentProvider=stub — разработка без ключей.
	PaymentProvider   string
	TKassaTerminalKey string
	TKassaPassword    string
	TKassaTaxation    string
	TKassaSendReceipt bool
	// TKassaDisableRecurrent временно убирает рекуррент с первичного платежа —
	// только для прохождения тест-кейса «обычная оплата» при активации терминала.
	// В проде = false (иначе не сохранится RebillId → сломается автопродление).
	TKassaDisableRecurrent bool
	// TKassaOmitSuccessURL не передаёт SuccessURL/FailURL в Init — форма Т-Банка
	// показывает дефолтную страницу «Оплачено». Только для тест-кейса активации.
	// В проде = false (иначе сломается возврат на /payment/result).
	TKassaOmitSuccessURL bool
	AppBaseURL           string // публичный URL фронтенда — для SuccessURL/FailURL/NotificationURL
}

func Load() *Config {
	_ = godotenv.Load()

	return &Config{
		Port:          getEnv("PORT", "8080"),
		DatabaseURL:   getEnv("DATABASE_URL", "postgres://user:pass@localhost/legalbot?sslmode=disable"),
		JWTSecret:     getEnv("JWT_SECRET", "change-me-in-production"),
		Env:           getEnv("ENV", "development"),
		RAGServiceURL: getEnv("RAG_SERVICE_URL", "http://localhost:8000"),
		IngestAPIKey:  getEnv("INGEST_API_KEY", ""),

		PaymentProvider:        getEnv("PAYMENT_PROVIDER", "stub"),
		TKassaTerminalKey:      getEnv("TKASSA_TERMINAL_KEY", ""),
		TKassaPassword:         getEnv("TKASSA_PASSWORD", ""),
		TKassaTaxation:         getEnv("TKASSA_TAXATION", "usn_income"),
		TKassaSendReceipt:      getEnv("TKASSA_SEND_RECEIPT", "true") == "true",
		TKassaDisableRecurrent: getEnv("TKASSA_DISABLE_RECURRENT", "false") == "true",
		TKassaOmitSuccessURL:   getEnv("TKASSA_OMIT_SUCCESS_URL", "false") == "true",
		AppBaseURL:             getEnv("APP_BASE_URL", "http://localhost:3000"),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
