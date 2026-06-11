package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
)

// PostgresActivationRepository — атомарная активация оплаченного инвойса.
// Вебхук, поллинг и воркер продления могут вызывать её конкурентно:
// захват строки invoice через FOR UPDATE гарантирует, что активация
// пройдёт ровно один раз.
type PostgresActivationRepository struct {
	db *sql.DB
}

func NewPostgresActivationRepository(db *sql.DB) *PostgresActivationRepository {
	return &PostgresActivationRepository{db: db}
}

func (r *PostgresActivationRepository) ActivatePaid(ctx context.Context, p domain.ActivationParams) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1) Захват инвойса. Если он уже не pending — гонку выиграл другой путь.
	var status string
	err = tx.QueryRowContext(ctx,
		`SELECT status FROM invoices WHERE id = $1 FOR UPDATE`, p.InvoiceID,
	).Scan(&status)
	if err != nil {
		return false, fmt.Errorf("lock invoice: %w", err)
	}
	if status != domain.InvoiceStatusPending {
		return false, nil
	}

	// 2) Продление/смена подписки одним statement: CASE читает старые значения
	// строки, поэтому расчёт expires_at race-free под блокировкой строки:
	//   - тот же план, не истекла → продление от expires_at;
	//   - другой план (апгрейд), не истекла → новый период от NOW() + остаток
	//     старого периода, конвертированный по соотношению цен в дни нового
	//     тарифа (оплаченное время не сгорает);
	//   - иначе → новый период от NOW().
	// Любая успешная активация сбрасывает pending_plan_id (последнее намерение
	// пользователя — покупка). rebill_id/card_summary/auto_renew пишутся только
	// при initial-платеже (пустые параметры не затирают старые значения).
	var subID uuid.UUID
	err = tx.QueryRowContext(ctx, `
		UPDATE subscriptions SET
			plan_id    = $2,
			status     = 'active',
			expires_at = CASE
				WHEN plan_id = $2 AND status = 'active'
					AND expires_at IS NOT NULL AND expires_at > NOW()
				THEN expires_at + make_interval(months => $3)
				WHEN plan_id <> $2 AND status = 'active'
					AND expires_at IS NOT NULL AND expires_at > NOW()
					AND (SELECT price FROM plans WHERE id = $2) > 0
				THEN NOW() + make_interval(months => $3)
					+ (expires_at - NOW())
					* ((SELECT price FROM plans WHERE id = subscriptions.plan_id)::double precision
					   / (SELECT price FROM plans WHERE id = $2)::double precision)
				ELSE NOW() + make_interval(months => $3)
			END,
			rebill_id        = CASE WHEN $4 <> '' THEN $4 ELSE rebill_id END,
			card_summary     = CASE WHEN $5 <> '' THEN $5 ELSE card_summary END,
			auto_renew       = CASE WHEN $6 THEN TRUE ELSE auto_renew END,
			renewal_attempts = 0,
			pending_plan_id  = NULL,
			updated_at       = NOW()
		WHERE id = (
			SELECT id FROM subscriptions WHERE user_id = $1
			ORDER BY created_at DESC LIMIT 1
		)
		RETURNING id
	`, p.UserID, p.PlanID, p.PeriodMonths, p.RebillID, p.CardSummary, p.EnableAutoRenew).Scan(&subID)

	if err == sql.ErrNoRows {
		// Теоретический случай: пользователь без строки подписки
		// (регистрация прошла без авто-подписки на Free).
		subID = uuid.New()
		_, err = tx.ExecContext(ctx, `
			INSERT INTO subscriptions
				(id, user_id, plan_id, status, started_at, expires_at,
				 rebill_id, card_summary, auto_renew, created_at, updated_at)
			VALUES ($1, $2, $3, 'active', NOW(), NOW() + make_interval(months => $4),
				NULLIF($5, ''), NULLIF($6, ''), $7, NOW(), NOW())
		`, subID, p.UserID, p.PlanID, p.PeriodMonths, p.RebillID, p.CardSummary, p.EnableAutoRenew)
	}
	if err != nil {
		return false, fmt.Errorf("extend subscription: %w", err)
	}

	// 3) Фиксация инвойса.
	if _, err := tx.ExecContext(ctx, `
		UPDATE invoices SET
			status = $2, subscription_id = $3, payment_method = NULLIF($4, ''),
			paid_at = $5, updated_at = NOW()
		WHERE id = $1
	`, p.InvoiceID, domain.InvoiceStatusPaid, subID, p.PaymentMethod, p.PaidAt); err != nil {
		return false, fmt.Errorf("mark invoice paid: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit: %w", err)
	}
	return true, nil
}
