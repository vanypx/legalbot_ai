-- +goose Up
-- Рекуррентные платежи через Т-Кассу.
-- Invoice теперь создаётся ДО подписки (на этапе чекаута) и линкуется при активации,
-- поэтому subscription_id становится nullable.
ALTER TABLE invoices ALTER COLUMN subscription_id DROP NOT NULL;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS plan_id UUID REFERENCES plans(id);
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS currency VARCHAR(8) NOT NULL DEFAULT 'RUB';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS provider VARCHAR(32) NOT NULL DEFAULT 'stub';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS provider_payment_id VARCHAR(128);
-- initial — первый платёж (привязка карты), renewal — автосписание воркером.
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS purpose VARCHAR(16) NOT NULL DEFAULT 'initial';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS updated_at TIMESTAMP NOT NULL DEFAULT NOW();

CREATE UNIQUE INDEX IF NOT EXISTS idx_invoices_provider_payment_id
    ON invoices(provider_payment_id) WHERE provider_payment_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_invoices_user_created ON invoices(user_id, created_at DESC);

-- Данные автопродления живут на подписке (одна подписка на пользователя).
-- rebill_id приходит только в нотификации Т-Кассы; auto_renew = true только при сохранённом rebill_id.
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS auto_renew BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS rebill_id VARCHAR(64);
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS card_summary VARCHAR(32);
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS renewal_attempts INT NOT NULL DEFAULT 0;
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS last_renewal_at TIMESTAMP;

-- +goose Down
ALTER TABLE subscriptions DROP COLUMN IF EXISTS last_renewal_at;
ALTER TABLE subscriptions DROP COLUMN IF EXISTS renewal_attempts;
ALTER TABLE subscriptions DROP COLUMN IF EXISTS card_summary;
ALTER TABLE subscriptions DROP COLUMN IF EXISTS rebill_id;
ALTER TABLE subscriptions DROP COLUMN IF EXISTS auto_renew;

DROP INDEX IF EXISTS idx_invoices_user_created;
DROP INDEX IF EXISTS idx_invoices_provider_payment_id;
ALTER TABLE invoices DROP COLUMN IF EXISTS updated_at;
ALTER TABLE invoices DROP COLUMN IF EXISTS purpose;
ALTER TABLE invoices DROP COLUMN IF EXISTS provider_payment_id;
ALTER TABLE invoices DROP COLUMN IF EXISTS provider;
ALTER TABLE invoices DROP COLUMN IF EXISTS currency;
ALTER TABLE invoices DROP COLUMN IF EXISTS plan_id;
ALTER TABLE invoices ALTER COLUMN subscription_id SET NOT NULL;
