package proxy

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"legalbot/services/internal/pkg/logger"
)

type RAGProxy struct {
	proxy *httputil.ReverseProxy
}

func NewRAGProxy(rawURL string, ingestAPIKey string) *RAGProxy {
	target, _ := url.Parse(rawURL)

	proxy := httputil.NewSingleHostReverseProxy(target)

	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.URL.Path = strings.TrimPrefix(req.URL.Path, "/api/rag")
		req.Host = target.Host
		if ingestAPIKey != "" {
			req.Header.Set("X-Api-Key", ingestAPIKey)
		}
		// Пробрасываем X-Request-ID в RAG, чтобы корреляция работала на всю цепочку.
		if rid := logger.RequestID(req.Context()); rid != "" {
			req.Header.Set("X-Request-ID", rid)
		}
	}

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		logger.FromCtx(r.Context()).Error("rag_proxy_failed", "path", r.URL.Path, "err", err)
		http.Error(w, "rag service unavailable", http.StatusBadGateway)
	}

	return &RAGProxy{proxy: proxy}
}

// Handler возвращает базовый прокси-handler — main.go сам решает, какие префиксы
// открыть публично, а какие обернуть в RequireAdmin.
func (p *RAGProxy) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.proxy.ServeHTTP(w, r)
	})
}

// RegisterPublicRoutes ставит на mux маршруты, доступные любому залогиненному юзеру:
// поиск и health.
func (p *RAGProxy) RegisterPublicRoutes(mux *http.ServeMux) {
	h := p.Handler()
	mux.Handle("/api/rag/search", h)
	mux.Handle("/api/rag/health", h)
	// Список документов доступен любому залогиненному юзеру (read-only) —
	// нужен для выбора НПА перед анализом. Метод-паттерн (Go 1.22+) открывает
	// только GET; мутации (DELETE) остаются admin-only ниже на /documents/.
	mux.Handle("GET /api/rag/documents", h)
}

// RegisterAdminRoutes ставит admin-only маршруты: ingest и управление документами.
// Вызывающий должен обернуть handler в admin-middleware.
// Префиксы с trailing slash покрывают sub-paths (например /ingest/upload, /documents/{id}).
func (p *RAGProxy) RegisterAdminRoutes(mux *http.ServeMux, wrap func(http.Handler) http.Handler) {
	h := wrap(p.Handler())
	mux.Handle("/api/rag/ingest", h)
	mux.Handle("/api/rag/ingest/", h)
	// GET /api/rag/documents — публичный (см. RegisterPublicRoutes). Здесь только
	// мутирующие операции над конкретным документом (DELETE /documents/{source_id}).
	mux.Handle("/api/rag/documents/", h)
}
