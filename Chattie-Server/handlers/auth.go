package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"chattie-backend/middlewares"
	"chattie-backend/models"
	"chattie-backend/repository"
	"chattie-backend/services"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/api/idtoken"
)

type AuthHandler struct {
	Repo   *repository.Repository
	Events *services.EventHandler
	Email  *EmailHandler
	SMS    *services.SMSClient
}

// NewAuthHandler creates a new handler with the injected dependencies
func NewAuthHandler(repo *repository.Repository, events *services.EventHandler) *AuthHandler {
	return &AuthHandler{
		Repo:   repo,
		Events: events,
	}
}

// ============================================================================
// LOCAL AUTHENTICATION
// ============================================================================

// Register creates a new user securely
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrInvalidPayload", "Invalid request payload")})
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if !isValidUsername(req.Username) || !isValidEmail(req.Email) || len(req.Password) < 8 {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrWeakPassword", "A valid username, email, and password (min 8 characters) are required")})
		return
	}
	disposable, err := h.isDisposableEmail(r.Context(), req.Email)
	if err != nil {
		log.Printf("[AUTH] Could not check disposable-email rule: %v", err)
		http.Error(w, localized(r.Context(), "ErrRegistrationIsTemporarilyUnavailable", "Registration is temporarily unavailable"), http.StatusServiceUnavailable)
		return
	}
	if disposable {
		http.Error(w, localized(r.Context(), "ErrDisposableEmailProvidersAreNotSupported", "Disposable email providers are not supported"), http.StatusUnprocessableEntity)
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), 10)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrInternalServer", "Internal server error")})
		return
	}
	user := models.User{
		Username: req.Username,
		Email:    req.Email,
		Password: string(hashedPassword),
		Role:     "client",
		Status:   "onboarding",
		Provider: "local",
	}

	if err := h.Repo.CreateAuthUser(r.Context(), &user, false); err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			http.Error(w, localized(r.Context(), "ErrUserAlreadyExists", "An account with that email or username already exists"), http.StatusConflict)
			return
		}
		log.Printf("[AUTH] Failed to create local account: %v", err)
		http.Error(w, localized(r.Context(), "ErrInternalServer", "Internal server error"), http.StatusInternalServerError)
		return
	}

	detachedCtx := context.WithoutCancel(r.Context())
	go h.Events.ProcessEvent(detachedCtx, services.AppEvent{
		RecipientID:   user.ID,
		EmailTemplate: "welcome_email",
	})

	if err := h.Repo.ProvisionAfterDarkViewer(r.Context(), user.ID); err != nil {
		log.Printf("[AUTH] Failed to provision After Dark viewer profile for %s: %v", user.ID, err)
	}

	h.sendLoginOrChallenge(w, r, &user)
}

// Login verifies credentials and issues a secure JWT
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var creds struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&creds); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrInvalidPayload", "Invalid request payload")})
		return
	}

	creds.Email = strings.TrimSpace(strings.ToLower(creds.Email))

	user, err := h.Repo.GetUserByEmail(creds.Email)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrInvalidCredentials", "Invalid credentials")})
		return
	}

	// Google-linked accounts can use local login once they have set a password.
	if !supportsPasswordLogin(user.Provider) {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": localizedMessage(r.Context(), "TplLoginProviderRequired", "Please log in using your {{.Provider}} account", map[string]interface{}{"Provider": user.Provider})})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(creds.Password)); err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrInvalidCredentials", "Invalid credentials")})
		return
	}

	h.sendLoginOrChallenge(w, r, user)
}

// POST /api/settings/password
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, localized(r.Context(), "ErrInvalidRequestBody", "Invalid request body"), http.StatusBadRequest)
		return
	}
	if len(req.NewPassword) < 8 {
		http.Error(w, localized(r.Context(), "ErrNewPasswordMustBeAtLeast8Characters", "New password must be at least 8 characters"), http.StatusBadRequest)
		return
	}
	passwordHash, err := h.Repo.GetPasswordHash(r.Context(), userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyCurrentPassword", "Failed to verify current password"), http.StatusInternalServerError)
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.CurrentPassword)); err != nil {
		http.Error(w, localized(r.Context(), "ErrCurrentPasswordIsIncorrect", "Current password is incorrect"), http.StatusUnauthorized)
		return
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToUpdatePassword", "Failed to update password"), http.StatusInternalServerError)
		return
	}
	version, err := h.Repo.UpdatePasswordAndRevokeOtherSessions(r.Context(), userID, string(newHash))
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToUpdatePassword2", "Failed to update password"), http.StatusInternalServerError)
		return
	}
	role, _ := r.Context().Value(middlewares.RoleKey).(string)
	if role == "" {
		role = "client"
	}
	token, err := h.issueSessionToken(r, userID, role, version)
	if err != nil {
		http.Error(w, localized(r.Context(), "MsgPasswordUpdatedButSessionRefreshFailedPleaseSignInAgain", "Password updated, but session refresh failed. Please sign in again."), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "updated", "token": token})
}

// ============================================================================
// OAUTH / SOCIAL LOGIN
// ============================================================================

type OAuthRequest struct {
	IDToken string `json:"id_token"`
	Intent  string `json:"intent"`
}

// GoogleSignIn verifies a Google ID token and authenticates the user
func (h *AuthHandler) GoogleSignIn(w http.ResponseWriter, r *http.Request) {
	var req OAuthRequest
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, localized(r.Context(), "ErrInvalidPayloadShort", "Invalid payload"), http.StatusBadRequest)
		return
	}

	req.Intent = strings.TrimSpace(strings.ToLower(req.Intent))
	if req.Intent != "login" && req.Intent != "register" {
		http.Error(w, localized(r.Context(), "ErrInvalidPayloadShort", "Intent must be login or register"), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.IDToken) == "" {
		http.Error(w, localized(r.Context(), "ErrInvalidGoogleToken", "Invalid Google token"), http.StatusUnauthorized)
		return
	}

	clientID := strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID"))
	if clientID == "" {
		log.Printf("[AUTH] Google sign-in is unavailable: GOOGLE_CLIENT_ID is not configured")
		http.Error(w, localized(r.Context(), "ErrRegistrationIsTemporarilyUnavailable", "Google sign-in is temporarily unavailable"), http.StatusServiceUnavailable)
		return
	}

	payload, err := idtoken.Validate(r.Context(), req.IDToken, clientID)
	if err != nil {
		log.Printf("[AUTH] Google ID token validation failed: %v", err)
		http.Error(w, localized(r.Context(), "ErrInvalidGoogleToken", "Invalid Google token"), http.StatusUnauthorized)
		return
	}

	email, ok := payload.Claims["email"].(string)
	email = strings.TrimSpace(strings.ToLower(email))
	emailVerified, verifiedClaimPresent := payload.Claims["email_verified"].(bool)
	if !ok || !isValidEmail(email) || !verifiedClaimPresent || !emailVerified {
		log.Printf("[AUTH] Google ID token claims rejected: email_claim=%t email_valid=%t email_verified_claim=%t email_verified=%t",
			ok, ok && isValidEmail(email), verifiedClaimPresent, emailVerified)
		http.Error(w, localized(r.Context(), "ErrInvalidGoogleToken", "Google must confirm a valid email address"), http.StatusUnauthorized)
		return
	}
	name, _ := payload.Claims["name"].(string)
	if strings.TrimSpace(name) == "" {
		name = strings.Split(email, "@")[0]
	}

	user, lookupErr := h.Repo.GetUserByEmailContext(r.Context(), email)
	if lookupErr == nil {
		if req.Intent == "register" {
			http.Error(w, localized(r.Context(), "ErrUserAlreadyExists", "An account with this email already exists. Please sign in instead."), http.StatusConflict)
			return
		}
		if !supportsGoogleLogin(user.Provider) {
			http.Error(w, localized(r.Context(), "ErrAccountUsesDifferentSignInMethod", "This email uses a different sign-in method. Sign in with the method used to create the account."), http.StatusConflict)
			return
		}
		if !user.EmailVerified {
			if err := h.Repo.MarkEmailVerified(r.Context(), user.ID); err != nil {
				log.Printf("[AUTH] Failed to mark Google email verified for user %s: %v", user.ID, err)
				http.Error(w, localized(r.Context(), "MsgCouldNotCompleteSignIn", "Could not complete sign-in"), http.StatusInternalServerError)
				return
			}
			user.EmailVerified = true
		}
	} else if !errors.Is(lookupErr, sql.ErrNoRows) {
		log.Printf("[AUTH] Google account lookup failed: %v", lookupErr)
		http.Error(w, localized(r.Context(), "MsgCouldNotCompleteSignIn", "Could not complete sign-in"), http.StatusInternalServerError)
		return
	} else if req.Intent == "login" {
		http.Error(w, localized(r.Context(), "ErrGoogleAccountNotFound", "No account is registered for this Google profile. Create an account first."), http.StatusNotFound)
		return
	} else {
		disposable, ruleErr := h.isDisposableEmail(r.Context(), email)
		if ruleErr != nil {
			log.Printf("[AUTH] Could not check disposable-email rule: %v", ruleErr)
			http.Error(w, localized(r.Context(), "ErrRegistrationIsTemporarilyUnavailable2", "Registration is temporarily unavailable"), http.StatusServiceUnavailable)
			return
		}
		if disposable {
			http.Error(w, localized(r.Context(), "ErrDisposableEmailProvidersAreNotSupported2", "Disposable email providers are not supported"), http.StatusUnprocessableEntity)
			return
		}
		user = &models.User{
			Email:    email,
			Username: socialUsername(name),
			Password: "oauth_managed_account",
			Role:     "client",
			Provider: "google",
		}
		if err := h.Repo.CreateAuthUser(r.Context(), user, true); err != nil {
			var postgresError *pgconn.PgError
			if errors.As(err, &postgresError) && postgresError.Code == "23505" {
				http.Error(w, localized(r.Context(), "ErrUserAlreadyExists", "An account with this email already exists. Please sign in instead."), http.StatusConflict)
				return
			}
			log.Printf("[AUTH] Failed to create Google account: %v", err)
			http.Error(w, localized(r.Context(), "ErrFailedCreateAccount", "Failed to create account"), http.StatusInternalServerError)
			return
		}
		detachedCtx := context.WithoutCancel(r.Context())
		go h.Events.ProcessEvent(detachedCtx, services.AppEvent{
			RecipientID:   user.ID,
			EmailTemplate: "welcome_email",
		})
	}

	if err := h.Repo.ProvisionAfterDarkViewer(r.Context(), user.ID); err != nil {
		log.Printf("[AUTH] Failed to provision After Dark viewer profile for %s: %v", user.ID, err)
	}

	h.sendLoginOrChallenge(w, r, user)
}

func isValidEmail(email string) bool {
	if len(email) > 254 {
		return false
	}
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email
}

func supportsGoogleLogin(provider string) bool {
	provider = strings.ToLower(strings.TrimSpace(provider))
	return provider == "" || provider == "local" || provider == "google"
}

func supportsPasswordLogin(provider string) bool {
	provider = strings.ToLower(strings.TrimSpace(provider))
	return provider == "" || provider == "local" || provider == "google"
}

func isValidUsername(username string) bool {
	if len(username) < 3 || len(username) > 20 {
		return false
	}
	for _, character := range username {
		if !(character >= 'a' && character <= 'z') &&
			!(character >= 'A' && character <= 'Z') &&
			!(character >= '0' && character <= '9') &&
			character != '_' {
			return false
		}
	}
	return true
}

func socialUsername(name string) string {
	var base strings.Builder
	for _, character := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case character >= 'a' && character <= 'z', character >= '0' && character <= '9':
			base.WriteRune(character)
		case character == ' ' || character == '-' || character == '_':
			if base.Len() > 0 && base.Len() < 7 && !strings.HasSuffix(base.String(), "_") {
				base.WriteByte('_')
			}
		}
		if base.Len() >= 7 {
			break
		}
	}
	namePart := strings.Trim(base.String(), "_")
	if namePart == "" {
		namePart = "user"
	}
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	return namePart + "_" + suffix
}

var appleJWKS *keyfunc.JWKS

// Initialize this once when the server starts
func InitAppleKeys() error {
	jwks, err := keyfunc.Get("https://appleid.apple.com/auth/keys", keyfunc.Options{
		RefreshInterval: time.Hour * 24, // Refresh keys daily
	})
	if err != nil {
		return err
	}
	appleJWKS = jwks
	return nil
}

// AppleSignIn verifies an Apple ID token using Apple's public keys
func (h *AuthHandler) AppleSignIn(w http.ResponseWriter, r *http.Request) {
	var req OAuthRequest
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, localized(r.Context(), "ErrInvalidPayloadShort", "Invalid payload"), http.StatusBadRequest)
		return
	}

	// Lazy load the keys if they haven't been initialized yet
	if appleJWKS == nil {
		if err := InitAppleKeys(); err != nil {
			http.Error(w, localized(r.Context(), "ErrFailedToLoadApplePublicKeys", "Failed to load Apple public keys"), http.StatusInternalServerError)
			return
		}
	}

	// 1. Parse and verify the token signature using Apple's public keys
	token, err := jwt.Parse(req.IDToken, appleJWKS.Keyfunc)
	if err != nil || !token.Valid {
		http.Error(w, localized(r.Context(), "ErrInvalidAppleTokenSignature", "Invalid Apple token signature"), http.StatusUnauthorized)
		return
	}

	// 2. Extract the claims
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		http.Error(w, localized(r.Context(), "ErrInvalidTokenClaims", "Invalid token claims"), http.StatusUnauthorized)
		return
	}

	// 3. Verify the Audience (Ensures the token was issued for YOUR app)
	appClientID := os.Getenv("APPLE_CLIENT_ID")
	aud, _ := claims["aud"].(string)
	if aud != appClientID {
		http.Error(w, localized(r.Context(), "ErrAppleTokenVerificationFailedInvalidAudience", "Apple token verification failed: Invalid Audience"), http.StatusUnauthorized)
		return
	}

	// 4. Extract Email (Apple private relay emails will also show up here)
	email, _ := claims["email"].(string)
	if email == "" {
		http.Error(w, localized(r.Context(), "ErrEmailNotProvidedByApple", "Email not provided by Apple"), http.StatusBadRequest)
		return
	}

	// Apple only sends the user's real name on the very first login.
	// For subsequent logins, we default to their email prefix.
	name := strings.Split(email, "@")[0]

	h.processSocialLogin(w, r, email, name, "apple")
}

// processSocialLogin handles the DB logic for both Google and Apple
func (h *AuthHandler) processSocialLogin(w http.ResponseWriter, r *http.Request, email, name, provider string) {
	w.Header().Set("Content-Type", "application/json")
	email = strings.ToLower(strings.TrimSpace(email))

	user, err := h.Repo.GetUserByEmailContext(r.Context(), email)

	if errors.Is(err, sql.ErrNoRows) {
		// User doesn't exist, create a new one
		disposable, ruleErr := h.isDisposableEmail(r.Context(), email)
		if ruleErr != nil {
			log.Printf("[AUTH] Could not check disposable-email rule: %v", ruleErr)
			http.Error(w, localized(r.Context(), "ErrRegistrationIsTemporarilyUnavailable2", "Registration is temporarily unavailable"), http.StatusServiceUnavailable)
			return
		}
		if disposable {
			http.Error(w, localized(r.Context(), "ErrDisposableEmailProvidersAreNotSupported2", "Disposable email providers are not supported"), http.StatusUnprocessableEntity)
			return
		}
		user = &models.User{
			Email:    email,
			Username: name,
			Role:     "client",
			Status:   "onboarding",
			Password: "oauth_managed_account", // Cannot be logged into via standard login
			Provider: provider,
		}

		if err := h.Repo.CreateUser(user); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedCreateAccount", "Failed to create account")})
			return
		}

		detachedCtx := context.WithoutCancel(r.Context())
		go h.Events.ProcessEvent(detachedCtx, services.AppEvent{
			RecipientID:   user.ID,
			EmailTemplate: "welcome_email",
		})
	} else if err != nil {
		log.Printf("[AUTH] %s account lookup failed: %v", provider, err)
		http.Error(w, localized(r.Context(), "MsgCouldNotCompleteSignIn", "Could not complete sign-in"), http.StatusInternalServerError)
		return
	}

	if err := h.Repo.ProvisionAfterDarkViewer(r.Context(), user.ID); err != nil {
		log.Printf("[AUTH] Failed to provision After Dark viewer profile for %s: %v", user.ID, err)
	}

	h.sendLoginOrChallenge(w, r, user)
}

func (h *AuthHandler) isDisposableEmail(ctx context.Context, email string) (bool, error) {
	enabled, err := h.Repo.IsFirewallRuleActive(ctx, "RUL_2")
	if err != nil || !enabled {
		return false, err
	}
	return isKnownDisposableEmail(email), nil
}

func isKnownDisposableEmail(email string) bool {
	separator := strings.LastIndexByte(email, '@')
	if separator < 0 || separator == len(email)-1 {
		return false
	}
	domain := strings.ToLower(strings.TrimSpace(email[separator+1:]))
	for _, disposableDomain := range []string{
		"10minutemail.com", "guerrillamail.com", "mailinator.com", "tempmail.com",
		"temp-mail.org", "yopmail.com", "sharklasers.com", "dispostable.com",
	} {
		if domain == disposableDomain || strings.HasSuffix(domain, "."+disposableDomain) {
			return true
		}
	}
	return false
}

// ============================================================================
// HELPER METHODS
// ============================================================================

// sendAuthResponse centralizes the JWT generation and JSON response
func (h *AuthHandler) issueSessionToken(r *http.Request, userID, role string, tokenVersion int64) (string, error) {
	sessionID := uuid.NewString()
	expiresAt := time.Now().Add(72 * time.Hour)
	ipAddress := services.ExtractClientIP(r)
	if net.ParseIP(ipAddress) == nil {
		ipAddress = ""
	}
	if err := h.Repo.CreateAuthSession(
		r.Context(), sessionID, userID, tokenVersion, r.UserAgent(),
		ipAddress, expiresAt,
	); err != nil {
		return "", err
	}
	return middlewares.GenerateAuthTokenWithSession(userID, role, tokenVersion, sessionID)
}

func (h *AuthHandler) sendAuthResponse(w http.ResponseWriter, r *http.Request, user *models.User) {
	tokenString, err := h.issueSessionToken(r, user.ID, user.Role, user.TokenVersion)
	if err != nil {
		log.Printf("[AUTH] Failed to create login session for user %s: %v", user.ID, err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrCouldNotGenerateToken", "Could not generate token")})
		return
	}
	if err := h.Repo.RecordSuccessfulLogin(r.Context(), user.ID); err != nil {
		log.Printf("[AUTH] Failed to record successful login for user %s: %v", user.ID, err)
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"token": tokenString,
		"user": map[string]interface{}{
			"id":             user.ID,
			"username":       user.Username,
			"role":           user.Role,
			"status":         user.Status,
			"provider":       user.Provider,
			"email_verified": user.EmailVerified,
		},
	})
}
