package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
)

type PostgresSubscriptionRepository struct {
	db *sql.DB
}

func NewPostgresSubscriptionRepository(db *sql.DB) *PostgresSubscriptionRepository {
	return &PostgresSubscriptionRepository{db: db}
}

func nullableTime(t *time.Time) sql.NullTime {
	if t == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *t, Valid: true}
}

const subscriptionColumns = `id, user_id, plan_id, status, started_at, expires_at, created_at, updated_at,
	auto_renew, rebill_id, card_summary, renewal_attempts, last_renewal_at, pending_plan_id`

func (r *PostgresSubscriptionRepository) scan(row interface {
	Scan(dest ...any) error
}) (*domain.Subscription, error) {
	sub := &domain.Subscription{}
	var (
		expiresAt     sql.NullTime
		rebillID      sql.NullString
		cardSummary   sql.NullString
		lastRenewalAt sql.NullTime
		pendingPlanID uuid.NullUUID
	)
	if err := row.Scan(
		&sub.ID, &sub.UserID, &sub.PlanID, &sub.Status, &sub.StartedAt, &expiresAt, &sub.CreatedAt, &sub.UpdatedAt,
		&sub.AutoRenew, &rebillID, &cardSummary, &sub.RenewalAttempts, &lastRenewalAt, &pendingPlanID,
	); err != nil {
		return nil, err
	}
	if expiresAt.Valid {
		t := expiresAt.Time
		sub.ExpiresAt = &t
	}
	sub.RebillID = rebillID.String
	sub.CardSummary = cardSummary.String
	if lastRenewalAt.Valid {
		t := lastRenewalAt.Time
		sub.LastRenewalAt = &t
	}
	if pendingPlanID.Valid {
		id := pendingPlanID.UUID
		sub.PendingPlanID = &id
	}
	return sub, nil
}

func (r *PostgresSubscriptionRepository) Create(ctx context.Context, sub *domain.Subscription) error {
	query := `
		INSERT INTO subscriptions (id, user_id, plan_id, status, started_at, expires_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	_, err := r.db.ExecContext(ctx, query,
		sub.ID, sub.UserID, sub.PlanID, sub.Status, sub.StartedAt, nullableTime(sub.ExpiresAt), sub.CreatedAt, sub.UpdatedAt)
	return err
}

func (r *PostgresSubscriptionRepository) FindByUserID(ctx context.Context, userID uuid.UUID) (*domain.Subscription, error) {
	query := `
		SELECT ` + subscriptionColumns + `
		FROM subscriptions
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`
	sub, err := r.scan(r.db.QueryRowContext(ctx, query, userID))
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("subscription not found")
	}
	return sub, err
}

func (r *PostgresSubscriptionRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.Subscription, error) {
	query := `
		SELECT ` + subscriptionColumns + `
		FROM subscriptions
		WHERE id = $1
	`
	sub, err := r.scan(r.db.QueryRowContext(ctx, query, id))
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("subscription not found")
	}
	return sub, err
}

func (r *PostgresSubscriptionRepository) Update(ctx context.Context, sub *domain.Subscription) error {
	sub.UpdatedAt = time.Now()
	query := `
		UPDATE subscriptions
		SET plan_id = $2, status = $3, expires_at = $4, updated_at = $5
		WHERE id = $1
	`
	_, err := r.db.ExecContext(ctx, query, sub.ID, sub.PlanID, sub.Status, nullableTime(sub.ExpiresAt), sub.UpdatedAt)
	return err
}

func (r *PostgresSubscriptionRepository) Cancel(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE subscriptions SET status = 'cancelled', updated_at = NOW() WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

func (r *PostgresSubscriptionRepository) SetAutoRenew(ctx context.Context, userID uuid.UUID, enabled bool) error {
	query := `
		UPDATE subscriptions SET auto_renew = $2, updated_at = NOW()
		WHERE id = (
			SELECT id FROM subscriptions WHERE user_id = $1
			ORDER BY created_at DESC LIMIT 1
		)
	`
	_, err := r.db.ExecContext(ctx, query, userID, enabled)
	return err
}

func (r *PostgresSubscriptionRepository) SaveRebillID(ctx context.Context, subID uuid.UUID, rebillID, cardSummary string) error {
	query := `
		UPDATE subscriptions
		SET rebill_id = $2, card_summary = NULLIF($3, ''), auto_renew = TRUE, updated_at = NOW()
		WHERE id = $1
	`
	_, err := r.db.ExecContext(ctx, query, subID, rebillID, cardSummary)
	return err
}

func (r *PostgresSubscriptionRepository) FindDueForRenewal(
	ctx context.Context, now time.Time, maxAttempts int, retryInterval time.Duration, limit int,
) ([]*domain.Subscription, error) {
	// FOR UPDATE SKIP LOCKED — защита от конкурентного второго инстанса воркера.
	// Условие по last_renewal_at задаёт пейсинг ретраев (≥ retryInterval между попытками).
	query := `
		SELECT ` + subscriptionColumns + `
		FROM subscriptions
		WHERE status = 'active'
		  AND auto_renew = TRUE
		  AND rebill_id IS NOT NULL
		  AND expires_at IS NOT NULL AND expires_at <= $1
		  AND renewal_attempts < $2
		  AND (last_renewal_at IS NULL OR last_renewal_at < $3)
		ORDER BY expires_at
		LIMIT $4
		FOR UPDATE SKIP LOCKED
	`
	rows, err := r.db.QueryContext(ctx, query, now, maxAttempts, now.Add(-retryInterval), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subs []*domain.Subscription
	for rows.Next() {
		sub, err := r.scan(rows)
		if err != nil {
			return nil, err
		}
		subs = append(subs, sub)
	}
	return subs, rows.Err()
}

func (r *PostgresSubscriptionRepository) ClaimRenewalAttempt(ctx context.Context, subID uuid.UUID, retryInterval time.Duration) (bool, error) {
	// Атомарный claim: условие по last_renewal_at внутри UPDATE гарантирует,
	// что из конкурентных воркеров попытку заберёт ровно один.
	query := `
		UPDATE subscriptions
		SET renewal_attempts = renewal_attempts + 1, last_renewal_at = NOW(), updated_at = NOW()
		WHERE id = $1
		  AND (last_renewal_at IS NULL OR last_renewal_at < NOW() - make_interval(secs => $2))
		RETURNING id
	`
	var claimed uuid.UUID
	err := r.db.QueryRowContext(ctx, query, subID, retryInterval.Seconds()).Scan(&claimed)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (r *PostgresSubscriptionRepository) DowngradeToFree(ctx context.Context, subID uuid.UUID, freePlanID uuid.UUID) error {
	query := `
		UPDATE subscriptions
		SET plan_id = $2, status = 'active', expires_at = NULL,
		    auto_renew = FALSE, renewal_attempts = 0, pending_plan_id = NULL, updated_at = NOW()
		WHERE id = $1
	`
	_, err := r.db.ExecContext(ctx, query, subID, freePlanID)
	return err
}

func (r *PostgresSubscriptionRepository) SetPendingPlan(ctx context.Context, userID uuid.UUID, planID *uuid.UUID) error {
	var val uuid.NullUUID
	if planID != nil {
		val = uuid.NullUUID{UUID: *planID, Valid: true}
	}
	query := `
		UPDATE subscriptions SET pending_plan_id = $2, updated_at = NOW()
		WHERE id = (
			SELECT id FROM subscriptions WHERE user_id = $1
			ORDER BY created_at DESC LIMIT 1
		)
	`
	_, err := r.db.ExecContext(ctx, query, userID, val)
	return err
}
