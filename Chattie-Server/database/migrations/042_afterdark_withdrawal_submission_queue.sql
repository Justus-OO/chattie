CREATE INDEX IF NOT EXISTS idx_ad_withdrawals_submission_queue
    ON ad_withdrawals (created_at, id)
    WHERE status = 'requested';
