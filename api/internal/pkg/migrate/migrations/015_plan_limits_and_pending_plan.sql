-- +goose Up
-- Снижение лимитов тарифов: Pro 500 → 100, Enterprise 5000 → 1000 запросов/мес.
UPDATE plans SET max_requests = 100 WHERE slug = 'pro';
UPDATE plans SET max_requests = 1000 WHERE slug = 'enterprise';

-- Запланированная смена тарифа (даунгрейд): вступает в силу по окончании
-- оплаченного периода — воркер продления спишет уже по новому тарифу.
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS pending_plan_id UUID REFERENCES plans(id);

-- +goose Down
ALTER TABLE subscriptions DROP COLUMN IF EXISTS pending_plan_id;
UPDATE plans SET max_requests = 500 WHERE slug = 'pro';
UPDATE plans SET max_requests = 5000 WHERE slug = 'enterprise';
