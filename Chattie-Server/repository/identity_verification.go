package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrIdentityVerificationAlreadyVerified = errors.New("identity is already verified")
	ErrIdentityVerificationOpenRequest     = errors.New("identity verification request already open")
	ErrIdentityVerificationRateLimited     = errors.New("identity verification attempt limit reached")
	ErrIdentityVerificationPoseUnavailable = errors.New("no active identity verification pose")
	ErrIdentityVerificationNotFound        = errors.New("identity verification request not found")
	ErrIdentityVerificationConflict        = errors.New("identity verification request is no longer available")
)

type IdentityVerificationRequest struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	PoseCode    string `json:"pose_code"`
	Instruction string `json:"instruction"`
	ReviewNote  string `json:"review_note"`
}

type IdentityVerificationQueueItem struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Status      string    `json:"status"`
	PoseCode    string    `json:"pose_code"`
	Instruction string    `json:"instruction"`
	SubmittedAt time.Time `json:"submitted_at"`
}

type IdentityVerificationMedia struct {
	ID           string
	UserID       string
	FrontKey     string
	BackKey      string
	PoseImageKey string
}

func (r *SettingsRepository) CreateIdentityVerificationRequest(
	ctx context.Context,
	userID, requestID, frontKey, backKey string,
) (*IdentityVerificationRequest, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin identity verification request: %w", err)
	}
	defer tx.Rollback()

	var role string
	var verified bool
	if err := tx.QueryRowContext(ctx, `
		SELECT u.role, COALESCE(profile.verified, FALSE)
		FROM users u
		LEFT JOIN user_profiles profile ON profile.user_id = u.id
		WHERE u.id = $1
		FOR UPDATE OF u
	`, userID).Scan(&role, &verified); err != nil {
		return nil, fmt.Errorf("load identity verification account: %w", err)
	}
	if role != "client" && role != "model" {
		return nil, errors.New("this account cannot submit identity verification")
	}
	if verified {
		return nil, ErrIdentityVerificationAlreadyVerified
	}
	var recentAttempts int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*)::int
		FROM identity_verification_requests
		WHERE user_id = $1 AND created_at >= CURRENT_TIMESTAMP - INTERVAL '24 hours'
	`, userID).Scan(&recentAttempts); err != nil {
		return nil, fmt.Errorf("count identity verification attempts: %w", err)
	}
	if recentAttempts >= 3 {
		return nil, ErrIdentityVerificationRateLimited
	}
	var openRequest bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM identity_verification_requests
			WHERE user_id = $1 AND status IN ('awaiting_pose', 'pending_review')
		)
	`, userID).Scan(&openRequest); err != nil {
		return nil, fmt.Errorf("check open identity verification request: %w", err)
	}
	if openRequest {
		return nil, ErrIdentityVerificationOpenRequest
	}
	var request IdentityVerificationRequest
	err = tx.QueryRowContext(ctx, `
		INSERT INTO identity_verification_requests
			(id, user_id, pose_id, id_front_key, id_back_key, consented_at)
		SELECT $1, $2, pose.id, $3, $4, CURRENT_TIMESTAMP
		FROM identity_verification_poses pose
		WHERE pose.is_active = TRUE
		ORDER BY RANDOM()
		LIMIT 1
		RETURNING id::text, status,
		          (SELECT code FROM identity_verification_poses WHERE id = pose_id),
		          (SELECT instruction FROM identity_verification_poses WHERE id = pose_id)
	`, requestID, userID, frontKey, backKey).Scan(
		&request.ID, &request.Status, &request.PoseCode, &request.Instruction,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIdentityVerificationPoseUnavailable
	}
	if err != nil {
		return nil, fmt.Errorf("create identity verification request: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit identity verification request: %w", err)
	}
	return &request, nil
}

func (r *SettingsRepository) SubmitIdentityVerificationPose(
	ctx context.Context,
	userID, requestID, poseImageKey string,
) error {
	result, err := r.DB.ExecContext(ctx, `
		UPDATE identity_verification_requests
		SET pose_image_key = $3, status = 'pending_review',
		    submitted_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND user_id = $2 AND status = 'awaiting_pose'
		  AND created_at >= CURRENT_TIMESTAMP - INTERVAL '20 minutes'
	`, requestID, userID, poseImageKey)
	if err != nil {
		return fmt.Errorf("submit identity verification pose: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check identity verification pose submission: %w", err)
	}
	if updated != 1 {
		return ErrIdentityVerificationConflict
	}
	return nil
}

func (r *SettingsRepository) GetIdentityVerificationStatus(ctx context.Context, userID, requestID string) (*IdentityVerificationRequest, error) {
	var request IdentityVerificationRequest
	err := r.DB.QueryRowContext(ctx, `
		SELECT request.id::text, request.status, pose.code, pose.instruction,
		       COALESCE(request.review_note, '')
		FROM identity_verification_requests request
		JOIN identity_verification_poses pose ON pose.id = request.pose_id
		WHERE request.id = $1 AND request.user_id = $2
	`, requestID, userID).Scan(
		&request.ID, &request.Status, &request.PoseCode, &request.Instruction, &request.ReviewNote,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIdentityVerificationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get identity verification status: %w", err)
	}
	return &request, nil
}

func (r *SettingsRepository) GetLatestIdentityVerificationRequest(ctx context.Context, userID string) (*IdentityVerificationRequest, error) {
	var request IdentityVerificationRequest
	err := r.DB.QueryRowContext(ctx, `
		SELECT request.id::text, request.status, pose.code, pose.instruction,
		       COALESCE(request.review_note, '')
		FROM identity_verification_requests request
		JOIN identity_verification_poses pose ON pose.id = request.pose_id
		WHERE request.user_id = $1
		ORDER BY request.created_at DESC
		LIMIT 1
	`, userID).Scan(
		&request.ID, &request.Status, &request.PoseCode, &request.Instruction, &request.ReviewNote,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get latest identity verification request: %w", err)
	}
	return &request, nil
}

func (r *SettingsRepository) QueueIdentityVerificationMediaCleanup(ctx context.Context, objectKey string) error {
	if !strings.HasPrefix(objectKey, "identity-verification/") || strings.Contains(objectKey, "..") || strings.Contains(objectKey, "\\") {
		return errors.New("invalid identity verification media key")
	}
	_, err := r.DB.ExecContext(ctx, `
		INSERT INTO identity_verification_media_cleanup (object_key)
		VALUES ($1)
		ON CONFLICT (object_key) DO NOTHING
	`, objectKey)
	if err != nil {
		return fmt.Errorf("queue identity verification media cleanup: %w", err)
	}
	return nil
}

func (r *AdminRepository) ListIdentityVerificationQueue(ctx context.Context, limit int) ([]IdentityVerificationQueueItem, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT request.id::text, request.user_id::text, user_account.username,
		       COALESCE(NULLIF(profile.display_name, ''), user_account.username),
		       request.status, pose.code, pose.instruction, request.submitted_at
		FROM identity_verification_requests request
		JOIN users user_account ON user_account.id = request.user_id
		LEFT JOIN user_profiles profile ON profile.user_id = request.user_id
		JOIN identity_verification_poses pose ON pose.id = request.pose_id
		WHERE request.status = 'pending_review'
		ORDER BY request.submitted_at ASC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list identity verification queue: %w", err)
	}
	defer rows.Close()
	queue := make([]IdentityVerificationQueueItem, 0)
	for rows.Next() {
		var item IdentityVerificationQueueItem
		if err := rows.Scan(
			&item.ID, &item.UserID, &item.Username, &item.DisplayName,
			&item.Status, &item.PoseCode, &item.Instruction, &item.SubmittedAt,
		); err != nil {
			return nil, fmt.Errorf("scan identity verification queue: %w", err)
		}
		queue = append(queue, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate identity verification queue: %w", err)
	}
	return queue, nil
}

func (r *AdminRepository) GetIdentityVerificationMedia(ctx context.Context, requestID string) (*IdentityVerificationMedia, error) {
	var media IdentityVerificationMedia
	err := r.DB.QueryRowContext(ctx, `
		SELECT id::text, COALESCE(user_id::text, ''), id_front_key, id_back_key, pose_image_key
		FROM identity_verification_requests
		WHERE id = $1 AND status = 'pending_review'
		  AND pose_image_key IS NOT NULL
	`, requestID).Scan(&media.ID, &media.UserID, &media.FrontKey, &media.BackKey, &media.PoseImageKey)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIdentityVerificationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get identity verification media: %w", err)
	}
	return &media, nil
}

func (r *AdminRepository) ReviewIdentityVerification(
	ctx context.Context,
	adminID, requestID, decision, reason string,
) (*IdentityVerificationMedia, error) {
	decision = strings.ToLower(strings.TrimSpace(decision))
	reason = strings.TrimSpace(reason)
	if decision != "approve" && decision != "reject" {
		return nil, errors.New("identity verification decision must be approve or reject")
	}
	if decision == "reject" && reason == "" {
		return nil, errors.New("a rejection reason is required")
	}
	if len(reason) > 1000 {
		return nil, errors.New("review reason is too long")
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin identity verification review: %w", err)
	}
	defer tx.Rollback()

	media := &IdentityVerificationMedia{ID: requestID}
	var status string
	var userID sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT user_id::text, id_front_key, id_back_key, pose_image_key, status
		FROM identity_verification_requests
		WHERE id = $1
		FOR UPDATE
	`, requestID).Scan(&userID, &media.FrontKey, &media.BackKey, &media.PoseImageKey, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIdentityVerificationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load identity verification review: %w", err)
	}
	if status != "pending_review" || media.PoseImageKey == "" {
		return nil, ErrIdentityVerificationConflict
	}
	if !userID.Valid {
		return nil, ErrIdentityVerificationConflict
	}
	media.UserID = userID.String
	newStatus := "rejected"
	if decision == "approve" {
		newStatus = "approved"
		result, err := tx.ExecContext(ctx, `
			UPDATE user_profiles SET verified = TRUE
			WHERE user_id = $1
		`, media.UserID)
		if err != nil {
			return nil, fmt.Errorf("verify user profile: %w", err)
		}
		updated, err := result.RowsAffected()
		if err != nil {
			return nil, fmt.Errorf("check user profile verification: %w", err)
		}
		if updated != 1 {
			return nil, errors.New("user profile is unavailable for verification")
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE identity_verification_requests
		SET status = $2, reviewer_id = $3, reviewed_at = CURRENT_TIMESTAMP,
		    review_note = $4, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`, requestID, newStatus, adminID, reason); err != nil {
		return nil, fmt.Errorf("save identity verification decision: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO admin_audit_logs (admin_id, action, target_id, reason)
		VALUES ($1, $2, $3, $4)
	`, adminID, "IDENTITY_VERIFICATION_"+strings.ToUpper(decision), media.UserID, reason); err != nil {
		return nil, fmt.Errorf("audit identity verification decision: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit identity verification decision: %w", err)
	}
	return media, nil
}

func (r *AdminRepository) ClearIdentityVerificationMedia(ctx context.Context, requestID string) error {
	_, err := r.DB.ExecContext(ctx, `
		UPDATE identity_verification_requests
		SET id_front_key = '', id_back_key = '', pose_image_key = NULL, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND status IN ('approved', 'rejected', 'expired')
	`, requestID)
	if err != nil {
		return fmt.Errorf("clear reviewed identity verification media keys: %w", err)
	}
	return nil
}

func (r *AdminRepository) ExpireAbandonedIdentityVerificationRequests(ctx context.Context) (int64, error) {
	result, err := r.DB.ExecContext(ctx, `
		UPDATE identity_verification_requests
		SET status = 'expired',
		    review_note = CASE
		        WHEN status = 'pending_review' THEN 'The review window expired. Submit a new verification request.'
		        ELSE 'Verification session expired before submission'
		    END,
		    reviewed_at = CURRENT_TIMESTAMP,
		    updated_at = CURRENT_TIMESTAMP
		WHERE (status = 'awaiting_pose' AND (user_id IS NULL OR created_at < CURRENT_TIMESTAMP - INTERVAL '20 minutes'))
		   OR (status = 'pending_review' AND (user_id IS NULL OR submitted_at < CURRENT_TIMESTAMP - INTERVAL '30 days'))
	`)
	if err != nil {
		return 0, fmt.Errorf("expire abandoned identity verification requests: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count expired identity verification requests: %w", err)
	}
	return count, nil
}

func (r *AdminRepository) ListIdentityVerificationMediaForCleanup(ctx context.Context, limit int) ([]IdentityVerificationMedia, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT id::text, COALESCE(user_id::text, ''), id_front_key, id_back_key, COALESCE(pose_image_key, '')
		FROM identity_verification_requests
		WHERE status IN ('approved', 'rejected', 'expired')
		  AND (id_front_key <> '' OR id_back_key <> '' OR pose_image_key IS NOT NULL)
		ORDER BY reviewed_at NULLS FIRST, updated_at ASC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list identity verification media cleanup: %w", err)
	}
	defer rows.Close()
	items := make([]IdentityVerificationMedia, 0)
	for rows.Next() {
		var item IdentityVerificationMedia
		if err := rows.Scan(&item.ID, &item.UserID, &item.FrontKey, &item.BackKey, &item.PoseImageKey); err != nil {
			return nil, fmt.Errorf("scan identity verification media cleanup: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate identity verification media cleanup: %w", err)
	}
	return items, nil
}

func (r *AdminRepository) ListQueuedIdentityVerificationMediaCleanup(ctx context.Context, limit int) ([]string, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT object_key
		FROM identity_verification_media_cleanup
		ORDER BY created_at ASC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list queued identity verification media cleanup: %w", err)
	}
	defer rows.Close()
	keys := make([]string, 0)
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, fmt.Errorf("scan queued identity verification media cleanup: %w", err)
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate queued identity verification media cleanup: %w", err)
	}
	return keys, nil
}

func (r *AdminRepository) CompleteQueuedIdentityVerificationMediaCleanup(ctx context.Context, objectKey string) error {
	_, err := r.DB.ExecContext(ctx, `
		DELETE FROM identity_verification_media_cleanup
		WHERE object_key = $1
	`, objectKey)
	if err != nil {
		return fmt.Errorf("complete queued identity verification media cleanup: %w", err)
	}
	return nil
}

func (r *AdminRepository) FailQueuedIdentityVerificationMediaCleanup(ctx context.Context, objectKey string) error {
	_, err := r.DB.ExecContext(ctx, `
		UPDATE identity_verification_media_cleanup
		SET attempts = attempts + 1
		WHERE object_key = $1
	`, objectKey)
	if err != nil {
		return fmt.Errorf("record failed identity verification media cleanup: %w", err)
	}
	return nil
}
