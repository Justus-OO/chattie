package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strings"

	"chattie-backend/middlewares"
	"chattie-backend/models"
	"chattie-backend/repository"
	"chattie-backend/services" // REQUIRED for UploadService
)

type OnboardingHandler struct {
	Repo    *repository.Repository
	Email   *EmailHandler           // Injected Smart Email Handler
	Storage *services.UploadService // INJECTED: Required for photo upload
}

// NewOnboardingHandler now accepts the UploadService
func NewOnboardingHandler(repo *repository.Repository, emailHandler *EmailHandler, storage *services.UploadService) *OnboardingHandler {
	return &OnboardingHandler{
		Repo:    repo,
		Email:   emailHandler,
		Storage: storage,
	}
}

// SetupProfile handles Step 2
func (h *OnboardingHandler) SetupProfile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var profile models.UserProfile
	defer r.Body.Close()

	if err := json.NewDecoder(r.Body).Decode(&profile); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrInvalidRequestPayload", "Invalid request payload")})
		return
	}

	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	profile.UserID = userID

	if err := h.Repo.CreateUserProfile(r.Context(), &profile); err != nil {
		log.Printf("[ONBOARDING ERROR] Failed to save profile for user %s: %v", userID, err)
		if errors.Is(err, repository.ErrInvalidOnboardingProfile) {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrAValidDisplayNameAdultDateOfBirthBioAndHeightAreRequire", "A valid display name, adult date of birth, bio, and height are required.")})
			return
		}
		if errors.Is(err, repository.ErrInvalidDiscoveryPreferences) {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrInvalidGender", "Invalid gender")})
			return
		}
		if errors.Is(err, repository.ErrPhoneVerificationRequired) {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Verify your phone number before continuing."})
			return
		}
		if errors.Is(err, repository.ErrPhoneNumberAlreadyInUse) {
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]string{"error": "Phone verification could not be completed. Check the number and try again."})
			return
		}
		if errors.Is(err, repository.ErrImmutableProfileFields) {
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]string{"error": "Phone number, date of birth, and gender cannot be changed after onboarding."})
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"message": localized(r.Context(), "MsgProfileSaved", "Profile saved successfully")})
}

func isValidCountryCode(code string) bool {
	return len(code) == 2 && code != "XX" && code != "T1" &&
		code[0] >= 'A' && code[0] <= 'Z' &&
		code[1] >= 'A' && code[1] <= 'Z'
}

// SetupLocation handles Step 3
func (h *OnboardingHandler) SetupLocation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var loc models.UserLocation
	defer r.Body.Close()

	if err := json.NewDecoder(r.Body).Decode(&loc); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	loc.UserID = userID
	loc.City = strings.TrimSpace(loc.City)
	loc.Country = strings.TrimSpace(loc.Country)
	trustedCountryCode := middlewares.CountryCodeFromContext(r.Context())
	if trustedCountryCode != "" {
		loc.CountryCode = trustedCountryCode
	} else {
		loc.CountryCode = strings.ToUpper(strings.TrimSpace(loc.CountryCode))
		if !isValidCountryCode(loc.CountryCode) {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrAValidTwoLetterCountryCodeIsRequired", "A valid two-letter country code is required.")), http.StatusBadRequest)
			return
		}
	}
	if strings.TrimSpace(loc.City) == "" ||
		math.IsNaN(loc.Latitude) || math.IsInf(loc.Latitude, 0) || loc.Latitude < -90 || loc.Latitude > 90 ||
		math.IsNaN(loc.Longitude) || math.IsInf(loc.Longitude, 0) || loc.Longitude < -180 || loc.Longitude > 180 {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrACityAndValidLocationCoordinatesAreRequired", "A city and valid location coordinates are required.")})
		return
	}

	if err := h.Repo.CreateUserLocation(&loc); err != nil {
		log.Printf("[ONBOARDING ERROR] Failed to save location for user %s: %v", userID, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"message": localized(r.Context(), "MsgLocationSaved", "Location saved successfully")})
}

// SetupPreferences handles Step 4
func (h *OnboardingHandler) SetupPreferences(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var pref models.UserPreference
	defer r.Body.Close()

	if err := json.NewDecoder(r.Body).Decode(&pref); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	pref.UserID = userID

	if err := h.Repo.CreateUserPreference(&pref); err != nil {
		log.Printf("[ONBOARDING ERROR] Failed to save preferences for user %s: %v", userID, err)
		if errors.Is(err, repository.ErrInvalidDiscoveryPreferences) {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrChooseValidDiscoveryPreferencesAndBetween3And7Interests", "Choose valid discovery preferences and between 3 and 7 interests.")})
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"message": localized(r.Context(), "MsgPreferencesSaved", "Preferences saved successfully")})
}

// VerifyOTP handles Step 1.5: Proving identity before saving profile data
func (h *OnboardingHandler) VerifyOTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var payload struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	userID, _ := r.Context().Value(middlewares.UserIDKey).(string)

	// Verify against cache/DB
	isValid, err := h.Repo.ValidateOTP(r.Context(), userID, payload.Code)
	if err != nil || !isValid {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrInvalidOrExpiredVerificationCode7", "Invalid or expired verification code")})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": localized(r.Context(), "MsgIdentityVerified", "Identity verified")})
}

// SetupInitialMedia handles Step 5: Forcing at least one photo upload
func (h *OnboardingHandler) SetupInitialMedia(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if h.Storage == nil {
		http.Error(w, localized(r.Context(), "ErrMediaStorageIsUnavailable2", "Media storage is unavailable"), http.StatusServiceUnavailable)
		return
	}

	// 1. Parse Multipart Form (e.g., 10MB limit)
	const maxImageSize = 10 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxImageSize+(1<<20))
	if err := r.ParseMultipartForm(maxImageSize); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFileTooLargeOrInvalidFormData", "File too large or invalid form data")})
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrImageFileIsRequired2", "Image file is required")})
		return
	}
	defer file.Close()
	if header.Size <= 0 || header.Size > maxImageSize {
		http.Error(w, localized(r.Context(), "ErrImageTooLarge", "Image must be smaller than 10 MB"), http.StatusRequestEntityTooLarge)
		return
	}
	mimeType, err := sniffUploadType(file)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrReadUploadedImage", "Could not read uploaded image"), http.StatusBadRequest)
		return
	}
	if !strings.HasPrefix(mimeType, "image/") {
		http.Error(w, localized(r.Context(), "ErrOnlyImageFilesSupported", "Only image files are supported"), http.StatusUnsupportedMediaType)
		return
	}

	// 2. Stream directly to Backblaze B2 using the injected UploadService
	fileURL, _, err := h.Storage.SaveFile(file, header, "vault")
	if err != nil {
		log.Printf("[ONBOARDING ERROR] Engine failed to save initial file for %s: %v", userID, err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedToUploadImageToStorage", "Failed to upload image to storage")})
		return
	}
	previewURL, err := presignMediaURL(r.Context(), h.Storage, fileURL)
	if err != nil {
		if deleteErr := h.Storage.DeleteFile(fileURL); deleteErr != nil {
			log.Printf("[ONBOARDING CLEANUP] Could not remove media after signing failed for %s: %v", userID, deleteErr)
		}
		http.Error(w, localized(r.Context(), "ErrImageUploadedNotDisplayed", "Image uploaded but could not be displayed"), http.StatusBadGateway)
		return
	}

	// 3. Save the resulting public URL to the DB as the primary photo (true)
	if err := h.Repo.SaveUserMedia(userID, fileURL, true); err != nil {
		if deleteErr := h.Storage.DeleteFile(fileURL); deleteErr != nil {
			log.Printf("[ONBOARDING CLEANUP] Could not remove unreferenced media for %s: %v", userID, deleteErr)
		}
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedToLinkImageToProfile", "Failed to link image to profile")})
		return
	}

	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": localized(r.Context(), "MsgInitialPhotoUploadedSuccessfully", "Initial photo uploaded successfully"),
		"url":     previewURL,
	})
}

// ActivateAccount activates only accounts with complete discovery profiles.
func (h *OnboardingHandler) ActivateAccount(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	consentData := models.ConsentLog{
		UserID:    userID,
		IPAddress: r.RemoteAddr,
		UserAgent: r.UserAgent(),
	}

	missing, err := h.Repo.ActivateUserSecure(r.Context(), userID, consentData)
	if err != nil {
		log.Printf("[ONBOARDING ERROR] Failed to activate account for user %s: %v", userID, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if len(missing) > 0 {
		w.WriteHeader(http.StatusPreconditionFailed)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"error":   localized(r.Context(), "ErrCompleteTheRequiredOnboardingFieldsBeforeActivatingYour", "Complete the required onboarding fields before activating your account."),
			"missing": missing,
		})
		return
	}

	go func(uid string) {
		user, err := h.Repo.GetUserByID(r.Context(), uid)
		if err == nil && user.Email != "" {
			h.Email.SendWelcomeEmail(r.Context(), user.Email, user.Username)
		}
	}(userID)

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": localized(r.Context(), "MsgAccountFullyActivatedSecurely", "Account fully activated securely")})
}
