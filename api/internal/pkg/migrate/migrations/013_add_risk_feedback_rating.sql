-- +goose Up
-- Быстрый вердикт пользователя по риску («палец вверх/вниз») — отдельный сигнал
-- рядом с детальным фидбэком (label/comment), в той же строке risk_feedback.
-- Хорошие риски тоже тегаются — пригодится для будущего пополнения golden-set.
ALTER TABLE risk_feedback
    ADD COLUMN IF NOT EXISTS rating TEXT CHECK (rating IN ('up', 'down'));

-- +goose Down
ALTER TABLE risk_feedback DROP COLUMN IF EXISTS rating;
