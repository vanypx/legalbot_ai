package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"legalbot/services/internal/analysis/domain"
)

// ErrInvalidFeedback — фидбэк не прошёл валидацию (пустой / некорректный индекс).
var ErrInvalidFeedback = errors.New("feedback: invalid input")

const (
	maxFeedbackCommentChars = 2000
	maxFeedbackLabelChars   = 40
)

type SubmitFeedbackRequest struct {
	AnalysisID uuid.UUID
	UserID     uuid.UUID
	RiskIndex  int
	Risk       json.RawMessage // снимок риска
	Rating     string          // "up" | "down" | "" — быстрый вердикт (опционально)
	Label      string          // быстрый тег (опционально)
	Comment    string          // свободный текст
}

type SubmitFeedbackUseCase struct {
	analyses domain.AdAnalysisRepository
	feedback domain.RiskFeedbackRepository
}

func NewSubmitFeedbackUseCase(
	analyses domain.AdAnalysisRepository,
	feedback domain.RiskFeedbackRepository,
) *SubmitFeedbackUseCase {
	return &SubmitFeedbackUseCase{analyses: analyses, feedback: feedback}
}

func (uc *SubmitFeedbackUseCase) Execute(ctx context.Context, req SubmitFeedbackRequest) error {
	rating := strings.TrimSpace(req.Rating)
	comment := strings.TrimSpace(req.Comment)
	label := strings.TrimSpace(req.Label)

	if req.RiskIndex < 0 {
		return ErrInvalidFeedback
	}
	if rating != "" && rating != "up" && rating != "down" {
		return ErrInvalidFeedback
	}
	comment = clampRunes(comment, maxFeedbackCommentChars)
	label = clampRunes(label, maxFeedbackLabelChars)

	// Проверка владения анализом (как в GetAnalysisUseCase): фидбэк можно
	// оставлять только на свой анализ.
	a, err := uc.analyses.FindByID(ctx, req.AnalysisID)
	if err != nil {
		return err // "analysis not found" → 404 на уровне хендлера
	}
	if a.UserID != req.UserID {
		return ErrForbidden
	}

	// Все сигналы сняты (например, юзер убрал палец и не оставил коммент) —
	// удаляем запись, чтобы не копить пустые строки.
	if rating == "" && label == "" && comment == "" {
		return uc.feedback.Delete(ctx, req.AnalysisID, req.RiskIndex, req.UserID)
	}

	risk := req.Risk
	if len(risk) == 0 {
		risk = json.RawMessage(`{}`)
	}

	return uc.feedback.Upsert(ctx, &domain.RiskFeedback{
		ID:         uuid.New(),
		AnalysisID: req.AnalysisID,
		UserID:     req.UserID,
		RiskIndex:  req.RiskIndex,
		Risk:       risk,
		Rating:     rating,
		Label:      label,
		Comment:    comment,
	})
}

func clampRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}
