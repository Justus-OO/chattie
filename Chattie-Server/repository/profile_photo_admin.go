package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"chattie-backend/models"
)

var ErrProfilePhotoReviewNotFound = errors.New("pending profile photo review not found")

func (r *Repository) GetPendingProfilePhotoReviews(ctx context.Context, limit, offset int) ([]models.ProfilePhotoReview, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT review.id::text, review.user_id::text, COALESCE(u.username, 'Unknown'),
		       review.media_id::text, media.url,
		       COALESCE((
		           SELECT primary_media.url FROM user_media primary_media
		           WHERE primary_media.user_id = review.user_id AND primary_media.is_primary = TRUE
		           ORDER BY primary_media.created_at ASC LIMIT 1
		       ), ''),
		       review.make_primary, review.ai_matched,
		       review.ai_score, review.ai_feedback, review.review_reason, review.created_at
		FROM profile_photo_change_reviews review
		JOIN user_media media ON media.id = review.media_id
		JOIN users u ON u.id = review.user_id
		WHERE review.status = 'pending'
		ORDER BY review.created_at ASC, review.id ASC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("load pending profile photo reviews: %w", err)
	}
	defer rows.Close()
	reviews := make([]models.ProfilePhotoReview, 0)
	for rows.Next() {
		var review models.ProfilePhotoReview
		var matched sql.NullBool
		var score sql.NullInt64
		if err := rows.Scan(
			&review.ID, &review.UserID, &review.Username, &review.MediaID, &review.URL, &review.PrimaryURL,
			&review.MakePrimary, &matched, &score, &review.AIFeedback,
			&review.ReviewReason, &review.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan profile photo review: %w", err)
		}
		if matched.Valid {
			value := matched.Bool
			review.AIMatched = &value
		}
		if score.Valid {
			value := int(score.Int64)
			review.AIScore = &value
		}
		reviews = append(reviews, review)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending profile photo reviews: %w", err)
	}
	return reviews, nil
}

func (r *Repository) ReviewProfilePhoto(ctx context.Context, adminID, reviewID, decision, reason string) error {
	if decision != "approved" && decision != "rejected" {
		return errors.New("profile photo review decision must be approved or rejected")
	}
	reason = strings.TrimSpace(reason)
	if len(reason) > 1000 {
		return errors.New("profile photo review note is too long")
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin profile photo review: %w", err)
	}
	defer tx.Rollback()

	var userID, mediaID, reviewReason string
	var makePrimary bool
	if err := tx.QueryRowContext(ctx, `
		SELECT user_id::text, media_id::text, make_primary, review_reason
		FROM profile_photo_change_reviews
		WHERE id = $1 AND status = 'pending'
		FOR UPDATE
	`, reviewID).Scan(&userID, &mediaID, &makePrimary, &reviewReason); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrProfilePhotoReviewNotFound
		}
		return fmt.Errorf("load pending profile photo review: %w", err)
	}
	if decision == "approved" && makePrimary {
		if _, err := tx.ExecContext(ctx, `
			UPDATE user_media SET is_primary = (id = $2) WHERE user_id = $1
		`, userID, mediaID); err != nil {
			return fmt.Errorf("set approved profile photo as primary: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE user_profiles SET avatar_url = (
				SELECT url FROM user_media WHERE id = $2 AND user_id = $1
			) WHERE user_id = $1
		`, userID, mediaID); err != nil {
			return fmt.Errorf("update approved profile avatar: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE profile_photo_change_reviews
		SET status = $2, reviewer_id = $3, reviewed_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`, reviewID, decision, adminID); err != nil {
		return fmt.Errorf("save profile photo review decision: %w", err)
	}
	action := "PROFILE_PHOTO_" + strings.ToUpper(decision)
	auditReason := strings.TrimSpace(strings.Join([]string{reviewReason, reason}, " | "))
	if auditReason == "" {
		auditReason = "Profile photo reviewed"
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO admin_audit_logs (admin_id, admin_username, action, target_id, reason)
		SELECT $1, COALESCE(username, 'ADMIN'), $2, $3, $4
		FROM users WHERE id = $1
	`, adminID, action, userID, auditReason); err != nil {
		return fmt.Errorf("audit profile photo review: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit profile photo review: %w", err)
	}
	return nil
}
