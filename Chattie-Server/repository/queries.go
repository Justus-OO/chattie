package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"chattie-backend/models"
)

// Repository struct holds the database connection pool
type Repository struct {
	DB *sql.DB
}

// NewRepository creates a new instance of the database repository
func NewRepository(db *sql.DB) *Repository {
	return &Repository{DB: db}
}

// CreateUser safely inserts a new user and returns the generated UUID and timestamp
func (r *Repository) CreateUser(user *models.User) error {
	query := `
       INSERT INTO users (username, email, password_hash, role, provider) 
       VALUES ($1, $2, $3, $4, $5) 
       RETURNING id, created_at, token_version`

	// Execute the query and map the returned PostgreSQL ID and Timestamp back to the Go struct
	err := r.DB.QueryRow(query, user.Username, user.Email, user.Password, user.Role, user.Provider).
		Scan(&user.ID, &user.CreatedAt, &user.TokenVersion)

	return err
}

func (r *Repository) CreateAuthUser(ctx context.Context, user *models.User, emailVerified bool) error {
	return r.DB.QueryRowContext(ctx, `
		INSERT INTO users (username, email, password_hash, role, provider, status, email_verified_at)
		VALUES ($1, $2, $3, 'client', $4, 'onboarding',
			CASE WHEN $5 THEN CURRENT_TIMESTAMP ELSE NULL END)
		RETURNING id, created_at, token_version, status, email_verified_at IS NOT NULL
	`, user.Username, user.Email, user.Password, user.Provider, emailVerified).
		Scan(&user.ID, &user.CreatedAt, &user.TokenVersion, &user.Status, &user.EmailVerified)
}

func (r *Repository) RecordSuccessfulLogin(ctx context.Context, userID string) error {
	result, err := r.DB.ExecContext(ctx, `
		UPDATE users
		SET last_active = CURRENT_TIMESTAMP
		WHERE id = $1
	`, userID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// GetUserByEmail fetches a user for login authentication
func (r *Repository) GetUserByEmail(email string) (*models.User, error) {
	user, err := r.GetUserByEmailContext(context.Background(), email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("invalid credentials")
	}
	return user, err
}

func (r *Repository) GetUserByEmailContext(ctx context.Context, email string) (*models.User, error) {
	query := `
       SELECT id, username, email, password_hash, role, status, created_at, provider, token_version,
	          email_verified_at IS NOT NULL
       FROM users 
       WHERE email = $1`

	user := &models.User{}
	err := r.DB.QueryRowContext(ctx, query, email).
		Scan(&user.ID, &user.Username, &user.Email, &user.Password, &user.Role, &user.Status, &user.CreatedAt, &user.Provider, &user.TokenVersion, &user.EmailVerified)
	if err != nil {
		return nil, err
	}

	return user, nil
}

func (r *Repository) MarkEmailVerified(ctx context.Context, userID string) error {
	result, err := r.DB.ExecContext(ctx, `
		UPDATE users
		SET email_verified_at = COALESCE(email_verified_at, CURRENT_TIMESTAMP),
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`, userID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) GetPasswordHash(ctx context.Context, userID string) (string, error) {
	var passwordHash string
	err := r.DB.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&passwordHash)
	return passwordHash, err
}

func (r *Repository) UpdatePasswordHash(ctx context.Context, userID string, passwordHash string) error {
	result, err := r.DB.ExecContext(ctx, `
		UPDATE users SET password_hash = $1, updated_at = CURRENT_TIMESTAMP
		WHERE id = $2
	`, passwordHash, userID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// generateRandomAlias creates a string like "User-4A2B"
func generateRandomAlias() (string, error) {
	randomBytes := make([]byte, 8)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}
	return fmt.Sprintf("User-%s", strings.ToUpper(hex.EncodeToString(randomBytes))), nil
}

// ProvisionAfterDarkViewer creates the default anonymous viewer profile
func (r *Repository) ProvisionAfterDarkViewer(ctx context.Context, userID string) error {
	return provisionAfterDarkViewer(ctx, r.DB, userID)
}

type contextExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func provisionAfterDarkViewer(ctx context.Context, executor contextExecutor, userID string) error {
	alias, err := generateRandomAlias()
	if err != nil {
		return err
	}

	// Create the viewer profile. Explicit consent and age verification are left NULL
	// until the user actually interacts with the explicit gate.
	query := `
       INSERT INTO ad_viewer_profiles (user_id, alias, created_at, updated_at) 
       VALUES ($1, $2, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
       ON CONFLICT (user_id) DO NOTHING
    `
	_, err = executor.ExecContext(ctx, query, userID, alias)
	return err
}
