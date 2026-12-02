package repository

import (
	"context"
	"fmt"
)

type UserDataDossier struct {
	Profile      DataDossierProfile
	Subscription DataDossierSubscription
	Settings     DataDossierSettings
	Matches      []DataDossierMatch
	Messages     []DataDossierMessage
	Blocks       []DataDossierBlock
	Sessions     []DataDossierSession
	Transactions []DataDossierTransaction
	Interactions []DataDossierInteraction
	Tags         []string
	Media        []DataDossierMedia
	Reports      []DataDossierReport
	GeneratedAt  string
}

type DataDossierProfile struct {
	ID, Username, Email, EmailVerifiedAt, Provider, Role, Status, CreatedAt string
	DisplayName, Gender, DateOfBirth, Bio, PhoneNumber, PhoneVerifiedAt     string
	JobTitle, Intent, HeightCm, AvatarURL, CoverURL                         string
	City, Country, CountryCode, Latitude, Longitude                         string
	IsVerified                                                              bool
}

type DataDossierSubscription struct {
	Plan, Status, StartedAt, ExpiresAt string
}

type DataDossierSettings struct {
	Language, ShowMe, InterestedIn                                string
	LanguageAuto, GlobalMode, Incognito, ReadReceipts             bool
	NotifyMatches, NotifyMessages, NotifySuperLikes, NotifyOffers bool
	SpotifyConnected, InstagramConnected                          bool
	MinAge, MaxAge, MaxDistanceKm                                 int
}

type DataDossierMatch struct {
	ID, PeerName, MatchedAt, Status string
}

type DataDossierMessage struct {
	SentAt, Direction, Recipient, Type, Content, Media string
}

type DataDossierBlock struct {
	Direction, Username, CreatedAt string
}

type DataDossierSession struct {
	Device, IPAddress, CreatedAt, LastActive, State string
}

type DataDossierTransaction struct {
	Date, Type, Amount, Status, Counterparty string
}

type DataDossierInteraction struct {
	Action, PeerName, CreatedAt string
	IsMatch                     bool
}

type DataDossierMedia struct {
	ID, URL, MimeType, CreatedAt string
	IsPrimary                    bool
}

type DataDossierReport struct {
	ID, Direction, Target, Reason, Description, Status, CreatedAt string
}

func (r *SettingsRepository) GetUserDataDossier(ctx context.Context, userID string) (*UserDataDossier, error) {
	dossier := &UserDataDossier{
		Matches:      []DataDossierMatch{},
		Messages:     []DataDossierMessage{},
		Blocks:       []DataDossierBlock{},
		Sessions:     []DataDossierSession{},
		Transactions: []DataDossierTransaction{},
		Interactions: []DataDossierInteraction{},
		Tags:         []string{},
		Media:        []DataDossierMedia{},
		Reports:      []DataDossierReport{},
	}

	err := r.DB.QueryRowContext(ctx, `
		SELECT u.id::text, u.username, u.email,
		       COALESCE(TO_CHAR(u.email_verified_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"'), ''),
		       u.provider, u.role, u.status,
		       TO_CHAR(u.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"'),
		       COALESCE(p.display_name, ''), COALESCE(p.gender, ''),
		       COALESCE(p.date_of_birth::text, ''), COALESCE(p.bio, ''),
		       COALESCE(p.phone_number, ''),
		       COALESCE(TO_CHAR(p.phone_verified_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"'), ''),
		       COALESCE(p.job_title, ''), COALESCE(p.intent, 'All'),
		       COALESCE(p.height_cm::text, ''), COALESCE(p.avatar_url, ''), COALESCE(p.cover_url, ''),
		       COALESCE(p.verified, FALSE), COALESCE(l.city, ''),
		       COALESCE(l.country, ''), COALESCE(l.country_code, ''),
		       COALESCE(l.latitude::text, ''), COALESCE(l.longitude::text, '')
		FROM users u
		LEFT JOIN user_profiles p ON p.user_id = u.id
		LEFT JOIN user_locations l ON l.user_id = u.id
		WHERE u.id = $1
	`, userID).Scan(
		&dossier.Profile.ID, &dossier.Profile.Username, &dossier.Profile.Email, &dossier.Profile.EmailVerifiedAt,
		&dossier.Profile.Provider,
		&dossier.Profile.Role, &dossier.Profile.Status, &dossier.Profile.CreatedAt,
		&dossier.Profile.DisplayName, &dossier.Profile.Gender, &dossier.Profile.DateOfBirth,
		&dossier.Profile.Bio, &dossier.Profile.PhoneNumber, &dossier.Profile.PhoneVerifiedAt,
		&dossier.Profile.JobTitle, &dossier.Profile.Intent, &dossier.Profile.HeightCm,
		&dossier.Profile.AvatarURL, &dossier.Profile.CoverURL, &dossier.Profile.IsVerified, &dossier.Profile.City,
		&dossier.Profile.Country, &dossier.Profile.CountryCode,
		&dossier.Profile.Latitude, &dossier.Profile.Longitude,
	)
	if err != nil {
		return nil, fmt.Errorf("fetch dossier account profile: %w", err)
	}

	err = r.DB.QueryRowContext(ctx, `
		SELECT COALESCE(tier.name, 'None'), COALESCE(sub.status, 'none'),
		       COALESCE(TO_CHAR(sub.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"'), ''),
		       COALESCE(TO_CHAR(sub.expires_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"'), '')
		FROM users u
		LEFT JOIN user_subscriptions sub ON sub.user_id = u.id
		LEFT JOIN subscription_tiers tier ON tier.id = sub.tier_id
		WHERE u.id = $1
	`, userID).Scan(
		&dossier.Subscription.Plan, &dossier.Subscription.Status,
		&dossier.Subscription.StartedAt, &dossier.Subscription.ExpiresAt,
	)
	if err != nil {
		return nil, fmt.Errorf("fetch dossier subscription: %w", err)
	}

	err = r.DB.QueryRowContext(ctx, `
		SELECT COALESCE(us.language, ''), COALESCE(us.language_auto, FALSE),
		       COALESCE(us.global_mode, FALSE), COALESCE(us.privacy_incognito, FALSE),
		       COALESCE(us.show_me, 'Everyone'), COALESCE(us.privacy_read_receipts, TRUE),
		       COALESCE(us.notif_new_matches, TRUE), COALESCE(us.notif_messages, TRUE),
		       COALESCE(us.notif_super_likes, TRUE), COALESCE(us.notif_promotions, FALSE),
		       COALESCE(us.conn_spotify, FALSE), COALESCE(us.conn_instagram, FALSE),
		       COALESCE(pref.interested_in, 'All'), COALESCE(pref.min_age, 18),
		       COALESCE(pref.max_age, 99), COALESCE(pref.max_distance_km, 50)
		FROM users u
		LEFT JOIN user_settings us ON us.user_id = u.id
		LEFT JOIN user_preferences pref ON pref.user_id = u.id
		WHERE u.id = $1
	`, userID).Scan(
		&dossier.Settings.Language, &dossier.Settings.LanguageAuto,
		&dossier.Settings.GlobalMode, &dossier.Settings.Incognito,
		&dossier.Settings.ShowMe, &dossier.Settings.ReadReceipts,
		&dossier.Settings.NotifyMatches, &dossier.Settings.NotifyMessages,
		&dossier.Settings.NotifySuperLikes, &dossier.Settings.NotifyOffers,
		&dossier.Settings.SpotifyConnected, &dossier.Settings.InstagramConnected,
		&dossier.Settings.InterestedIn,
		&dossier.Settings.MinAge, &dossier.Settings.MaxAge, &dossier.Settings.MaxDistanceKm,
	)
	if err != nil {
		return nil, fmt.Errorf("fetch dossier preferences: %w", err)
	}

	matchRows, err := r.DB.QueryContext(ctx, `
		SELECT other.id::text, COALESCE(profile.display_name, other.username),
		       TO_CHAR(MAX(interaction.created_at) AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"')
		FROM interactions interaction
		JOIN users other ON other.id = CASE
			WHEN interaction.actor_id = $1 THEN interaction.target_id
			ELSE interaction.actor_id
		END
		LEFT JOIN user_profiles profile ON profile.user_id = other.id
		WHERE interaction.is_match = TRUE
		  AND (interaction.actor_id = $1 OR interaction.target_id = $1)
		GROUP BY other.id, profile.display_name, other.username
		ORDER BY MAX(interaction.created_at) DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetch dossier matches: %w", err)
	}
	for matchRows.Next() {
		var match DataDossierMatch
		match.Status = "Matched"
		if err := matchRows.Scan(&match.ID, &match.PeerName, &match.MatchedAt); err != nil {
			matchRows.Close()
			return nil, fmt.Errorf("scan dossier match: %w", err)
		}
		dossier.Matches = append(dossier.Matches, match)
	}
	if err := matchRows.Err(); err != nil {
		matchRows.Close()
		return nil, fmt.Errorf("iterate dossier matches: %w", err)
	}
	if err := matchRows.Close(); err != nil {
		return nil, fmt.Errorf("close dossier match rows: %w", err)
	}

	messageRows, err := r.DB.QueryContext(ctx, `
		SELECT TO_CHAR(message.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"'),
		       CASE WHEN message.sender_id = $1 THEN 'Sent' ELSE 'Received' END,
		       CASE WHEN message.room_id IS NOT NULL AND message.recipient_id IS NULL
		            THEN 'Room ' || message.room_id
		            ELSE COALESCE(peer.username, 'Deleted account') END,
		       COALESCE(message.message_kind, 'chat'), COALESCE(message.content, ''),
		       COALESCE(message.media, '')
		FROM messages message
		LEFT JOIN users peer ON peer.id = CASE
			WHEN message.sender_id = $1 THEN message.recipient_id
			ELSE message.sender_id
		END
		WHERE message.sender_id = $1 OR message.recipient_id = $1
		   OR EXISTS (
		       SELECT 1 FROM room_members member
		       WHERE member.room_id::text = message.room_id AND member.user_id = $1
		   )
		ORDER BY message.created_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetch dossier messages: %w", err)
	}
	for messageRows.Next() {
		var message DataDossierMessage
		if err := messageRows.Scan(&message.SentAt, &message.Direction, &message.Recipient, &message.Type, &message.Content, &message.Media); err != nil {
			messageRows.Close()
			return nil, fmt.Errorf("scan dossier message: %w", err)
		}
		dossier.Messages = append(dossier.Messages, message)
	}
	if err := messageRows.Err(); err != nil {
		messageRows.Close()
		return nil, fmt.Errorf("iterate dossier messages: %w", err)
	}
	if err := messageRows.Close(); err != nil {
		return nil, fmt.Errorf("close dossier message rows: %w", err)
	}

	blockRows, err := r.DB.QueryContext(ctx, `
		SELECT CASE WHEN block.blocker_id = $1 THEN 'Blocked by you' ELSE 'Blocked you' END,
		       COALESCE(other.username, 'Deleted account'),
		       TO_CHAR(block.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"')
		FROM blocks block
		JOIN users other ON other.id = CASE
			WHEN block.blocker_id = $1 THEN block.blocked_id
			ELSE block.blocker_id
		END
		WHERE block.blocker_id = $1 OR block.blocked_id = $1
		ORDER BY block.created_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetch dossier blocks: %w", err)
	}
	for blockRows.Next() {
		var block DataDossierBlock
		if err := blockRows.Scan(&block.Direction, &block.Username, &block.CreatedAt); err != nil {
			blockRows.Close()
			return nil, fmt.Errorf("scan dossier block: %w", err)
		}
		dossier.Blocks = append(dossier.Blocks, block)
	}
	if err := blockRows.Err(); err != nil {
		blockRows.Close()
		return nil, fmt.Errorf("iterate dossier blocks: %w", err)
	}
	if err := blockRows.Close(); err != nil {
		return nil, fmt.Errorf("close dossier block rows: %w", err)
	}

	sessionRows, err := r.DB.QueryContext(ctx, `
		SELECT COALESCE(user_agent, ''), COALESCE(ip_address::text, ''),
		       TO_CHAR(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"'),
		       TO_CHAR(last_seen_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"'),
		       CASE
		           WHEN revoked_at IS NOT NULL THEN 'Revoked'
		           WHEN expires_at <= CURRENT_TIMESTAMP THEN 'Expired'
		           ELSE 'Active'
		       END
		FROM auth_sessions
		WHERE user_id = $1
		ORDER BY last_seen_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetch dossier sessions: %w", err)
	}
	for sessionRows.Next() {
		var session DataDossierSession
		if err := sessionRows.Scan(&session.Device, &session.IPAddress, &session.CreatedAt, &session.LastActive, &session.State); err != nil {
			sessionRows.Close()
			return nil, fmt.Errorf("scan dossier session: %w", err)
		}
		dossier.Sessions = append(dossier.Sessions, session)
	}
	if err := sessionRows.Err(); err != nil {
		sessionRows.Close()
		return nil, fmt.Errorf("iterate dossier sessions: %w", err)
	}
	if err := sessionRows.Close(); err != nil {
		return nil, fmt.Errorf("close dossier session rows: %w", err)
	}

	transactionRows, err := r.DB.QueryContext(ctx, `
		SELECT TO_CHAR(transaction.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"'),
		       transaction.tx_type, transaction.amount::text, transaction.status,
		       COALESCE(counterparty.username, 'Platform')
		FROM transactions transaction
		LEFT JOIN users counterparty ON counterparty.id = CASE
			WHEN transaction.client_id = $1 THEN transaction.model_id
			WHEN transaction.model_id = $1 THEN transaction.client_id
			ELSE NULL
		END
		WHERE transaction.client_id = $1 OR transaction.model_id = $1
		ORDER BY transaction.created_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetch dossier transactions: %w", err)
	}
	for transactionRows.Next() {
		var transaction DataDossierTransaction
		if err := transactionRows.Scan(&transaction.Date, &transaction.Type, &transaction.Amount, &transaction.Status, &transaction.Counterparty); err != nil {
			transactionRows.Close()
			return nil, fmt.Errorf("scan dossier transaction: %w", err)
		}
		dossier.Transactions = append(dossier.Transactions, transaction)
	}
	if err := transactionRows.Err(); err != nil {
		transactionRows.Close()
		return nil, fmt.Errorf("iterate dossier transactions: %w", err)
	}
	if err := transactionRows.Close(); err != nil {
		return nil, fmt.Errorf("close dossier transaction rows: %w", err)
	}

	interactionRows, err := r.DB.QueryContext(ctx, `
		SELECT CASE WHEN interaction.actor_id = $1
		            THEN COALESCE(interaction.action_type, '')
		            ELSE 'Received ' || COALESCE(interaction.action_type, '') END,
		       COALESCE(profile.display_name, peer.username),
		       TO_CHAR(interaction.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"'),
		       COALESCE(interaction.is_match, FALSE)
		FROM interactions interaction
		JOIN users peer ON peer.id = CASE
			WHEN interaction.actor_id = $1 THEN interaction.target_id
			ELSE interaction.actor_id
		END
		LEFT JOIN user_profiles profile ON profile.user_id = peer.id
		WHERE interaction.actor_id = $1 OR interaction.target_id = $1
		ORDER BY interaction.created_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetch dossier interactions: %w", err)
	}
	for interactionRows.Next() {
		var interaction DataDossierInteraction
		if err := interactionRows.Scan(&interaction.Action, &interaction.PeerName, &interaction.CreatedAt, &interaction.IsMatch); err != nil {
			interactionRows.Close()
			return nil, fmt.Errorf("scan dossier interaction: %w", err)
		}
		dossier.Interactions = append(dossier.Interactions, interaction)
	}
	if err := interactionRows.Err(); err != nil {
		interactionRows.Close()
		return nil, fmt.Errorf("iterate dossier interactions: %w", err)
	}
	if err := interactionRows.Close(); err != nil {
		return nil, fmt.Errorf("close dossier interaction rows: %w", err)
	}

	tagRows, err := r.DB.QueryContext(ctx, `SELECT tag FROM user_tags WHERE user_id = $1 ORDER BY tag`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetch dossier tags: %w", err)
	}
	for tagRows.Next() {
		var tag string
		if err := tagRows.Scan(&tag); err != nil {
			tagRows.Close()
			return nil, fmt.Errorf("scan dossier tag: %w", err)
		}
		dossier.Tags = append(dossier.Tags, tag)
	}
	if err := tagRows.Err(); err != nil {
		tagRows.Close()
		return nil, fmt.Errorf("iterate dossier tags: %w", err)
	}
	if err := tagRows.Close(); err != nil {
		return nil, fmt.Errorf("close dossier tag rows: %w", err)
	}

	mediaRows, err := r.DB.QueryContext(ctx, `
		SELECT id::text, url, COALESCE(mime_type, ''), COALESCE(is_primary, FALSE),
		       TO_CHAR(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"')
		FROM user_media
		WHERE user_id = $1
		ORDER BY is_primary DESC, sort_order ASC, created_at ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetch dossier media: %w", err)
	}
	for mediaRows.Next() {
		var media DataDossierMedia
		if err := mediaRows.Scan(&media.ID, &media.URL, &media.MimeType, &media.IsPrimary, &media.CreatedAt); err != nil {
			mediaRows.Close()
			return nil, fmt.Errorf("scan dossier media: %w", err)
		}
		dossier.Media = append(dossier.Media, media)
	}
	if err := mediaRows.Err(); err != nil {
		mediaRows.Close()
		return nil, fmt.Errorf("iterate dossier media: %w", err)
	}
	if err := mediaRows.Close(); err != nil {
		return nil, fmt.Errorf("close dossier media rows: %w", err)
	}

	reportRows, err := r.DB.QueryContext(ctx, `
		SELECT report.id::text,
		       CASE WHEN report.reporter_id = $1 THEN 'Submitted by you' ELSE 'About your account' END,
		       CASE WHEN report.reporter_id = $1
		            THEN COALESCE(report.reported_username, target.username, 'Deleted account')
		            ELSE 'Your account' END,
		       report.reason, COALESCE(report.description, ''), COALESCE(report.status, 'pending'),
		       TO_CHAR(report.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS "UTC"')
		FROM reports report
		LEFT JOIN users target ON target.id = report.reported_id
		WHERE report.reporter_id = $1 OR report.reported_id = $1
		ORDER BY report.created_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetch dossier reports: %w", err)
	}
	for reportRows.Next() {
		var report DataDossierReport
		if err := reportRows.Scan(&report.ID, &report.Direction, &report.Target, &report.Reason, &report.Description, &report.Status, &report.CreatedAt); err != nil {
			reportRows.Close()
			return nil, fmt.Errorf("scan dossier report: %w", err)
		}
		dossier.Reports = append(dossier.Reports, report)
	}
	if err := reportRows.Err(); err != nil {
		reportRows.Close()
		return nil, fmt.Errorf("iterate dossier reports: %w", err)
	}
	if err := reportRows.Close(); err != nil {
		return nil, fmt.Errorf("close dossier report rows: %w", err)
	}

	return dossier, nil
}

func (r *SettingsRepository) EnqueueUserDataExport(ctx context.Context, userID string) (string, error) {
	var jobID string
	err := r.DB.QueryRowContext(ctx, `
		INSERT INTO export_jobs (user_id, export_type, status, next_attempt_at)
		VALUES ($1, 'user_data_dossier', 'pending', CURRENT_TIMESTAMP)
		RETURNING id::text
	`, userID).Scan(&jobID)
	return jobID, err
}
