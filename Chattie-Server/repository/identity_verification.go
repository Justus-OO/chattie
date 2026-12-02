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

const IdentityPoseAutoPassThreshold = 85

type IdentityVerificationRequest struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	PoseCode    string `json:"pose_code"`
	Instruction string `json:"instruction"`
	ReviewNote  string `json:"review_note"`
}

type IdentityVerificationQueueItem struct {
	ID               string     `json:"id"`
	UserID           string     `json:"user_id"`
	Username         string     `json:"username"`
	DisplayName      string     `json:"display_name"`
	Status           string     `json:"status"`
	PoseCode         string     `json:"pose_code"`
	Instruction      string     `json:"instruction"`
	SubmittedAt      time.Time  `json:"submitted_at"`
	PoseAIConsent    bool       `json:"pose_ai_consent"`
	PoseAIStatus     string     `json:"pose_ai_status"`
	PoseAIMatched    bool       `json:"pose_ai_matched"`
	PoseAIScore      *int       `json:"pose_ai_score"`
	PoseAIDetected   string     `json:"pose_ai_detected_pose"`
	PoseAIFeedback   string     `json:"pose_ai_feedback"`
	PoseAIModel      string     `json:"pose_ai_model"`
	PoseAIAnalyzedAt *time.Time `json:"pose_ai_analyzed_at"`
	PoseAIPassedAt   *time.Time `json:"pose_ai_passed_at"`
	PoseAIThreshold  int        `json:"pose_ai_threshold"`
}

type IdentityPoseAnalysisInput struct {
	Instruction string
	ImageKey    string
	Consented   bool
	Status      string
	Matched     bool
	Score       *int
	Detected    string
	Feedback    string
	Model       string
	AnalyzedAt  *time.Time
	PassedAt    *time.Time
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
	poseAIConsent bool,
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
			(id, user_id, pose_id, id_front_key, id_back_key, pose_ai_consent, consented_at)
		SELECT $1, $2, pose.id, $3, $4, $5, CURRENT_TIMESTAMP
		FROM identity_verification_poses pose
		WHERE pose.is_active = TRUE
		ORDER BY RANDOM()
		LIMIT 1
		RETURNING id::text, status,
		          (SELECT code FROM identity_verification_poses WHERE id = pose_id),
		          (SELECT instruction FROM identity_verification_poses WHERE id = pose_id)
	`, requestID, userID, frontKey, backKey, poseAIConsent).Scan(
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
		       request.status, pose.code, pose.instruction, request.submitted_at,
		       request.pose_ai_consent,
		       request.pose_ai_status, request.pose_ai_matched, request.pose_ai_score,
		       request.pose_ai_detected_pose, request.pose_ai_feedback, request.pose_ai_model,
		       request.pose_ai_analyzed_at, request.pose_ai_passed_at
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
		var score sql.NullInt64
		var analyzedAt, passedAt sql.NullTime
		if err := rows.Scan(
			&item.ID, &item.UserID, &item.Username, &item.DisplayName,
			&item.Status, &item.PoseCode, &item.Instruction, &item.SubmittedAt,
			&item.PoseAIConsent, &item.PoseAIStatus, &item.PoseAIMatched, &score,
			&item.PoseAIDetected, &item.PoseAIFeedback, &item.PoseAIModel,
			&analyzedAt, &passedAt,
		); err != nil {
			return nil, fmt.Errorf("scan identity verification queue: %w", err)
		}
		if score.Valid {
			value := int(score.Int64)
			item.PoseAIScore = &value
		}
		if analyzedAt.Valid {
			item.PoseAIAnalyzedAt = &analyzedAt.Time
		}
		if passedAt.Valid {
			item.PoseAIPassedAt = &passedAt.Time
		}
		item.PoseAIThreshold = IdentityPoseAutoPassThreshold
		queue = append(queue, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate identity verification queue: %w", err)
	}
	return queue, nil
}

func (r *AdminRepository) GetIdentityPoseAnalysisInput(ctx context.Context, requestID string) (*IdentityPoseAnalysisInput, error) {
	var input IdentityPoseAnalysisInput
	var score sql.NullInt64
	var analyzedAt, passedAt sql.NullTime
	err := r.DB.QueryRowContext(ctx, `
		SELECT pose.instruction, request.pose_image_key, request.pose_ai_consent,
		       request.pose_ai_status, request.pose_ai_matched, request.pose_ai_score,
		       request.pose_ai_detected_pose, request.pose_ai_feedback, request.pose_ai_model,
		       request.pose_ai_analyzed_at, request.pose_ai_passed_at
		FROM identity_verification_requests request
		JOIN identity_verification_poses pose ON pose.id = request.pose_id
		WHERE request.id = $1 AND request.status = 'pending_review'
		  AND request.user_id IS NOT NULL
		  AND request.pose_image_key IS NOT NULL AND request.pose_image_key <> ''
	`, requestID).Scan(
		&input.Instruction, &input.ImageKey, &input.Consented,
		&input.Status, &input.Matched, &score,
		&input.Detected, &input.Feedback, &input.Model,
		&analyzedAt, &passedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIdentityVerificationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get identity pose analysis input: %w", err)
	}
	if score.Valid {
		value := int(score.Int64)
		input.Score = &value
	}
	if analyzedAt.Valid {
		input.AnalyzedAt = &analyzedAt.Time
	}
	if passedAt.Valid {
		input.PassedAt = &passedAt.Time
	}
	return &input, nil
}

func (r *AdminRepository) SaveIdentityPoseAssessment(
	ctx context.Context,
	adminID, requestID, status string,
	matched bool,
	score, threshold int,
	detected, feedback, model string,
) error {
	if status != "passed" && status != "needs_review" {
		return errors.New("identity pose assessment status is invalid")
	}
	if score < 0 || score > 100 || threshold < 1 || threshold > 100 ||
		strings.TrimSpace(detected) == "" || len(detected) > 120 ||
		strings.TrimSpace(feedback) == "" || len(feedback) > 600 ||
		strings.TrimSpace(model) == "" || len(model) > 100 {
		return errors.New("identity pose assessment values are invalid")
	}
	expectedStatus := "needs_review"
	if matched && score >= threshold {
		expectedStatus = "passed"
	}
	if status != expectedStatus {
		return errors.New("identity pose assessment does not satisfy the automatic pass policy")
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin identity pose assessment: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE identity_verification_requests
		SET pose_ai_status = $2, pose_ai_matched = $3, pose_ai_score = $4,
		    pose_ai_detected_pose = $5, pose_ai_feedback = $6, pose_ai_model = $7,
		    pose_ai_analyzed_at = CURRENT_TIMESTAMP,
		    pose_ai_passed_at = CASE WHEN $2 = 'passed' THEN CURRENT_TIMESTAMP ELSE NULL END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND status = 'pending_review'
		  AND user_id IS NOT NULL
		  AND pose_image_key IS NOT NULL AND pose_image_key <> ''
		  AND pose_ai_consent = TRUE AND pose_ai_status = 'not_analyzed'
	`, requestID, status, matched, score, detected, feedback, model)
	if err != nil {
		return fmt.Errorf("save identity pose assessment: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check identity pose assessment update: %w", err)
	}
	if updated != 1 {
		return ErrIdentityVerificationConflict
	}
	action := "IDENTITY_POSE_AI_NEEDS_REVIEW"
	if status == "passed" {
		action = "IDENTITY_POSE_AI_PASSED"
	}
	reason := fmt.Sprintf("Gemini pose score %d/100; auto-pass threshold %d; model %s", score, threshold, model)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO admin_audit_logs (admin_id, action, target_id, reason)
		SELECT $1, $2, user_id, $3
		FROM identity_verification_requests
		WHERE id = $4
	`, adminID, action, reason, requestID); err != nil {
		return fmt.Errorf("audit identity pose assessment: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit identity pose assessment: %w", err)
	}
	return nil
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
