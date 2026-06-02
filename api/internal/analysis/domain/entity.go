package domain

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// AdAnalysis — сохранённый анализ рекламного материала.
// Result и Citations хранятся как сырая JSON-payload — формат полностью повторяет
// SSE-события из RAG, чтобы фронт мог рендерить так же, как в реальном времени.
type AdAnalysis struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Title     string
	AdText    string
	Result    json.RawMessage
	Citations json.RawMessage
	CreatedAt time.Time
}

type AdAnalysisRepository interface {
	Create(ctx context.Context, a *AdAnalysis) error
	FindByID(ctx context.Context, id uuid.UUID) (*AdAnalysis, error)
	List(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*AdAnalysis, error)
	Delete(ctx context.Context, id, userID uuid.UUID) error
}

// RiskFeedback — отзыв пользователя на конкретный риск анализа (что с ним не так).
// Risk — JSON-снимок самого риска (fragment, law_reference, risk_level, description,
// suggestion), чтобы запись была самодостаточной для будущего пополнения golden-set.
type RiskFeedback struct {
	ID         uuid.UUID
	AnalysisID uuid.UUID
	UserID     uuid.UUID
	RiskIndex  int
	Risk       json.RawMessage
	Rating     string // быстрый вердикт: "up" | "down" | "" (не оценён)
	Label      string // быстрый тег проблемы; пустая строка = тег не выбран
	Comment    string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type RiskFeedbackRepository interface {
	// Upsert: один редактируемый фидбэк на (analysis_id, risk_index, user_id).
	Upsert(ctx context.Context, f *RiskFeedback) error
	// Delete: убрать фидбэк по риску (когда юзер снял все сигналы).
	Delete(ctx context.Context, analysisID uuid.UUID, riskIndex int, userID uuid.UUID) error
	// ListByAnalysis: весь фидбэк пользователя по анализу — для гидрации UI.
	ListByAnalysis(ctx context.Context, analysisID, userID uuid.UUID) ([]*RiskFeedback, error)
}
