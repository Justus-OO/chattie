BEGIN;

ALTER TABLE user_profiles
    ADD COLUMN IF NOT EXISTS profile_photo_matching_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS profile_photo_reference_key TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS profile_photo_reference_expires_at TIMESTAMP WITH TIME ZONE;

ALTER TABLE identity_verification_requests
    ADD COLUMN IF NOT EXISTS profile_photo_matching_consent BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS profile_photo_change_reviews (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    media_id UUID NOT NULL REFERENCES user_media(id) ON DELETE CASCADE,
    status VARCHAR(16) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    ai_matched BOOLEAN,
    ai_score SMALLINT CHECK (ai_score IS NULL OR ai_score BETWEEN 0 AND 100),
    ai_feedback VARCHAR(600) NOT NULL DEFAULT '',
    review_reason VARCHAR(1000) NOT NULL DEFAULT '',
    reviewer_id UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    reviewed_at TIMESTAMP WITH TIME ZONE
);

CREATE UNIQUE INDEX IF NOT EXISTS profile_photo_change_reviews_pending_unique
    ON profile_photo_change_reviews (user_id, media_id)
    WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS profile_photo_change_reviews_queue_idx
    ON profile_photo_change_reviews (created_at ASC)
    WHERE status = 'pending';

COMMIT;
