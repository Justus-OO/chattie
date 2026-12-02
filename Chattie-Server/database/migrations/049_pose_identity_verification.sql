BEGIN;

CREATE TABLE IF NOT EXISTS identity_verification_poses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(50) UNIQUE NOT NULL,
    instruction TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO identity_verification_poses (code, instruction) VALUES
    ('two_fingers', 'Hold up two fingers beside your face and keep your face visible.'),
    ('thumbs_up', 'Give a thumbs-up beside your face and keep your face visible.'),
    ('left_hand_up', 'Raise your left hand beside your face and keep your face visible.'),
    ('right_hand_up', 'Raise your right hand beside your face and keep your face visible.')
ON CONFLICT (code) DO UPDATE SET instruction = EXCLUDED.instruction;

CREATE TABLE IF NOT EXISTS identity_verification_requests (
    id UUID PRIMARY KEY,
    user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    pose_id UUID NOT NULL REFERENCES identity_verification_poses(id),
    id_front_key TEXT NOT NULL,
    id_back_key TEXT NOT NULL,
    pose_image_key TEXT,
    status VARCHAR(24) NOT NULL DEFAULT 'awaiting_pose'
        CHECK (status IN ('awaiting_pose', 'pending_review', 'approved', 'rejected', 'expired')),
    consented_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    submitted_at TIMESTAMP WITH TIME ZONE,
    reviewer_id UUID REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at TIMESTAMP WITH TIME ZONE,
    review_note VARCHAR(1000) NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS identity_verification_one_open_request_per_user
    ON identity_verification_requests (user_id)
    WHERE status IN ('awaiting_pose', 'pending_review');
CREATE INDEX IF NOT EXISTS identity_verification_queue_idx
    ON identity_verification_requests (status, submitted_at ASC)
    WHERE status = 'pending_review';
CREATE INDEX IF NOT EXISTS identity_verification_user_history_idx
    ON identity_verification_requests (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS identity_verification_media_cleanup (
    object_key TEXT PRIMARY KEY,
    attempts INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

COMMIT;
