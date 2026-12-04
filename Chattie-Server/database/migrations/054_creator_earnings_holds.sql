BEGIN;

CREATE TABLE IF NOT EXISTS ad_earnings_holds (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payer_id UUID REFERENCES users(id) ON DELETE SET NULL,
    creator_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    source VARCHAR(40) NOT NULL,
    reference_id VARCHAR(128) NOT NULL DEFAULT '',
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    remaining_cents BIGINT NOT NULL CHECK (remaining_cents >= 0),
    transaction_amount_cents BIGINT NOT NULL CHECK (transaction_amount_cents > 0),
    reason TEXT NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'cleared')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    reviewed_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS ad_earnings_holds_pending_creator_source_idx
    ON ad_earnings_holds (creator_id, source, created_at)
    WHERE status = 'pending' AND remaining_cents > 0;

COMMIT;
