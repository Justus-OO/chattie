BEGIN;

ALTER TABLE identity_verification_requests
    ADD COLUMN IF NOT EXISTS pose_ai_consent BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS pose_ai_status VARCHAR(24) NOT NULL DEFAULT 'not_analyzed'
        CHECK (pose_ai_status IN ('not_analyzed', 'passed', 'needs_review')),
    ADD COLUMN IF NOT EXISTS pose_ai_matched BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS pose_ai_score INTEGER
        CHECK (pose_ai_score IS NULL OR pose_ai_score BETWEEN 0 AND 100),
    ADD COLUMN IF NOT EXISTS pose_ai_detected_pose VARCHAR(120) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS pose_ai_feedback TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS pose_ai_model VARCHAR(100) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS pose_ai_analyzed_at TIMESTAMP WITH TIME ZONE,
    ADD COLUMN IF NOT EXISTS pose_ai_passed_at TIMESTAMP WITH TIME ZONE;

COMMIT;
