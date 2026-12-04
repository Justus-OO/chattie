package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"chattie-backend/middlewares"
	"chattie-backend/models"
	"chattie-backend/repository"
	"chattie-backend/services"
)

type SettingsHandler struct {
	Repo    *repository.SettingsRepository
	Storage *services.UploadService
	Email   *EmailHandler
	Plaid   *services.PlaidIdentityVerificationService
	Events  *services.EventHandler
	Gemini  *services.GeminiService
}

func NewSettingsHandler(
	repo *repository.SettingsRepository,
	storage *services.UploadService,
	emailHandler *EmailHandler,
	events *services.EventHandler,
	plaid *services.PlaidIdentityVerificationService,
	gemini *services.GeminiService,
) *SettingsHandler {
	return &SettingsHandler{
		Repo:    repo,
		Storage: storage,
		Email:   emailHandler,
		Plaid:   plaid,
		Events:  events,
		Gemini:  gemini,
	}
}

// ============================================================================
// CORE PROFILE & SETTINGS
// ============================================================================

func (h *SettingsHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")

	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		log.Println("CRITICAL 401: user_id missing from request context in GetSettings!")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrUnauthorizedMissingContext", "Unauthorized: Missing context")})
		return
	}

	settings, err := h.Repo.GetSettings(userID)
	if err != nil {
		log.Printf("500 Error in GetSettings for user %s: %v\n", userID, err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedFetchSettings", "Failed to fetch settings")})
		return
	}
	if settings.Avatar, err = presignMediaURL(r.Context(), h.Storage, settings.Avatar); err != nil {
		log.Printf("[SETTINGS] Could not sign profile avatar for user %s: %v", userID, err)
		http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrCouldNotLoadProfileImages", "Could not load profile images")), http.StatusBadGateway)
		return
	}
	if settings.Cover, err = presignMediaURL(r.Context(), h.Storage, settings.Cover); err != nil {
		log.Printf("[SETTINGS] Could not sign profile cover for user %s: %v", userID, err)
		http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrCouldNotLoadProfileImages", "Could not load profile images")), http.StatusBadGateway)
		return
	}
	for i := range settings.Photos {
		if settings.Photos[i], err = presignMediaURL(r.Context(), h.Storage, settings.Photos[i]); err != nil {
			log.Printf("[SETTINGS] Could not sign profile photo for user %s: %v", userID, err)
			http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrCouldNotLoadProfileImages", "Could not load profile images")), http.StatusBadGateway)
			return
		}
	}

	json.NewEncoder(w).Encode(settings)
}

func (h *SettingsHandler) GetLanguage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrUnauthorizedMissingContext", "Unauthorized: Missing context")})
		return
	}
	language, languageAuto, err := h.Repo.GetLanguage(r.Context(), userID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedFetchLanguage", "Failed to fetch language setting")})
		return
	}
	if !language.Valid {
		json.NewEncoder(w).Encode(map[string]interface{}{"language": nil, "language_auto": languageAuto})
		return
	}
	value := language.String
	json.NewEncoder(w).Encode(map[string]interface{}{"language": value, "language_auto": languageAuto})
}

func (h *SettingsHandler) UpdateLanguage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrUnauthorizedMissingContext", "Unauthorized: Missing context")})
		return
	}
	var payload struct {
		Language string `json:"language"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrInvalidLanguagePayload", "Invalid language payload")})
		return
	}
	if !repository.ValidUserLanguage(payload.Language) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrInvalidLanguage", "Invalid language")})
		return
	}
	if err := h.Repo.UpdateLanguage(r.Context(), userID, payload.Language); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedUpdateLanguage", "Failed to update language setting")})
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"language": payload.Language, "message": localized(r.Context(), "MsgLanguageUpdated", "Language updated successfully")})
}

func (h *SettingsHandler) GetDiscoveryPreferences(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")

	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrUnauthorized", "Unauthorized")), http.StatusUnauthorized)
		return
	}

	preferences, err := h.Repo.GetDiscoveryPreferences(r.Context(), userID)
	if err != nil {
		log.Printf("[SETTINGS] Failed to load discovery preferences for user %s: %v", userID, err)
		http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrFailedLoadDiscoveryPreferences", "Failed to load discovery preferences")), http.StatusInternalServerError)
		return
	}
	if err := json.NewEncoder(w).Encode(preferences); err != nil {
		log.Printf("[SETTINGS] Failed to encode discovery preferences for user %s: %v", userID, err)
	}
}

func (h *SettingsHandler) UpdateDiscoveryPreferences(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrUnauthorized", "Unauthorized")), http.StatusUnauthorized)
		return
	}

	var preferences models.DiscoveryPreferences
	if err := json.NewDecoder(r.Body).Decode(&preferences); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrInvalidDiscoveryPreferences", "Invalid discovery preferences")), http.StatusBadRequest)
		return
	}

	if err := h.Repo.UpdateDiscoveryPreferences(r.Context(), userID, preferences); err != nil {
		if errors.Is(err, repository.ErrInvalidDiscoveryPreferences) {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrInvalidDiscoveryPreferences", "Invalid discovery preferences")), http.StatusBadRequest)
			return
		}
		log.Printf("[SETTINGS] Failed to update discovery preferences for user %s: %v", userID, err)
		http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrFailedUpdateDiscoveryPreferences", "Failed to update discovery preferences")), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(map[string]string{"message": localized(r.Context(), "MsgDiscoveryPreferencesSaved", "Discovery preferences saved")}); err != nil {
		log.Printf("[SETTINGS] Failed to encode discovery-preferences response for user %s: %v", userID, err)
	}
}

func isPresignedMediaURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	query := parsed.Query()
	return query.Has("X-Amz-Signature") || query.Has("X-Amz-Credential")
}

func (h *SettingsHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		log.Println("CRITICAL 401: user_id missing from request context in UpdateSettings!")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrUnauthorizedMissingContext", "Unauthorized: Missing context")})
		return
	}

	var payload models.SettingsPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrInvalidPayload", "Invalid payload")})
		return
	}
	payload.PreserveAvatar = payload.AvatarStorageURL == "" && isPresignedMediaURL(payload.Avatar)
	payload.PreserveCover = payload.CoverStorageURL == "" && isPresignedMediaURL(payload.Cover)
	if payload.Privacy["incognito"] {
		allowed, err := h.Repo.CanUseIncognito(r.Context(), userID)
		if err != nil {
			log.Printf("[SETTINGS] Failed to verify Incognito entitlement for %s: %v", userID, err)
			http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrVerifyPremiumAccess", "Could not verify Premium access")), http.StatusInternalServerError)
			return
		}
		if !allowed {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrPremiumIncognitoRequired", "An active Premium membership is required for Incognito Mode")), http.StatusPaymentRequired)
			return
		}
	}

	if err := h.Repo.UpdateSettings(userID, payload); err != nil {
		log.Printf("500 Error in UpdateSettings for user %s: %v\n", userID, err)
		if errors.Is(err, repository.ErrPhoneNumberLocked) {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, "Phone number cannot be changed in profile settings."), http.StatusConflict)
			return
		}
		if errors.Is(err, repository.ErrInvalidDiscoveryPreferences) {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrInvalidMatchingPreferences", "Invalid matching preferences")), http.StatusBadRequest)
			return
		}
		if errors.Is(err, repository.ErrProfilePhotoMatchReviewRequired) {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, "Profile photo changes require media-vault review and cannot be changed through general settings."), http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedUpdateSettings", "Failed to update settings")})
		return
	}

	ActionLogQueue <- models.ActionLog{
		UserID:     userID,
		ActionType: "PROFILE_UPDATE",
		IP:         r.RemoteAddr,
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": localized(r.Context(), "MsgSettingsSaved", "Settings saved successfully")})
}

func (h *SettingsHandler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var referenceKey string
	if h.Repo != nil {
		_ = h.Repo.DB.QueryRowContext(r.Context(), `
			SELECT COALESCE(profile_photo_reference_key, '')
			FROM user_profiles
			WHERE user_id = $1
		`, userID).Scan(&referenceKey)
	}

	if err := h.Repo.DeleteAccount(userID); err != nil {
		log.Printf("500 Error deleting account for user %s: %v\n", userID, err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedDeleteAccount", "Failed to delete account")})
		return
	}
	if referenceKey != "" && h.Storage != nil {
		if err := h.Storage.DeletePrivateIdentityImage(context.Background(), referenceKey); err != nil {
			if queueErr := h.Repo.QueueIdentityVerificationMediaCleanup(context.Background(), referenceKey); queueErr != nil {
				log.Printf("[PROFILE PHOTO] Could not queue reference deletion for deleted user %s: %v", userID, queueErr)
			}
		}
	}

	ActionLogQueue <- models.ActionLog{
		UserID:     userID,
		ActionType: "ACCOUNT_DELETED",
		IP:         r.RemoteAddr,
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": localized(r.Context(), "MsgAccountTerminated", "Account terminated")})
}

// ============================================================================
// MEDIA VAULT
// ============================================================================

func (h *SettingsHandler) GetMediaVault(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")

	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrUnauthorized", "Unauthorized")})
		return
	}

	media, err := h.Repo.GetUserMedia(userID)
	if err != nil {
		log.Printf("500 Error fetching media vault for user %s: %v\n", userID, err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedFetchMediaVault", "Failed to fetch media vault")})
		return
	}
	for i := range media {
		media[i].URL, err = presignMediaURL(r.Context(), h.Storage, media[i].URL)
		if err != nil {
			log.Printf("[SETTINGS] Could not sign media vault image for user %s: %v", userID, err)
			http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrCouldNotLoadMediaVaultImages", "Could not load media vault images")), http.StatusBadGateway)
			return
		}
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(media)
}

func (h *SettingsHandler) UploadMedia(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrUnauthorized", "Unauthorized")})
		return
	}

	// 1. Limit Memory footprint
	const maxImageSize = 10 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxImageSize+(1<<20))
	err := r.ParseMultipartForm(maxImageSize)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFileTooLargeInvalidForm", "File too large or invalid form")})
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFileRetrieval", "Error retrieving file")})
		return
	}
	defer file.Close()
	if header.Size <= 0 || header.Size > maxImageSize {
		http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrImageTooLarge", "Image must be smaller than 10 MB")), http.StatusRequestEntityTooLarge)
		return
	}
	sniff := make([]byte, 512)
	n, readErr := file.Read(sniff)
	if readErr != nil && readErr != io.EOF {
		http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrReadUploadedImage", "Could not read uploaded image")), http.StatusBadRequest)
		return
	}
	if !strings.HasPrefix(http.DetectContentType(sniff[:n]), "image/") {
		http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrOnlyImageFilesSupported", "Only image files are supported")), http.StatusUnsupportedMediaType)
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrProcessUploadedImage", "Could not process uploaded image")), http.StatusBadRequest)
		return
	}

	// 2. Delegate to your distinct UploadService (Zero local disk I/O if using Backblaze)
	fileURL, _, err := h.Storage.SaveFile(file, header, "vault")
	if err != nil {
		log.Printf("[UPLOAD ERROR] Engine failed to save file: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedSaveFile", "Failed to save file")})
		return
	}

	// 3. Save the resulting public URL to your DB
	media, err := h.Repo.SaveUserMedia(userID, fileURL)
	if err != nil {
		if deleteErr := h.Storage.DeleteFile(fileURL); deleteErr != nil {
			log.Printf("[UPLOAD CLEANUP] Could not remove unreferenced media after database failure: %v", deleteErr)
		}
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedLogFile", "Failed to log file to database")})
		return
	}
	matchInput, err := h.Repo.GetProfilePhotoMatchInput(r.Context(), userID, media.ID)
	if err != nil {
		log.Printf("[PROFILE PHOTO] Could not load uploaded-photo review state for user %s: %v", userID, err)
		if deleteErr := h.Repo.DeleteUserMedia(userID, media.ID); deleteErr != nil {
			log.Printf("[UPLOAD CLEANUP] Could not remove media with unavailable review state: %v", deleteErr)
		}
		if deleteErr := h.Storage.DeleteFile(fileURL); deleteErr != nil {
			log.Printf("[UPLOAD CLEANUP] Could not remove media with unavailable review state from storage: %v", deleteErr)
		}
		http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrCouldNotAssessProfilePhoto", "Could not assess uploaded image")), http.StatusInternalServerError)
		return
	}
	reviewStatus := "approved"
	if matchInput.MatchingEnabled {
		reviewStatus, err = h.assessProfilePhoto(r.Context(), userID, media.ID, false, matchInput)
		if err != nil {
			log.Printf("[PROFILE PHOTO] Could not queue uploaded image for user %s: %v", userID, err)
			http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrCouldNotQueueProfilePhoto", "Could not queue uploaded image for review")), http.StatusInternalServerError)
			return
		}
	}
	media.URL, err = presignMediaURL(r.Context(), h.Storage, media.URL)
	if err != nil {
		log.Printf("[SETTINGS] Uploaded media but could not sign response URL for user %s: %v", userID, err)
		http.Error(w, fmt.Sprintf(`{"error":%q}`, localized(r.Context(), "ErrImageUploadedNotDisplayed", "Image uploaded but could not be displayed")), http.StatusBadGateway)
		return
	}

	ActionLogQueue <- models.ActionLog{
		UserID:     userID,
		ActionType: "MEDIA_UPLOAD",
		IP:         r.RemoteAddr,
	}

	message := "Image uploaded and approved."
	if reviewStatus == "pending" {
		message = "Image uploaded and is awaiting review before it appears on your profile."
	} else if reviewStatus == "rejected" {
		message = "Image uploaded but was not approved for your profile."
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":       message,
		"id":            media.ID,
		"url":           media.URL,
		"storage_url":   fileURL,
		"is_primary":    media.IsPrimary,
		"review_status": reviewStatus,
	})
}

func (h *SettingsHandler) DeleteMedia(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	mediaID := chi.URLParam(r, "media_id")
	if mediaID == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrMediaIdRequired", "Media ID is required")})
		return
	}

	if err := h.Repo.DeleteUserMedia(userID, mediaID); err != nil {
		log.Printf("500 Error deleting media %s for user %s: %v\n", mediaID, userID, err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedDeleteMedia", "Failed to delete media")})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": localized(r.Context(), "MsgMediaDeleted", "Media deleted successfully")})
}

func (h *SettingsHandler) SetPrimaryMedia(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	mediaID := chi.URLParam(r, "media_id")
	if mediaID == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrMediaIdRequired", "Media ID is required")})
		return
	}

	input, err := h.Repo.GetProfilePhotoMatchInput(r.Context(), userID, mediaID)
	if err != nil {
		if errors.Is(err, repository.ErrProfilePhotoMediaNotFound) {
			writeIdentityVerificationError(w, http.StatusNotFound, "Profile photo not found")
			return
		}
		if errors.Is(err, repository.ErrProfilePhotoReferenceUnavailable) {
			writeIdentityVerificationError(w, http.StatusConflict, "Your profile photo matching consent or reference has expired")
			return
		}
		log.Printf("[PROFILE PHOTO] Could not load matching input for user %s: %v", userID, err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not assess profile photo")
		return
	}

	status, err := h.assessProfilePhoto(r.Context(), userID, mediaID, true, input)
	if err != nil {
		log.Printf("[PROFILE PHOTO] Could not assess profile photo for user %s: %v", userID, err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not save profile photo assessment")
		return
	}
	if status == "approved" {
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "Profile photo updated!", "status": "approved"})
		return
	}
	if status == "rejected" {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error":  "This photo was blocked because it appears to show a different person.",
			"status": "rejected",
		})
		return
	}
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"message": "This photo is awaiting admin review.",
		"status":  "pending",
	})
}

func (h *SettingsHandler) assessProfilePhoto(
	ctx context.Context,
	userID, mediaID string,
	makePrimary bool,
	input *repository.ProfilePhotoMatchInput,
) (string, error) {
	if !input.MatchingEnabled {
		if makePrimary {
			if err := h.Repo.SetPrimaryMedia(userID, mediaID); err != nil {
				return "", err
			}
		}
		return "approved", nil
	}

	if err := h.Repo.QueueProfilePhotoReview(ctx, userID, mediaID, makePrimary, "Awaiting comparison with the current primary profile photo"); err != nil {
		return "", err
	}
	if !input.ReferenceAvailable || h.Storage == nil || h.Gemini == nil {
		if err := h.Repo.QueueProfilePhotoReview(ctx, userID, mediaID, makePrimary, "Comparison reference or AI service unavailable; admin review required"); err != nil {
			return "", err
		}
		return "pending", nil
	}
	reference, referenceType, err := h.Storage.ReadProfileImage(ctx, input.ReferenceURL)
	if err != nil {
		log.Printf("[PROFILE PHOTO] Could not read current primary image for user %s: %v", userID, err)
		if queueErr := h.Repo.QueueProfilePhotoReview(ctx, userID, mediaID, makePrimary, "Could not read the comparison image; admin review required"); queueErr != nil {
			return "", queueErr
		}
		return "pending", nil
	}
	candidate, candidateType, err := h.Storage.ReadProfileImage(ctx, input.MediaURL)
	if err != nil {
		log.Printf("[PROFILE PHOTO] Could not read candidate for user %s: %v", userID, err)
		if queueErr := h.Repo.QueueProfilePhotoReview(ctx, userID, mediaID, makePrimary, "Could not read the uploaded image; admin review required"); queueErr != nil {
			return "", queueErr
		}
		return "pending", nil
	}
	assessment, err := h.Gemini.CompareProfilePhoto(ctx, reference, candidate, referenceType, candidateType)
	if err != nil {
		log.Printf("[PROFILE PHOTO] Gemini assessment failed for user %s: %v", userID, err)
		if queueErr := h.Repo.QueueProfilePhotoReview(ctx, userID, mediaID, makePrimary, "AI comparison was unavailable; admin review required"); queueErr != nil {
			return "", queueErr
		}
		return "pending", nil
	}

	decision := "pending"
	if assessment.SamePerson && assessment.Score >= 95 {
		decision = "approved"
	} else if !assessment.SamePerson && assessment.Score <= 20 {
		decision = "rejected"
	}
	matched := assessment.SamePerson
	score := assessment.Score
	reason := fmt.Sprintf("Gemini visual comparison; model estimate %d/100", assessment.Score)
	if err := h.Repo.RecordProfilePhotoAssessment(
		ctx, userID, mediaID, input.ReferenceKey, input.ReferenceURL,
		decision, makePrimary, &matched, &score, assessment.Feedback, reason,
	); err != nil {
		if errors.Is(err, repository.ErrProfilePhotoReferenceUnavailable) {
			if queueErr := h.Repo.QueueProfilePhotoReview(ctx, userID, mediaID, makePrimary, "The primary comparison image changed during assessment; admin review required"); queueErr != nil {
				return "", queueErr
			}
			return "pending", nil
		}
		return "", err
	}
	return decision, nil
}

func (h *SettingsHandler) WithdrawProfilePhotoMatching(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	key, err := h.Repo.WithdrawProfilePhotoMatching(r.Context(), userID)
	if err != nil {
		log.Printf("[PROFILE PHOTO] Could not withdraw matching consent for user %s: %v", userID, err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not withdraw profile photo matching")
		return
	}
	if key != "" && h.Storage != nil {
		if err := h.Storage.DeletePrivateIdentityImage(r.Context(), key); err != nil {
			if queueErr := h.Repo.QueueIdentityVerificationMediaCleanup(context.Background(), key); queueErr != nil {
				log.Printf("[PROFILE PHOTO] Could not queue withdrawn reference deletion for user %s: %v", userID, queueErr)
			}
		}
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"message": "Profile photo matching was withdrawn.",
		"enabled": "false",
	})
}

// ============================================================================
// MODAL ACTIONS (DATA, VERIFICATION, SESSIONS, BLOCKS)
// ============================================================================

func (h *SettingsHandler) RequestDataDownload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	jobID, err := h.Repo.EnqueueUserDataExport(r.Context(), userID)
	if err != nil {
		log.Printf("[DATA EXPORT] Failed to queue dossier for user %s: %v", userID, err)
		http.Error(w, localized(r.Context(), "ErrFailedToQueueExportJob", "Failed to queue data export"), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{
		"message": localized(r.Context(), "MsgDataExportPreparing", "Your data dossier is queued and will be emailed shortly."),
		"job_id":  jobID,
	})
}

func (h *SettingsHandler) TerminateOtherSessions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	currentID, _ := r.Context().Value(middlewares.SessionIDKey).(string)
	ipAddress := services.ExtractClientIP(r)
	if net.ParseIP(ipAddress) == nil {
		ipAddress = ""
	}
	version, sessionID, err := h.Repo.TerminateOtherAuthSessions(
		r.Context(), userID, currentID, r.UserAgent(), ipAddress,
	)
	if err != nil {
		log.Printf("[SETTINGS] Failed to terminate other sessions for %s: %v", userID, err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedTerminateSessions", "Failed to terminate sessions")})
		return
	}
	role, _ := r.Context().Value(middlewares.RoleKey).(string)
	if role == "" {
		role = "client"
	}
	token, err := middlewares.GenerateAuthTokenWithSession(userID, role, version, sessionID)
	if err != nil {
		log.Printf("[SETTINGS] Failed to refresh current session for %s: %v", userID, err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrRefreshCurrentSession", "Failed to refresh current session")})
		return
	}

	detachedCtx := context.WithoutCancel(r.Context())
	go h.Events.ProcessEvent(detachedCtx, services.AppEvent{
		RecipientID: userID,
		WSEventType: "SYSTEM_ALERT",
		WSPayload: map[string]string{
			"title":   localized(r.Context(), "TitleSecurityUpdate", "Security Update"),
			"message": localized(r.Context(), "MsgDevicesLoggedOutSecurely", "All other devices have been securely logged out."),
			"type":    "info",
		},
	})

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"message": localized(r.Context(), "MsgOtherDevicesLoggedOut", "All other devices have been logged out."),
		"token":   token,
	})
}

func (h *SettingsHandler) GetActiveSessions(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "ErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}
	currentID, _ := r.Context().Value(middlewares.SessionIDKey).(string)
	sessions, err := h.Repo.ListAuthSessions(r.Context(), userID, currentID)
	if err != nil {
		log.Printf("[SETTINGS] Failed to list sessions for %s: %v", userID, err)
		http.Error(w, localized(r.Context(), "ErrLoadActiveSessions", "Could not load active sessions"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(sessions)
}

func (h *SettingsHandler) RevokeActiveSession(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "ErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}
	sessionID := chi.URLParam(r, "sessionId")
	if sessionID == "" {
		http.Error(w, localized(r.Context(), "ErrSessionIDRequired", "Session ID is required"), http.StatusBadRequest)
		return
	}
	currentID, _ := r.Context().Value(middlewares.SessionIDKey).(string)
	if sessionID == currentID {
		http.Error(w, localized(r.Context(), "ErrUseSignOutForCurrentSession", "Use sign out to end the current session"), http.StatusBadRequest)
		return
	}
	revoked, err := h.Repo.RevokeAuthSession(r.Context(), userID, sessionID)
	if err != nil {
		log.Printf("[SETTINGS] Failed to revoke session for %s: %v", userID, err)
		http.Error(w, localized(r.Context(), "ErrRevokeSession", "Could not revoke session"), http.StatusInternalServerError)
		return
	}
	if !revoked {
		http.Error(w, localized(r.Context(), "ErrSessionNotFoundOrRevoked", "Session was not found or is already revoked"), http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *SettingsHandler) GetBlockedUsers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	users, err := h.Repo.GetBlockedUsers(userID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedFetchBlockedUsers", "Failed to fetch blocked users")})
		return
	}
	json.NewEncoder(w).Encode(users)
}

func (h *SettingsHandler) UnblockUser(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	blockedID := chi.URLParam(r, "id")
	if err := h.Repo.UnblockUser(userID, blockedID); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": localized(r.Context(), "ErrFailedUnblockUser", "Failed to unblock user")})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": localized(r.Context(), "MsgUserUnblocked", "User unblocked")})
}
