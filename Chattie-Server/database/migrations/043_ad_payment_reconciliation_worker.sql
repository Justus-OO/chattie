ALTER TABLE ad_payment_intents
    ADD COLUMN IF NOT EXISTS reconciliation_claimed_at TIMESTAMP WITH TIME ZONE,
    ADD COLUMN IF NOT EXISTS reconciliation_attempts INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS reconciliation_next_attempt_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ADD COLUMN IF NOT EXISTS reconciliation_last_error TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS ad_payment_reconciliation_queue_idx
    ON ad_payment_intents (reconciliation_next_attempt_at, created_at)
    WHERE status = 'pending' AND provider_session_id IS NOT NULL;
