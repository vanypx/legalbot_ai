package analysis

import (
	"database/sql"

	"legalbot/services/internal/analysis/handler"
	"legalbot/services/internal/analysis/repository"
	"legalbot/services/internal/analysis/usecase"
	"legalbot/services/internal/ragclient"
)

type Module struct {
	Handler        *handler.AnalysisHandler
	SaveAnalysisUC *usecase.SaveAnalysisUseCase
}

func Wire(db *sql.DB, ragClient *ragclient.Client) *Module {
	repo := repository.NewPostgresAnalysisRepository(db)
	feedbackRepo := repository.NewPostgresRiskFeedbackRepository(db)

	saveUC := usecase.NewSaveAnalysisUseCase(repo)
	listUC := usecase.NewListAnalysesUseCase(repo)
	getUC := usecase.NewGetAnalysisUseCase(repo, feedbackRepo)
	deleteUC := usecase.NewDeleteAnalysisUseCase(repo)
	feedbackUC := usecase.NewSubmitFeedbackUseCase(repo, feedbackRepo)

	return &Module{
		Handler:        handler.NewAnalysisHandler(listUC, getUC, deleteUC, feedbackUC, ragClient),
		SaveAnalysisUC: saveUC,
	}
}
