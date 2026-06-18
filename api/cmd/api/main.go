package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"legalbot/services/internal/analysis"
	"legalbot/services/internal/auth"
	"legalbot/services/internal/auth/infrastructure"
	"legalbot/services/internal/billing"
	"legalbot/services/internal/chat"
	"legalbot/services/internal/middleware"
	"legalbot/services/internal/orchestrator"
	"legalbot/services/internal/pkg/config"
	"legalbot/services/internal/pkg/db"
	"legalbot/services/internal/pkg/logger"
	"legalbot/services/internal/pkg/migrate"
	"legalbot/services/internal/proxy"
	"legalbot/services/internal/ragclient"
)

func main() {
	cfg := config.Load()

	log := logger.New(cfg.Env)
	slog.SetDefault(log)

	database, err := db.NewPostgres(cfg.DatabaseURL)
	if err != nil {
		log.Error("db_connect_failed", "err", err)
		os.Exit(1)
	}
	defer database.Close()

	if err := migrate.Up(database.DB); err != nil {
		log.Error("migrations_failed", "err", err)
		os.Exit(1)
	}
	log.Info("migrations_applied")

	mux := http.NewServeMux()

	// Domain modules.
	// Billing должен инициализироваться раньше auth — auth.Wire требует
	// PlanRepo/SubscriptionRepo для авто-подписки на Free при регистрации.
	billingModule := billing.Wire(database.DB, billing.Config{
		PaymentProvider:        cfg.PaymentProvider,
		TKassaTerminalKey:      cfg.TKassaTerminalKey,
		TKassaPassword:         cfg.TKassaPassword,
		TKassaTaxation:         cfg.TKassaTaxation,
		TKassaSendReceipt:      cfg.TKassaSendReceipt,
		TKassaDisableRecurrent: cfg.TKassaDisableRecurrent,
		TKassaOmitSuccessURL:   cfg.TKassaOmitSuccessURL,
		AppBaseURL:             cfg.AppBaseURL,
		Env:                    cfg.Env,
	})
	billingModule.Handler.RegisterRoutes(mux)
	billingModule.WebhookHandler.RegisterRoutes(mux)

	authModule := auth.Wire(database.DB, cfg.JWTSecret, billingModule.PlanRepo, billingModule.SubscriptionRepo)
	authModule.Handler.RegisterRoutes(mux)

	chatModule := chat.Wire(database.DB)
	chatModule.Handler.RegisterRoutes(mux)

	// ragClient шарится: analysis (PDF-отчёт), ask- и analyze-оркестраторы.
	ragClient := ragclient.New(cfg.RAGServiceURL)

	analysisModule := analysis.Wire(database.DB, ragClient)
	analysisModule.Handler.RegisterRoutes(mux)

	// RAG proxy: публичные роуты (search, health) и admin-only (ingest, documents).
	ragProxy := proxy.NewRAGProxy(cfg.RAGServiceURL, cfg.IngestAPIKey)
	ragProxy.RegisterPublicRoutes(mux)
	ragProxy.RegisterAdminRoutes(mux, middleware.RequireAdmin(authModule.UserRepo))

	// Orchestrator (POST /api/chat/ask)
	askHandler := orchestrator.NewAskHandler(
		ragClient,
		billingModule.CheckLimits,
		billingModule.RecordUsage,
		chatModule.CreateConversation,
		chatModule.SaveMessage,
		chatModule.ConversationRepo,
		authModule.UserRepo,
	)
	askHandler.RegisterRoutes(mux)

	// Analyze handler (POST /api/analyze/stream)
	analyzeHandler := orchestrator.NewAnalyzeHandler(
		ragClient,
		billingModule.CheckLimits,
		billingModule.RecordUsage,
		authModule.UserRepo,
		analysisModule.SaveAnalysisUC,
	)
	analyzeHandler.RegisterRoutes(mux)

	// Middleware chain: RequestID -> Access -> Auth -> mux
	tokenGen := infrastructure.NewJWTTokenGenerator(cfg.JWTSecret)
	publicPaths := []string{
		"/api/auth/register",
		"/api/auth/login",
		"/api/rag/health",
		// Вебхук Т-Кассы: cookie-auth невозможна, аутентичность — Token-подпись
		// нотификации + перепроверка статуса через GetState.
		"/api/billing/webhook/tkassa",
	}
	var handler http.Handler = mux
	handler = middleware.Auth(handler, tokenGen, authModule.SessionRepo, publicPaths)
	handler = middleware.Access(handler)
	handler = middleware.RequestID(handler)

	// Воркер автопродления подписок: первый прогон сразу (подбирает хвосты
	// после рестарта), дальше — раз в час.
	renewCtx, cancelRenew := context.WithCancel(context.Background())
	defer cancelRenew()
	go func() {
		billingModule.RenewSubscriptions.RunOnce(renewCtx)
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-renewCtx.Done():
				return
			case <-ticker.C:
				billingModule.RenewSubscriptions.RunOnce(renewCtx)
			}
		}
	}()

	log.Info("server_starting", "port", cfg.Port, "rag_url", cfg.RAGServiceURL, "env", cfg.Env)
	if err := http.ListenAndServe(":"+cfg.Port, handler); err != nil {
		log.Error("server_failed", "err", err)
		os.Exit(1)
	}
}
