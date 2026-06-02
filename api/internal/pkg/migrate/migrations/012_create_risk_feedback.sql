-- +goose Up
-- Фидбэк пользователя по конкретному риску анализа — для будущего пополнения
-- golden-set. Привязка: analysis_id + risk_index; risk хранит снимок риска,
-- чтобы пример был самодостаточным даже если result анализа изменится.
CREATE TABLE IF NOT EXISTS risk_feedback (
    id          UUID PRIMARY KEY,
    analysis_id UUID NOT NULL REFERENCES ad_analyses(id) ON DELETE CASCADE,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    risk_index  INTEGER NOT NULL,
    risk        JSONB NOT NULL,
    label       TEXT,
    comment     TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (analysis_id, risk_index, user_id)
);

-- Для будущей пакетной обработки (валидация нейросетью, экспорт в golden-set).
CREATE INDEX IF NOT EXISTS idx_risk_feedback_created ON risk_feedback(created_at);

-- +goose Down
DROP TABLE IF EXISTS risk_feedback;
