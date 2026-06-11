package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"legalbot/services/internal/billing/domain"
)

type PostgresInvoiceRepository struct {
	db *sql.DB
}

func NewPostgresInvoiceRepository(db *sql.DB) *PostgresInvoiceRepository {
	return &PostgresInvoiceRepository{db: db}
}

const invoiceColumns = `id, user_id, plan_id, subscription_id, amount, currency, status,
	provider, provider_payment_id, purpose, payment_method, created_at, updated_at, paid_at`

func (r *PostgresInvoiceRepository) scan(row interface {
	Scan(dest ...any) error
}) (*domain.Invoice, error) {
	inv := &domain.Invoice{}
	var (
		planID            uuid.NullUUID
		subscriptionID    uuid.NullUUID
		providerPaymentID sql.NullString
		paymentMethod     sql.NullString
		paidAt            sql.NullTime
	)
	if err := row.Scan(
		&inv.ID, &inv.UserID, &planID, &subscriptionID, &inv.Amount, &inv.Currency, &inv.Status,
		&inv.Provider, &providerPaymentID, &inv.Purpose, &paymentMethod, &inv.CreatedAt, &inv.UpdatedAt, &paidAt,
	); err != nil {
		return nil, err
	}
	if planID.Valid {
		inv.PlanID = planID.UUID
	}
	if subscriptionID.Valid {
		id := subscriptionID.UUID
		inv.SubscriptionID = &id
	}
	inv.ProviderPaymentID = providerPaymentID.String
	inv.PaymentMethod = paymentMethod.String
	if paidAt.Valid {
		t := paidAt.Time
		inv.PaidAt = &t
	}
	return inv, nil
}

func (r *PostgresInvoiceRepository) Create(ctx context.Context, inv *domain.Invoice) error {
	query := `
		INSERT INTO invoices (id, user_id, plan_id, amount, currency, status, provider, purpose, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	_, err := r.db.ExecContext(ctx, query,
		inv.ID, inv.UserID, inv.PlanID, inv.Amount, inv.Currency, inv.Status, inv.Provider, inv.Purpose,
		inv.CreatedAt, inv.UpdatedAt)
	return err
}

func (r *PostgresInvoiceRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.Invoice, error) {
	query := `SELECT ` + invoiceColumns + ` FROM invoices WHERE id = $1`
	inv, err := r.scan(r.db.QueryRowContext(ctx, query, id))
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("invoice not found")
	}
	return inv, err
}

func (r *PostgresInvoiceRepository) FindByProviderPaymentID(ctx context.Context, providerPaymentID string) (*domain.Invoice, error) {
	query := `SELECT ` + invoiceColumns + ` FROM invoices WHERE provider_payment_id = $1`
	inv, err := r.scan(r.db.QueryRowContext(ctx, query, providerPaymentID))
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("invoice not found")
	}
	return inv, err
}

func (r *PostgresInvoiceRepository) FindByUserID(ctx context.Context, userID uuid.UUID, limit int) ([]*domain.Invoice, error) {
	query := `SELECT ` + invoiceColumns + ` FROM invoices WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2`
	rows, err := r.db.QueryContext(ctx, query, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var invoices []*domain.Invoice
	for rows.Next() {
		inv, err := r.scan(rows)
		if err != nil {
			return nil, err
		}
		invoices = append(invoices, inv)
	}
	return invoices, rows.Err()
}

func (r *PostgresInvoiceRepository) FindPendingRenewal(ctx context.Context, userID uuid.UUID) (*domain.Invoice, error) {
	query := `
		SELECT ` + invoiceColumns + `
		FROM invoices
		WHERE user_id = $1 AND status = $2 AND purpose = $3 AND provider_payment_id IS NOT NULL
		ORDER BY created_at DESC
		LIMIT 1
	`
	inv, err := r.scan(r.db.QueryRowContext(ctx, query, userID, domain.InvoiceStatusPending, domain.InvoicePurposeRenewal))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return inv, err
}

func (r *PostgresInvoiceRepository) FindStalePending(ctx context.Context, olderThan time.Time, limit int) ([]*domain.Invoice, error) {
	query := `
		SELECT ` + invoiceColumns + `
		FROM invoices
		WHERE status = $1 AND created_at < $2
		ORDER BY created_at
		LIMIT $3
	`
	rows, err := r.db.QueryContext(ctx, query, domain.InvoiceStatusPending, olderThan, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var invoices []*domain.Invoice
	for rows.Next() {
		inv, err := r.scan(rows)
		if err != nil {
			return nil, err
		}
		invoices = append(invoices, inv)
	}
	return invoices, rows.Err()
}

func (r *PostgresInvoiceRepository) SetProviderPaymentID(ctx context.Context, id uuid.UUID, providerPaymentID string) error {
	query := `UPDATE invoices SET provider_payment_id = $2, updated_at = NOW() WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, id, providerPaymentID)
	return err
}

func (r *PostgresInvoiceRepository) MarkCanceled(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE invoices SET status = $2, updated_at = $3 WHERE id = $1 AND status = $4`
	_, err := r.db.ExecContext(ctx, query, id, domain.InvoiceStatusCanceled, time.Now(), domain.InvoiceStatusPending)
	return err
}
