package billing

import (
	"database/sql"
	"log/slog"

	"legalbot/services/internal/billing/domain"
	"legalbot/services/internal/billing/handler"
	"legalbot/services/internal/billing/infrastructure"
	"legalbot/services/internal/billing/repository"
	"legalbot/services/internal/billing/usecase"
)

// Config — настройки платёжного провайдера (передаются из pkg/config в main.go,
// чтобы не тянуть пакет конфига внутрь домена).
type Config struct {
	PaymentProvider   string // tkassa | stub
	TKassaTerminalKey string
	TKassaPassword    string
	TKassaTaxation    string
	TKassaSendReceipt bool
	// TKassaDisableRecurrent — временно убрать рекуррент с первого платежа
	// (для тест-кейса активации терминала). Прод = false.
	TKassaDisableRecurrent bool
	// TKassaOmitSuccessURL — не слать SuccessURL/FailURL в Init (форма покажет
	// дефолтную страницу «Оплачено»). Для тест-кейса активации. Прод = false.
	TKassaOmitSuccessURL bool
	AppBaseURL           string
	Env                  string // production | development
}

type Module struct {
	Handler            *handler.BillingHandler
	WebhookHandler     *handler.TKassaWebhookHandler
	CheckLimits        *usecase.CheckLimitsUseCase
	RecordUsage        *usecase.RecordUsageUseCase
	RenewSubscriptions *usecase.RenewSubscriptionsUseCase
	PlanRepo           domain.PlanRepository
	SubscriptionRepo   domain.SubscriptionRepository
}

func Wire(db *sql.DB, cfg Config) *Module {
	planRepo := repository.NewPostgresPlanRepository(db)
	subscriptionRepo := repository.NewPostgresSubscriptionRepository(db)
	usageRepo := repository.NewPostgresUsageRepository(db)
	invoiceRepo := repository.NewPostgresInvoiceRepository(db)
	customerRepo := repository.NewPostgresCustomerRepository(db)
	activationRepo := repository.NewPostgresActivationRepository(db)

	isProduction := cfg.Env == "production"

	var paymentProvider domain.PaymentProvider
	if cfg.PaymentProvider == "tkassa" && cfg.TKassaTerminalKey != "" && cfg.TKassaPassword != "" {
		paymentProvider = infrastructure.NewTKassaProvider(
			cfg.TKassaTerminalKey, cfg.TKassaPassword, cfg.TKassaTaxation, cfg.TKassaSendReceipt, cfg.TKassaDisableRecurrent, cfg.TKassaOmitSuccessURL)
		if cfg.TKassaDisableRecurrent {
			slog.Warn("TKASSA_DISABLE_RECURRENT=true — первичные платежи без рекуррента (RebillId не сохранится). Только для тест-кейса активации терминала, в проде выключи.")
		}
		if cfg.TKassaOmitSuccessURL {
			slog.Warn("TKASSA_OMIT_SUCCESS_URL=true — Init без SuccessURL/FailURL (форма покажет страницу «Оплачено», возврат на /payment/result сломан). Только для тест-кейса активации, в проде выключи.")
		}
	} else {
		if cfg.PaymentProvider == "tkassa" {
			slog.Warn("tkassa credentials missing, falling back to stub payment provider")
		}
		if isProduction {
			// Stub на проде «подтверждает» любой платёж — оформление подписки
			// будет заблокировано в CreateCheckoutUseCase до настройки Т-Кассы.
			slog.Error("payment provider is stub in production — checkout disabled until tkassa is configured")
		}
		paymentProvider = infrastructure.NewStubPaymentProvider()
	}

	resolver := usecase.NewSubscriptionResolver(subscriptionRepo, planRepo)
	checkLimitsUC := usecase.NewCheckLimitsUseCase(subscriptionRepo, usageRepo, planRepo, resolver)
	recordUsageUC := usecase.NewRecordUsageUseCase(usageRepo)
	getUserBillingUC := usecase.NewGetUserBillingUseCase(subscriptionRepo, planRepo, usageRepo, resolver)
	createCheckoutUC := usecase.NewCreateCheckoutUseCase(planRepo, invoiceRepo, customerRepo, subscriptionRepo, paymentProvider, cfg.AppBaseURL, isProduction)
	activateUC := usecase.NewActivatePaymentUseCase(invoiceRepo, subscriptionRepo, activationRepo, paymentProvider)
	listPaymentsUC := usecase.NewListPaymentsUseCase(invoiceRepo, planRepo)
	listPlansUC := usecase.NewListPlansUseCase(planRepo)
	setAutoRenewUC := usecase.NewSetAutoRenewUseCase(subscriptionRepo)
	cancelPlanUC := usecase.NewCancelPlanChangeUseCase(subscriptionRepo)
	renewUC := usecase.NewRenewSubscriptionsUseCase(
		subscriptionRepo, invoiceRepo, planRepo, customerRepo, paymentProvider, activateUC, cfg.AppBaseURL)

	return &Module{
		Handler: handler.NewBillingHandler(
			checkLimitsUC, recordUsageUC, getUserBillingUC,
			createCheckoutUC, activateUC, listPaymentsUC, listPlansUC, setAutoRenewUC, cancelPlanUC),
		WebhookHandler:     handler.NewTKassaWebhookHandler(paymentProvider, activateUC),
		CheckLimits:        checkLimitsUC,
		RecordUsage:        recordUsageUC,
		RenewSubscriptions: renewUC,
		PlanRepo:           planRepo,
		SubscriptionRepo:   subscriptionRepo,
	}
}
