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
	ErrProfilePhotoReferenceUnavailable = errors.New("profile photo matching reference is unavailable")
	ErrProfilePhotoMediaNotFound        = errors.New("profile photo media not found")
	ErrProfilePhotoMatchReviewRequired  = errors.New("profile photo change requires identity matching review")
)

type ProfilePhotoMatchInput struct {
	MediaURL           string
	ReferenceKey       string
	ReferenceURL       string
	MatchingEnabled    bool
	ReferenceAvailable bool
	ReferenceExpiresAt *time.Time
}

func (r *SettingsRepository) WithdrawProfilePhotoMatching(ctx context.Context, userID string) (string, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin profile photo consent withdrawal: %w", err)
	}
	defer tx.Rollback()
	var key string
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(profile_photo_reference_key, '')
		FROM user_profiles
		WHERE user_id = $1
		FOR UPDATE
	`, userID).Scan(&key); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrProfilePhotoReferenceUnavailable
		}
		return "", fmt.Errorf("load profile photo reference for withdrawal: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE user_profiles
		SET profile_photo_matching_enabled = FALSE,
		    profile_photo_reference_key = '',
		    profile_photo_reference_expires_at = NULL
		WHERE user_id = $1
	`, userID); err != nil {
		return "", fmt.Errorf("withdraw profile photo consent: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE profile_photo_change_reviews
		SET status = 'cancelled', reviewed_at = CURRENT_TIMESTAMP
		WHERE user_id = $1 AND status = 'pending'
	`, userID); err != nil {
		return "", fmt.Errorf("cancel profile photo change reviews: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit profile photo consent withdrawal: %w", err)
	}
	return key, nil
}

func (r *AdminRepository) CleanupExpiredProfilePhotoReferences(ctx context.Context, limit int) ([]string, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin profile photo reference cleanup: %w", err)
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `
		SELECT user_id::text, profile_photo_reference_key
		FROM user_profiles
		WHERE profile_photo_matching_enabled = TRUE
		  AND profile_photo_reference_key <> ''
		  AND profile_photo_reference_expires_at IS NOT NULL
		  AND profile_photo_reference_expires_at <= CURRENT_TIMESTAMP
		ORDER BY profile_photo_reference_expires_at ASC
		LIMIT $1
		FOR UPDATE
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("load expired profile photo references: %w", err)
	}
	type expiredReference struct {
		UserID string
		Key    string
	}
	expired := make([]expiredReference, 0)
	for rows.Next() {
		var item expiredReference
		if err := rows.Scan(&item.UserID, &item.Key); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan expired profile photo reference: %w", err)
		}
		expired = append(expired, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate expired profile photo references: %w", err)
	}
	keys := make([]string, 0, len(expired))
	for _, item := range expired {
		if _, err := tx.ExecContext(ctx, `
		UPDATE user_profiles
		SET profile_photo_matching_enabled = FALSE,
		    profile_photo_reference_key = '',
		    profile_photo_reference_expires_at = NULL
		WHERE user_id = $1::uuid
		`, item.UserID); err != nil {
			return nil, fmt.Errorf("clear expired profile photo reference: %w", err)
		}
		keys = append(keys, item.Key)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit profile photo reference cleanup: %w", err)
	}
	return keys, nil
}

func (r *SettingsRepository) GetProfilePhotoMatchInput(
	ctx context.Context,
	userID, mediaID string,
) (*ProfilePhotoMatchInput, error) {
	var input ProfilePhotoMatchInput
	var expiresAt sql.NullTime
	err := r.DB.QueryRowContext(ctx, `
		SELECT media.url, profile.profile_photo_reference_key,
		       profile.profile_photo_matching_enabled,
		       profile.profile_photo_reference_expires_at,
		       COALESCE((
		           SELECT primary_media.url FROM user_media primary_media
		           WHERE primary_media.user_id = media.user_id AND primary_media.is_primary = TRUE
		           ORDER BY primary_media.created_at ASC
		           LIMIT 1
		       ), '')
		FROM user_media media
		JOIN user_profiles profile ON profile.user_id = media.user_id
		WHERE media.id = $1 AND media.user_id = $2
	`, mediaID, userID).Scan(
		&input.MediaURL, &input.ReferenceKey, &input.MatchingEnabled, &expiresAt, &input.ReferenceURL,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrProfilePhotoMediaNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load profile photo matching input: %w", err)
	}
	if expiresAt.Valid {
		input.ReferenceExpiresAt = &expiresAt.Time
	}
	input.ReferenceAvailable = input.ReferenceKey != "" && expiresAt.Valid &&
		expiresAt.Time.After(time.Now()) && input.ReferenceURL != ""
	return &input, nil
}

func (r *SettingsRepository) QueueProfilePhotoReview(
	ctx context.Context,
	userID, mediaID string,
	makePrimary bool,
	reason string,
) error {
	if strings.TrimSpace(reason) == "" || len(reason) > 1000 {
		return errors.New("profile photo review reason is invalid")
	}
	_, err := r.DB.ExecContext(ctx, `
		INSERT INTO profile_photo_change_reviews
			(id, user_id, media_id, status, make_primary, review_reason)
		VALUES (gen_random_uuid(), $1, $2, 'pending', $3, $4)
		ON CONFLICT (user_id, media_id) WHERE status = 'pending'
		DO UPDATE SET make_primary = EXCLUDED.make_primary,
		              review_reason = EXCLUDED.review_reason
	`, userID, mediaID, makePrimary, strings.TrimSpace(reason))
	if err != nil {
		return fmt.Errorf("queue profile photo for review: %w", err)
	}
	return nil
}

func (r *SettingsRepository) RecordProfilePhotoAssessment(
	ctx context.Context,
	userID, mediaID, expectedReferenceKey, expectedReferenceURL, decision string,
	makePrimary bool,
	matched *bool,
	score *int,
	feedback, reason string,
) error {
	if decision != "pending" && decision != "approved" && decision != "rejected" {
		return errors.New("profile photo assessment decision is invalid")
	}
	if score != nil && (*score < 0 || *score > 100) {
		return errors.New("profile photo assessment score is invalid")
	}
	if len(feedback) > 600 || strings.TrimSpace(reason) == "" || len(reason) > 1000 {
		return errors.New("profile photo assessment details are invalid")
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin profile photo assessment: %w", err)
	}
	defer tx.Rollback()

	var currentReferenceKey string
	var matchingEnabled bool
	var expiresAt sql.NullTime
	if err := tx.QueryRowContext(ctx, `
		SELECT profile_photo_reference_key, profile_photo_matching_enabled,
		       profile_photo_reference_expires_at
		FROM user_profiles
		WHERE user_id = $1
		FOR UPDATE
	`, userID).Scan(&currentReferenceKey, &matchingEnabled, &expiresAt); err != nil {
		return fmt.Errorf("lock profile photo matching consent: %w", err)
	}
	if !matchingEnabled || currentReferenceKey != expectedReferenceKey ||
		!expiresAt.Valid || !expiresAt.Time.After(time.Now()) {
		return ErrProfilePhotoReferenceUnavailable
	}
	var currentPrimaryURL string
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE((
			SELECT url FROM user_media
			WHERE user_id = $1 AND is_primary = TRUE
			ORDER BY created_at ASC
			LIMIT 1
		), '')
	`, userID).Scan(&currentPrimaryURL); err != nil {
		return fmt.Errorf("verify profile photo comparison image: %w", err)
	}
	if currentPrimaryURL != expectedReferenceURL {
		return ErrProfilePhotoReferenceUnavailable
	}
	var owned bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM user_media WHERE id = $1 AND user_id = $2)
	`, mediaID, userID).Scan(&owned); err != nil {
		return fmt.Errorf("validate profile photo ownership: %w", err)
	}
	if !owned {
		return ErrProfilePhotoMediaNotFound
	}

	if decision == "pending" {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO profile_photo_change_reviews
				(id, user_id, media_id, status, make_primary, ai_matched, ai_score, ai_feedback, review_reason)
			VALUES (gen_random_uuid(), $1, $2, 'pending', $7, $3, $4, $5, $6)
			ON CONFLICT (user_id, media_id) WHERE status = 'pending'
			DO UPDATE SET make_primary = EXCLUDED.make_primary,
			              ai_matched = EXCLUDED.ai_matched,
			              ai_score = EXCLUDED.ai_score,
			              ai_feedback = EXCLUDED.ai_feedback,
			              review_reason = EXCLUDED.review_reason
		`, userID, mediaID, matched, score, strings.TrimSpace(feedback), strings.TrimSpace(reason), makePrimary)
		if err != nil {
			return fmt.Errorf("queue profile photo change: %w", err)
		}
		return tx.Commit()
	}

	result, err := tx.ExecContext(ctx, `
		UPDATE profile_photo_change_reviews
		SET status = $3, make_primary = $4, ai_matched = $5, ai_score = $6,
		    ai_feedback = $7, review_reason = $8,
		    reviewed_at = CASE WHEN $3 = 'pending' THEN NULL ELSE CURRENT_TIMESTAMP END
		WHERE user_id = $1 AND media_id = $2 AND status = 'pending'
	`, userID, mediaID, decision, makePrimary, matched, score, strings.TrimSpace(feedback), strings.TrimSpace(reason))
	if err != nil {
		return fmt.Errorf("update profile photo assessment: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check profile photo assessment update: %w", err)
	}
	if updated == 0 {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO profile_photo_change_reviews
				(id, user_id, media_id, status, make_primary, ai_matched, ai_score, ai_feedback,
				 review_reason, reviewed_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8,
			        CASE WHEN $3 = 'pending' THEN NULL ELSE CURRENT_TIMESTAMP END)
		`, userID, mediaID, decision, makePrimary, matched, score, strings.TrimSpace(feedback), strings.TrimSpace(reason))
		if err != nil {
			return fmt.Errorf("record profile photo assessment: %w", err)
		}
	}
	if decision == "approved" && makePrimary {
		if _, err := tx.ExecContext(ctx, `
			UPDATE user_media SET is_primary = (id = $2) WHERE user_id = $1
		`, userID, mediaID); err != nil {
			return fmt.Errorf("set assessed profile photo: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE user_profiles SET avatar_url = (
				SELECT url FROM user_media WHERE id = $2 AND user_id = $1
			) WHERE user_id = $1
		`, userID, mediaID); err != nil {
			return fmt.Errorf("update assessed profile avatar: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit profile photo assessment: %w", err)
	}
	return nil
}
