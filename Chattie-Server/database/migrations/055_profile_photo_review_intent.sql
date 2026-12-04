BEGIN;

ALTER TABLE profile_photo_change_reviews
    ADD COLUMN IF NOT EXISTS make_primary BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS profile_photo_change_reviews_media_latest_idx
    ON profile_photo_change_reviews (media_id, created_at DESC, id DESC);

COMMIT;
