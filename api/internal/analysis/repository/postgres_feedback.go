package repository

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
	"legalbot/services/internal/analysis/domain"
)

type PostgresRiskFeedbackRepository struct {
	db *sql.DB
}

func NewPostgresRiskFeedbackRepository(db *sql.DB) *PostgresRiskFeedbackRepository {
	return &PostgresRiskFeedbackRepository{db: db}
}

func (r *PostgresRiskFeedbackRepository) Upsert(ctx context.Context, f *domain.RiskFeedback) error {
	const q = `
		INSERT INTO risk_feedback (id, analysis_id, user_id, risk_index, risk, rating, label, comment, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW(), NOW())
		ON CONFLICT (analysis_id, risk_index, user_id) DO UPDATE
			SET risk       = EXCLUDED.risk,
			    rating     = EXCLUDED.rating,
			    label      = EXCLUDED.label,
			    comment    = EXCLUDED.comment,
			    updated_at = NOW()
	`
	// Пустой рейтинг/тег пишем как NULL (а не ''), чтобы потом удобно фильтровать.
	var rating, label any
	if f.Rating != "" {
		rating = f.Rating
	}
	if f.Label != "" {
		label = f.Label
	}
	_, err := r.db.ExecContext(ctx, q,
		f.ID, f.AnalysisID, f.UserID, f.RiskIndex, []byte(f.Risk), rating, label, f.Comment,
	)
	return err
}

func (r *PostgresRiskFeedbackRepository) Delete(ctx context.Context, analysisID uuid.UUID, riskIndex int, userID uuid.UUID) error {
	const q = `DELETE FROM risk_feedback WHERE analysis_id = $1 AND risk_index = $2 AND user_id = $3`
	_, err := r.db.ExecContext(ctx, q, analysisID, riskIndex, userID)
	return err
}

func (r *PostgresRiskFeedbackRepository) ListByAnalysis(ctx context.Context, analysisID, userID uuid.UUID) ([]*domain.RiskFeedback, error) {
	const q = `
		SELECT risk_index, COALESCE(rating, ''), COALESCE(label, ''), comment
		FROM risk_feedback
		WHERE analysis_id = $1 AND user_id = $2
		ORDER BY risk_index
	`
	rows, err := r.db.QueryContext(ctx, q, analysisID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*domain.RiskFeedback
	for rows.Next() {
		f := &domain.RiskFeedback{AnalysisID: analysisID, UserID: userID}
		if err := rows.Scan(&f.RiskIndex, &f.Rating, &f.Label, &f.Comment); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
