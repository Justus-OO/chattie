package handlers

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"

	"chattie-backend/middlewares"
	"chattie-backend/repository"
	"chattie-backend/services"

	"github.com/google/uuid"
)

type OTPHandler struct {
	Repo       *repository.Repository
	WhatsApp   *services.WhatsAppOTPClient
	Email      *EmailHandler
	HashSecret []byte
}

// NewOTPHandler injects the configured phone and email verification services.
func NewOTPHandler(
	repo *repository.Repository,
	email *EmailHandler,
	whatsApp *services.WhatsAppOTPClient,
	hashSecret []byte,
) *OTPHandler {
	return &OTPHandler{
		Repo:       repo,
		Email:      email,
		WhatsApp:   whatsApp,
		HashSecret: hashSecret,
	}
}

type OTPRequestPayload struct {
	Channel string `json:"channel"` // "sms" or "email"
	Target  string `json:"target"`  // phone number or email address
}

// RequestOTP generates a secure 6-digit code and routes it via SMS or Email
func (h *OTPHandler) RequestOTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var payload OTPRequestPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrInvalidRequestPayload", "Invalid request payload")})
		return
	}

	payload.Channel = strings.ToLower(strings.TrimSpace(payload.Channel))
	payload.Target = strings.TrimSpace(payload.Target)

	if payload.Channel != "email" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrChannelMustBeSmsOrEmail", "Use the dedicated phone verification flow for phone codes")})
		return
	}

	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	if payload.Channel == "email" {
		user, err := h.Repo.GetUserByID(r.Context(), userID)
		if err != nil {
			log.Printf("[OTP ERROR] Failed to load email destination for user %s: %v", userID, err)
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrCouldNotLoadAccountEmail", "Could not load account email")})
			return
		}
		payload.Target = strings.TrimSpace(user.Email)
		if payload.Target == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrNoEmailAddressIsSetOnThisAccount", "No email address is set on this account")})
			return
		}
		if h.Email == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrEmailDeliveryIsUnavailable", "Email delivery is unavailable")})
			return
		}
	}

	// 1. Generate Cryptographically Secure 6-Digit OTP
	otpCode, err := generateSecureOTP(6)
	if err != nil {
		log.Printf("[OTP ERROR] Failed to generate code for user %s: %v", userID, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// 2. Save OTP to DB (valid for 10 minutes)
	expiresAt := time.Now().Add(10 * time.Minute)
	if err := h.Repo.SaveOTP(r.Context(), userID, otpCode, expiresAt); err != nil {
		if errors.Is(err, repository.ErrOTPRequestRateLimited) {
			w.WriteHeader(http.StatusTooManyRequests)
			json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrPleaseWait60SecondsBeforeRequestingAnotherCode", "Please wait 60 seconds before requesting another code")})
			return
		}
		log.Printf("[OTP ERROR] Failed to save OTP for user %s: %v", userID, err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedToProcessOTPRequest", "Failed to process OTP request")})
		return
	}

	// 3. Route to the requested channel
	if err := h.Email.SendOTPEmail(r.Context(), payload.Target, otpCode); err != nil {
		log.Printf("[EMAIL DELIVERY ERROR] Failed to send OTP for user %s: %v", userID, err)
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedToQueueEmailDelivery", "Failed to send verification email")})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"message": localized(r.Context(), "MsgVerificationCodeSentSuccessfully", "Verification code sent successfully"),
	})
}

var e164PhonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

func (h *OTPHandler) RequestPhoneOTP(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if _, err := uuid.Parse(userID); err != nil {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if h.WhatsApp == nil || !h.WhatsApp.Configured() {
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Phone verification is temporarily unavailable.")
		return
	}
	if len(h.HashSecret) < 32 {
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Phone verification is temporarily unavailable.")
		return
	}

	var payload struct {
		PhoneNumber string `json:"phone_number"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&payload); err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Enter a valid phone number.")
		return
	}
	phoneNumber := strings.TrimSpace(payload.PhoneNumber)
	if !e164PhonePattern.MatchString(phoneNumber) {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Use an international phone number, for example +254712345678.")
		return
	}

	code, err := generateSecureOTP(6)
	if err != nil {
		log.Printf("[PHONE OTP] Could not generate a verification code for user %s: %v", userID, err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not start phone verification.")
		return
	}
	challengeID := uuid.NewString()
	codeHash := hashPhoneVerificationCode(h.HashSecret, challengeID, code)
	if err := h.Repo.CreatePhoneVerificationChallenge(
		r.Context(), challengeID, userID, phoneNumber, codeHash, time.Now().Add(10*time.Minute),
	); err != nil {
		switch {
		case errors.Is(err, repository.ErrAuthChallengeRateLimited):
			writeIdentityVerificationError(w, http.StatusTooManyRequests, "Too many verification codes requested. Try again later.")
		case errors.Is(err, repository.ErrPhoneNumberAlreadyInUse):
			writeIdentityVerificationError(w, http.StatusConflict, "That phone number could not be verified. Check it and try again.")
		default:
			log.Printf("[PHONE OTP] Could not create a verification challenge for user %s: %v", userID, err)
			writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not start phone verification.")
		}
		return
	}
	if err := h.WhatsApp.SendOTP(r.Context(), phoneNumber, code); err != nil {
		if invalidateErr := h.Repo.InvalidatePhoneVerificationChallenge(r.Context(), challengeID, userID); invalidateErr != nil {
			log.Printf("[PHONE OTP] Could not invalidate undelivered challenge %s: %v", challengeID, invalidateErr)
		}
		log.Printf("[PHONE OTP] WhatsApp delivery failed for user %s: %v", userID, err)
		writeIdentityVerificationError(w, http.StatusBadGateway, "Could not deliver the verification code. Check the number and try again.")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{"challenge_id": challengeID, "message": "Verification code sent."})
}

func (h *OTPHandler) VerifyPhoneOTP(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if _, err := uuid.Parse(userID); err != nil {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var payload struct {
		ChallengeID string `json:"challenge_id"`
		Code        string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&payload); err != nil ||
		len(payload.Code) != 6 {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Enter the six-digit verification code.")
		return
	}
	if _, err := uuid.Parse(payload.ChallengeID); err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Enter the six-digit verification code.")
		return
	}
	if len(h.HashSecret) < 32 {
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Phone verification is temporarily unavailable.")
		return
	}
	phoneNumber, err := h.Repo.VerifyPhoneVerificationChallenge(
		r.Context(), payload.ChallengeID, userID, hashPhoneVerificationCode(h.HashSecret, payload.ChallengeID, payload.Code),
	)
	if err != nil {
		if !errors.Is(err, repository.ErrPhoneVerificationInvalid) {
			log.Printf("[PHONE OTP] Could not verify challenge for user %s: %v", userID, err)
			writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not verify the phone number.")
			return
		}
		writeIdentityVerificationError(w, http.StatusUnauthorized, "The verification code is invalid or expired.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"phone_number": phoneNumber, "verified": true})
}

func hashPhoneVerificationCode(secret []byte, challengeID, code string) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte("phone-verification:" + challengeID + ":" + code))
	return hex.EncodeToString(mac.Sum(nil))
}

// generateSecureOTP uses crypto/rand to prevent predictable token generation
func generateSecureOTP(length int) (string, error) {
	const chars = "0123456789"
	result := make([]byte, length)
	for i := range result {
		num, err := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		if err != nil {
			return "", err
		}
		result[i] = chars[num.Int64()]
	}
	return string(result), nil
}
