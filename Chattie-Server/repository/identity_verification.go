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
	ID               string `json:"id"`
	Status           string `json:"status"`
	PoseCode         string `json:"pose_code"`
	Instruction      string `json:"instruction"`
	PoseReferenceKey string `json:"-"`
	PoseReferenceURL string `json:"pose_reference_url,omitempty"`
	ReviewNote       string `json:"review_note"`
}

type IdentityVerificationPose struct {
	Code              string `json:"code"`
	Instruction       string `json:"instruction"`
	HasReferenceImage bool   `json:"has_reference_image"`
	ReferenceImageKey string `json:"-"`
	ReferenceImageURL string `json:"reference_image_url,omitempty"`
}

type IdentityVerificationAISettings struct {
	AutoProcessEnabled   bool `json:"auto_process_enabled"`
	AutoApproveThreshold int  `json:"auto_approve_threshold"`
}

type IdentityVerificationQueueItem struct {
	ID                      string     `json:"id"`
	UserID                  string     `json:"user_id"`
	Username                string     `json:"username"`
	DisplayName             string     `json:"display_name"`
	Status                  string     `json:"status"`
	PoseCode                string     `json:"pose_code"`
	Instruction             string     `json:"instruction"`
	SubmittedAt             time.Time  `json:"submitted_at"`
	VerificationAIConsent   bool       `json:"verification_ai_consent"`
	PoseAIStatus            string     `json:"pose_ai_status"`
	PoseAIMatched           bool       `json:"pose_ai_matched"`
	PoseAIScore             *int       `json:"pose_ai_score"`
	PoseAIDetected          string     `json:"pose_ai_detected_pose"`
	PoseAIFeedback          string     `json:"pose_ai_feedback"`
	PoseAIModel             string     `json:"pose_ai_model"`
	PoseAIAnalyzedAt        *time.Time `json:"pose_ai_analyzed_at"`
	PoseAIPassedAt          *time.Time `json:"pose_ai_passed_at"`
	PoseAIThreshold         int        `json:"pose_ai_threshold"`
	FaceAIMatched           bool       `json:"face_ai_matched"`
	FaceAIScore             *int       `json:"face_ai_score"`
	VerificationAIStatus    string     `json:"verification_ai_status"`
	VerificationAIThreshold int        `json:"verification_ai_threshold"`
	VerificationAIFeedback  string     `json:"verification_ai_feedback"`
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

type IdentityVerificationAssessmentInput struct {
	ID                string
	UserID            string
	Instruction       string
	ReferenceImageKey string
	PoseImageKey      string
	IDFrontImageKey   string
	Consented         bool
	Status            string
}

type IdentityVerificationAssessmentResult struct {
	PoseMatched bool
	PoseScore   int
	FaceMatched bool
	FaceScore   int
	Feedback    string
}

type IdentityVerificationAssessmentOutcome struct {
	AutoApproved bool
	UserID       string
	Threshold    int
}

type IdentityVerificationMedia struct {
	ID               string
	UserID           string
	FrontKey         string
	BackKey          string
	PoseImageKey     string
	PoseReferenceKey string
	RetainPoseImage  bool
}

func (r *SettingsRepository) CreateIdentityVerificationRequest(
	ctx context.Context,
	userID, requestID, frontKey, backKey string,
	verificationAIConsent, profilePhotoMatchingConsent bool,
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
			(id, user_id, pose_id, id_front_key, id_back_key, verification_ai_consent,
			 profile_photo_matching_consent, consented_at)
		SELECT $1, $2, pose.id, $3, $4, $5, $6, CURRENT_TIMESTAMP
		FROM identity_verification_poses pose
		WHERE pose.is_active = TRUE
		  AND pose.reference_image_key <> ''
		ORDER BY RANDOM()
		LIMIT 1
		RETURNING id::text, status,
		          (SELECT code FROM identity_verification_poses WHERE id = pose_id),
		          (SELECT instruction FROM identity_verification_poses WHERE id = pose_id),
		          (SELECT reference_image_key FROM identity_verification_poses WHERE id = pose_id)
	`, requestID, userID, frontKey, backKey, verificationAIConsent, profilePhotoMatchingConsent).Scan(
		&request.ID, &request.Status, &request.PoseCode, &request.Instruction, &request.PoseReferenceKey,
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
		       pose.reference_image_key,
		       COALESCE(request.review_note, '')
		FROM identity_verification_requests request
		JOIN identity_verification_poses pose ON pose.id = request.pose_id
		WHERE request.id = $1 AND request.user_id = $2
	`, requestID, userID).Scan(
		&request.ID, &request.Status, &request.PoseCode, &request.Instruction,
		&request.PoseReferenceKey, &request.ReviewNote,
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
		       pose.reference_image_key,
		       COALESCE(request.review_note, '')
		FROM identity_verification_requests request
		JOIN identity_verification_poses pose ON pose.id = request.pose_id
		WHERE request.user_id = $1
		ORDER BY request.created_at DESC
		LIMIT 1
	`, userID).Scan(
		&request.ID, &request.Status, &request.PoseCode, &request.Instruction,
		&request.PoseReferenceKey, &request.ReviewNote,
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
	return queueIdentityVerificationMediaCleanup(ctx, r.DB, objectKey)
}

func (r *AdminRepository) QueueIdentityVerificationMediaCleanup(ctx context.Context, objectKey string) error {
	return queueIdentityVerificationMediaCleanup(ctx, r.DB, objectKey)
}

type identityMediaCleanupExecer interface {
	ExecContext(context.Context, string, ...interface{}) (sql.Result, error)
}

func queueIdentityVerificationMediaCleanup(ctx context.Context, db identityMediaCleanupExecer, objectKey string) error {
	if !strings.HasPrefix(objectKey, "identity-verification/") || strings.Contains(objectKey, "..") || strings.Contains(objectKey, "\\") {
		return errors.New("invalid identity verification media key")
	}
	_, err := db.ExecContext(ctx, `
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
		       request.verification_ai_consent,
		       request.pose_ai_status, request.pose_ai_matched, request.pose_ai_score,
		       request.pose_ai_detected_pose, request.pose_ai_feedback, request.pose_ai_model,
		       request.pose_ai_analyzed_at, request.pose_ai_passed_at,
		       request.face_ai_matched, request.face_ai_score,
		       request.verification_ai_status, request.verification_ai_threshold,
		       request.verification_ai_feedback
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
		var faceScore sql.NullInt64
		var analyzedAt, passedAt sql.NullTime
		if err := rows.Scan(
			&item.ID, &item.UserID, &item.Username, &item.DisplayName,
			&item.Status, &item.PoseCode, &item.Instruction, &item.SubmittedAt,
			&item.VerificationAIConsent, &item.PoseAIStatus, &item.PoseAIMatched, &score,
			&item.PoseAIDetected, &item.PoseAIFeedback, &item.PoseAIModel,
			&analyzedAt, &passedAt, &item.FaceAIMatched, &faceScore,
			&item.VerificationAIStatus, &item.VerificationAIThreshold, &item.VerificationAIFeedback,
		); err != nil {
			return nil, fmt.Errorf("scan identity verification queue: %w", err)
		}
		if score.Valid {
			value := int(score.Int64)
			item.PoseAIScore = &value
		}
		if faceScore.Valid {
			value := int(faceScore.Int64)
			item.FaceAIScore = &value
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

func (r *AdminRepository) ListIdentityVerificationPoses(ctx context.Context) ([]IdentityVerificationPose, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT code, instruction, reference_image_key
		FROM identity_verification_poses
		WHERE is_active = TRUE
		ORDER BY code
	`)
	if err != nil {
		return nil, fmt.Errorf("list identity verification poses: %w", err)
	}
	defer rows.Close()
	poses := make([]IdentityVerificationPose, 0)
	for rows.Next() {
		var pose IdentityVerificationPose
		if err := rows.Scan(&pose.Code, &pose.Instruction, &pose.ReferenceImageKey); err != nil {
			return nil, fmt.Errorf("scan identity verification pose: %w", err)
		}
		pose.HasReferenceImage = pose.ReferenceImageKey != ""
		poses = append(poses, pose)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate identity verification poses: %w", err)
	}
	return poses, nil
}

func (r *AdminRepository) UpdateIdentityVerificationPoseReference(ctx context.Context, adminID, code, imageKey string) (string, error) {
	var previousKey string
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin identity pose reference update: %w", err)
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `
		SELECT reference_image_key
		FROM identity_verification_poses
		WHERE code = $1 AND is_active = TRUE
		FOR UPDATE
	`, code).Scan(&previousKey)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrIdentityVerificationPoseUnavailable
	}
	if err != nil {
		return "", fmt.Errorf("update identity verification pose reference image: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE identity_verification_poses
		SET reference_image_key = $2
		WHERE code = $1 AND is_active = TRUE
	`, code, imageKey); err != nil {
		return "", fmt.Errorf("save identity verification pose reference image: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO admin_audit_logs (admin_id, action, reason)
		VALUES ($1, 'IDENTITY_VERIFICATION_POSE_REFERENCE_UPDATED', $2)
	`, adminID, "Updated reference image for pose "+code); err != nil {
		return "", fmt.Errorf("audit identity verification pose reference update: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit identity pose reference update: %w", err)
	}
	return previousKey, nil
}

func (r *AdminRepository) GetIdentityVerificationAISettings(ctx context.Context) (*IdentityVerificationAISettings, error) {
	var settings IdentityVerificationAISettings
	err := r.DB.QueryRowContext(ctx, `
		SELECT auto_process_enabled, auto_approve_threshold
		FROM identity_verification_ai_settings
		WHERE id = 1
	`).Scan(&settings.AutoProcessEnabled, &settings.AutoApproveThreshold)
	if err != nil {
		return nil, fmt.Errorf("get identity verification AI settings: %w", err)
	}
	return &settings, nil
}

func (r *AdminRepository) UpdateIdentityVerificationAISettings(
	ctx context.Context,
	adminID string,
	settings IdentityVerificationAISettings,
) error {
	if settings.AutoApproveThreshold < 80 || settings.AutoApproveThreshold > 100 {
		return errors.New("identity verification AI threshold must be between 80 and 100")
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin identity verification AI settings update: %w", err)
	}
	defer tx.Rollback()

	var previousEnabled bool
	var previousThreshold int
	if err := tx.QueryRowContext(ctx, `
		SELECT auto_process_enabled, auto_approve_threshold
		FROM identity_verification_ai_settings
		WHERE id = 1
		FOR UPDATE
	`).Scan(&previousEnabled, &previousThreshold); err != nil {
		return fmt.Errorf("lock identity verification AI settings: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE identity_verification_ai_settings
		SET auto_process_enabled = $1, auto_approve_threshold = $2,
		    updated_by = $3, updated_at = CURRENT_TIMESTAMP
		WHERE id = 1
	`, settings.AutoProcessEnabled, settings.AutoApproveThreshold, adminID); err != nil {
		return fmt.Errorf("save identity verification AI settings: %w", err)
	}
	if previousEnabled != settings.AutoProcessEnabled || previousThreshold != settings.AutoApproveThreshold {
		reason := fmt.Sprintf(
			"Automatic identity processing %t; minimum pose and face scores %d%%",
			settings.AutoProcessEnabled, settings.AutoApproveThreshold,
		)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO admin_audit_logs (admin_id, action, reason)
			VALUES ($1, 'IDENTITY_VERIFICATION_AI_SETTINGS_UPDATED', $2)
		`, adminID, reason); err != nil {
			return fmt.Errorf("audit identity verification AI settings update: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit identity verification AI settings: %w", err)
	}
	return nil
}

func (r *AdminRepository) ClaimIdentityVerificationAIRequest(
	ctx context.Context,
	requestID string,
) (*IdentityVerificationAssessmentInput, error) {
	var input IdentityVerificationAssessmentInput
	var err error
	if requestID != "" {
		err = r.DB.QueryRowContext(ctx, `
			UPDATE identity_verification_requests request
			SET verification_ai_status = 'processing',
			    updated_at = CURRENT_TIMESTAMP,
			    verification_ai_claimed_at = CURRENT_TIMESTAMP
			FROM identity_verification_poses pose
			WHERE request.pose_id = pose.id
			  AND request.id = $1
			  AND request.status = 'pending_review'
			  AND request.verification_ai_consent = TRUE
			  AND (
			      request.verification_ai_status = 'not_analyzed'
			      OR (request.verification_ai_status = 'processing'
			          AND request.verification_ai_claimed_at < CURRENT_TIMESTAMP - INTERVAL '15 minutes')
			  )
			  AND pose.reference_image_key <> ''
			  AND request.pose_image_key <> ''
			  AND request.id_front_key <> ''
			  RETURNING request.id::text, request.user_id::text, pose.instruction, pose.reference_image_key, request.pose_image_key,
			          request.id_front_key, request.verification_ai_consent, request.verification_ai_status
		`, requestID).Scan(
			&input.ID, &input.UserID, &input.Instruction, &input.ReferenceImageKey, &input.PoseImageKey,
			&input.IDFrontImageKey, &input.Consented, &input.Status,
		)
	} else {
		err = r.DB.QueryRowContext(ctx, `
			WITH candidate AS (
				SELECT request.id
				FROM identity_verification_requests request
				JOIN identity_verification_poses pose ON pose.id = request.pose_id
				WHERE request.status = 'pending_review'
				  AND request.verification_ai_consent = TRUE
				  AND (
				      request.verification_ai_status = 'not_analyzed'
				      OR (request.verification_ai_status = 'processing'
				          AND request.verification_ai_claimed_at < CURRENT_TIMESTAMP - INTERVAL '15 minutes')
				  )
				  AND pose.reference_image_key <> ''
				  AND request.pose_image_key <> ''
				  AND request.id_front_key <> ''
				ORDER BY request.submitted_at ASC
				LIMIT 1
				FOR UPDATE OF request SKIP LOCKED
			)
			UPDATE identity_verification_requests request
			SET verification_ai_status = 'processing', verification_ai_claimed_at = CURRENT_TIMESTAMP,
			    updated_at = CURRENT_TIMESTAMP
			FROM candidate, identity_verification_poses pose
			WHERE request.id = candidate.id AND pose.id = request.pose_id
			RETURNING request.id::text, request.user_id::text, pose.instruction, pose.reference_image_key,
			          request.pose_image_key, request.id_front_key, request.verification_ai_consent,
			          request.verification_ai_status
		`).Scan(
			&input.ID, &input.UserID, &input.Instruction, &input.ReferenceImageKey, &input.PoseImageKey,
			&input.IDFrontImageKey, &input.Consented, &input.Status,
		)
	}
	if errors.Is(err, sql.ErrNoRows) {
		if requestID == "" {
			return nil, nil
		}
		return nil, ErrIdentityVerificationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("claim identity verification AI request: %w", err)
	}
	return &input, nil
}

func (r *AdminRepository) ReleaseIdentityVerificationAIRequest(ctx context.Context, requestID string) error {
	_, err := r.DB.ExecContext(ctx, `
		UPDATE identity_verification_requests
		SET verification_ai_status = 'not_analyzed', verification_ai_claimed_at = NULL,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND status = 'pending_review'
		  AND verification_ai_status = 'processing'
	`, requestID)
	if err != nil {
		return fmt.Errorf("release identity verification AI request: %w", err)
	}
	return nil
}

func (r *AdminRepository) SaveIdentityVerificationAssessment(
	ctx context.Context,
	adminID, requestID, model string,
	assessment IdentityVerificationAssessmentResult,
) (*IdentityVerificationAssessmentOutcome, error) {
	if assessment.PoseScore < 0 || assessment.PoseScore > 100 ||
		assessment.FaceScore < 0 || assessment.FaceScore > 100 ||
		strings.TrimSpace(assessment.Feedback) == "" || len(assessment.Feedback) > 600 ||
		strings.TrimSpace(model) == "" || len(model) > 100 {
		return nil, errors.New("identity verification AI assessment values are invalid")
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin identity verification AI assessment: %w", err)
	}
	defer tx.Rollback()

	var settings IdentityVerificationAISettings
	if err := tx.QueryRowContext(ctx, `
		SELECT auto_process_enabled, auto_approve_threshold
		FROM identity_verification_ai_settings
		WHERE id = 1
		FOR SHARE
	`).Scan(&settings.AutoProcessEnabled, &settings.AutoApproveThreshold); err != nil {
		return nil, fmt.Errorf("load identity verification AI settings: %w", err)
	}
	eligible := assessment.PoseMatched && assessment.FaceMatched &&
		assessment.PoseScore >= settings.AutoApproveThreshold &&
		assessment.FaceScore >= settings.AutoApproveThreshold
	autoApprove := eligible && settings.AutoProcessEnabled
	verificationStatus := "needs_review"
	if eligible {
		verificationStatus = "eligible"
	}
	if autoApprove {
		verificationStatus = "auto_approved"
		var userID string
		err := tx.QueryRowContext(ctx, `
			UPDATE user_profiles
			SET verified = TRUE,
			    profile_photo_matching_enabled = request.profile_photo_matching_consent,
			    profile_photo_reference_key = CASE
			        WHEN request.profile_photo_matching_consent THEN request.pose_image_key
			        ELSE profile_photo_reference_key
			    END,
			    profile_photo_reference_expires_at = CASE
			        WHEN request.profile_photo_matching_consent THEN CURRENT_TIMESTAMP + INTERVAL '90 days'
			        ELSE profile_photo_reference_expires_at
			    END
			FROM identity_verification_requests AS request
			WHERE user_profiles.user_id = request.user_id
			  AND request.id = $1 AND user_profiles.verified = FALSE
			RETURNING user_profiles.user_id::text
		`, requestID).Scan(&userID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrIdentityVerificationConflict
		}
		if err != nil {
			return nil, fmt.Errorf("auto-verify identity profile: %w", err)
		}
	}
	poseStatus := "needs_review"
	if assessment.PoseMatched && assessment.PoseScore >= settings.AutoApproveThreshold {
		poseStatus = "passed"
	}
	newRequestStatus := "pending_review"
	if autoApprove {
		newRequestStatus = "approved"
	}
	var userID string
	err = tx.QueryRowContext(ctx, `
		UPDATE identity_verification_requests
		SET pose_ai_status = $2::varchar,
		    pose_ai_matched = $3,
		    pose_ai_score = $4,
		    pose_ai_detected_pose = 'Compared with stored reference image',
		    pose_ai_feedback = $5::varchar,
		    pose_ai_model = $6::varchar,
		    pose_ai_analyzed_at = CURRENT_TIMESTAMP,
		    pose_ai_passed_at = CASE WHEN $2::varchar = 'passed' THEN CURRENT_TIMESTAMP ELSE NULL END,
		    face_ai_matched = $7,
		    face_ai_score = $8,
		    verification_ai_status = $9::varchar,
		    verification_ai_threshold = $11,
		    verification_ai_feedback = $5::varchar,
		    verification_ai_claimed_at = NULL,
		    verification_ai_processed_at = CURRENT_TIMESTAMP,
		    status = $10::varchar,
		    reviewed_at = CASE WHEN $10::varchar = 'approved' THEN CURRENT_TIMESTAMP ELSE reviewed_at END,
		    review_note = CASE WHEN $10::varchar = 'approved' THEN 'Automatically approved after consented AI assessment.' ELSE review_note END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND status = 'pending_review'
		  AND verification_ai_consent = TRUE AND verification_ai_status = 'processing'
		RETURNING user_id::text
	`, requestID, poseStatus, assessment.PoseMatched, assessment.PoseScore,
		assessment.Feedback, model, assessment.FaceMatched, assessment.FaceScore,
		verificationStatus, newRequestStatus, settings.AutoApproveThreshold).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIdentityVerificationConflict
	}
	if err != nil {
		return nil, fmt.Errorf("save identity verification AI assessment: %w", err)
	}
	action := "IDENTITY_VERIFICATION_AI_NEEDS_REVIEW"
	if eligible {
		action = "IDENTITY_VERIFICATION_AI_ELIGIBLE"
	}
	if autoApprove {
		action = "IDENTITY_VERIFICATION_AI_AUTO_APPROVED"
	}
	reason := fmt.Sprintf(
		"Pose score %d/100; face match score %d/100; threshold %d; model %s",
		assessment.PoseScore, assessment.FaceScore, settings.AutoApproveThreshold, model,
	)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO admin_audit_logs (admin_id, action, target_id, reason)
		VALUES (NULLIF($1, '')::uuid, $2, $3, $4)
	`, adminID, action, userID, reason); err != nil {
		return nil, fmt.Errorf("audit identity verification AI assessment: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit identity verification AI assessment: %w", err)
	}
	return &IdentityVerificationAssessmentOutcome{
		AutoApproved: autoApprove,
		UserID:       userID,
		Threshold:    settings.AutoApproveThreshold,
	}, nil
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
		SELECT request.id::text, COALESCE(request.user_id::text, ''),
		       request.id_front_key, request.id_back_key, request.pose_image_key,
		       pose.reference_image_key
		FROM identity_verification_requests request
		JOIN identity_verification_poses pose ON pose.id = request.pose_id
		WHERE request.id = $1 AND request.status = 'pending_review'
		  AND request.pose_image_key IS NOT NULL
	`, requestID).Scan(&media.ID, &media.UserID, &media.FrontKey, &media.BackKey, &media.PoseImageKey, &media.PoseReferenceKey)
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
	var profilePhotoMatchingConsent bool
	err = tx.QueryRowContext(ctx, `
		SELECT request.user_id::text, request.id_front_key, request.id_back_key,
		       request.pose_image_key, pose.reference_image_key, request.status,
		       request.profile_photo_matching_consent
		FROM identity_verification_requests request
		JOIN identity_verification_poses pose ON pose.id = request.pose_id
		WHERE request.id = $1
		FOR UPDATE OF request
	`, requestID).Scan(
		&userID, &media.FrontKey, &media.BackKey, &media.PoseImageKey,
		&media.PoseReferenceKey, &status, &profilePhotoMatchingConsent,
	)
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
			UPDATE user_profiles
			SET verified = TRUE,
			    profile_photo_matching_enabled = $2,
			    profile_photo_reference_key = CASE
			        WHEN $2 THEN $3 ELSE profile_photo_reference_key
			    END,
			    profile_photo_reference_expires_at = CASE
			        WHEN $2 THEN CURRENT_TIMESTAMP + INTERVAL '90 days'
			        ELSE profile_photo_reference_expires_at
			    END
			WHERE user_id = $1
		`, media.UserID, profilePhotoMatchingConsent, media.PoseImageKey)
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
		media.RetainPoseImage = profilePhotoMatchingConsent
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
		UPDATE identity_verification_requests AS request
		SET id_front_key = '', id_back_key = '',
		    pose_image_key = CASE
		        WHEN (SELECT profile.profile_photo_reference_key FROM user_profiles profile
		              WHERE profile.user_id = request.user_id) = request.pose_image_key
		        THEN request.pose_image_key ELSE NULL
		    END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE request.id = $1
		  AND request.status IN ('approved', 'rejected', 'expired')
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
		SELECT request.id::text, COALESCE(request.user_id::text, ''),
		       request.id_front_key, request.id_back_key,
		       CASE WHEN profile.profile_photo_reference_key = request.pose_image_key
		            THEN '' ELSE COALESCE(request.pose_image_key, '') END
		FROM identity_verification_requests request
		LEFT JOIN user_profiles profile ON profile.user_id = request.user_id
		WHERE request.status IN ('approved', 'rejected', 'expired')
		  AND (request.id_front_key <> '' OR request.id_back_key <> ''
		       OR (request.pose_image_key IS NOT NULL
		           AND profile.profile_photo_reference_key IS DISTINCT FROM request.pose_image_key))
		ORDER BY request.reviewed_at NULLS FIRST, request.updated_at ASC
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
