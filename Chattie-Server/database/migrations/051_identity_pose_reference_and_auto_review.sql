BEGIN;

ALTER TABLE identity_verification_poses
    ADD COLUMN IF NOT EXISTS reference_image_key TEXT NOT NULL DEFAULT '';

ALTER TABLE identity_verification_requests
    ADD COLUMN IF NOT EXISTS verification_ai_consent BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS face_ai_matched BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS face_ai_score INTEGER
        CHECK (face_ai_score IS NULL OR face_ai_score BETWEEN 0 AND 100),
    ADD COLUMN IF NOT EXISTS verification_ai_status VARCHAR(24) NOT NULL DEFAULT 'not_analyzed'
        CHECK (verification_ai_status IN ('not_analyzed', 'processing', 'eligible', 'needs_review', 'auto_approved')),
    ADD COLUMN IF NOT EXISTS verification_ai_threshold SMALLINT NOT NULL DEFAULT 95
        CHECK (verification_ai_threshold BETWEEN 80 AND 100),
    ADD COLUMN IF NOT EXISTS verification_ai_feedback TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS verification_ai_claimed_at TIMESTAMP WITH TIME ZONE,
    ADD COLUMN IF NOT EXISTS verification_ai_processed_at TIMESTAMP WITH TIME ZONE;

CREATE INDEX IF NOT EXISTS identity_verification_ai_queue_idx
    ON identity_verification_requests (submitted_at ASC)
    WHERE status = 'pending_review'
      AND verification_ai_consent = TRUE
      AND verification_ai_status = 'not_analyzed';

CREATE TABLE IF NOT EXISTS identity_verification_ai_settings (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    auto_process_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    auto_approve_threshold SMALLINT NOT NULL DEFAULT 95
        CHECK (auto_approve_threshold BETWEEN 80 AND 100),
    updated_by UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO identity_verification_ai_settings (id, auto_process_enabled, auto_approve_threshold)
VALUES (1, FALSE, 95)
ON CONFLICT (id) DO NOTHING;

COMMIT;
