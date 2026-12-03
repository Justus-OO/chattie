package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"chattie-backend/middlewares"
	"chattie-backend/repository"
	"chattie-backend/services"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *SettingsHandler) StartIdentityVerification(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if _, err := uuid.Parse(userID); err != nil {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if !h.Storage.PrivateIdentityStorageConfigured() {
		log.Printf("[KYC] upload failed stage=configuration cause=private bucket is not configured as private")
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Private identity document storage is not configured")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 17<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		log.Printf("[KYC] upload failed stage=multipart_parse user=%s cause=%v", userID, err)
		writeIdentityVerificationError(w, http.StatusBadRequest, "Upload valid identity document images up to 8 MB each")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if strings.TrimSpace(r.FormValue("verification_consent")) != "true" {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Identity verification consent is required")
		return
	}
	verificationAIConsent := false
	if consentValue := strings.TrimSpace(r.FormValue("gemini_identity_consent")); consentValue != "" {
		parsedConsent, err := strconv.ParseBool(consentValue)
		if err != nil {
			writeIdentityVerificationError(w, http.StatusBadRequest, "Gemini identity assessment consent must be true or false")
			return
		}
		verificationAIConsent = parsedConsent
	}
	profilePhotoMatchingConsent := false
	if consentValue := strings.TrimSpace(r.FormValue("profile_photo_matching_consent")); consentValue != "" {
		parsedConsent, err := strconv.ParseBool(consentValue)
		if err != nil {
			writeIdentityVerificationError(w, http.StatusBadRequest, "Profile photo matching consent must be true or false")
			return
		}
		profilePhotoMatchingConsent = parsedConsent
	}

	frontFile, frontHeader, err := r.FormFile("id_front")
	if err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Upload the front of your identity document")
		return
	}
	defer frontFile.Close()
	backFile, backHeader, err := r.FormFile("id_back")
	if err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Upload the back of your identity document")
		return
	}
	defer backFile.Close()

	prefix := "identity-verification/" + userID
	frontKey, err := h.Storage.SavePrivateIdentityImage(r.Context(), frontFile, frontHeader, prefix)
	if err != nil {
		writeIdentityVerificationUploadErrorForField(w, userID, "id_front", err)
		return
	}
	backKey, err := h.Storage.SavePrivateIdentityImage(r.Context(), backFile, backHeader, prefix)
	if err != nil {
		if cleanupErr := h.Storage.DeletePrivateIdentityImage(context.Background(), frontKey); cleanupErr != nil {
			if queueErr := h.Repo.QueueIdentityVerificationMediaCleanup(context.Background(), frontKey); queueErr != nil {
				log.Printf("[KYC] Could not queue incomplete identity image cleanup for user %s: %v (delete error: %v)", userID, queueErr, cleanupErr)
			}
		}
		writeIdentityVerificationUploadErrorForField(w, userID, "id_back", err)
		return
	}

	requestID := uuid.NewString()
	request, err := h.Repo.CreateIdentityVerificationRequest(
		r.Context(), userID, requestID, frontKey, backKey, verificationAIConsent, profilePhotoMatchingConsent,
	)
	if err != nil {
		for _, key := range []string{frontKey, backKey} {
			if cleanupErr := h.Storage.DeletePrivateIdentityImage(context.Background(), key); cleanupErr != nil {
				if queueErr := h.Repo.QueueIdentityVerificationMediaCleanup(context.Background(), key); queueErr != nil {
					log.Printf("[KYC] Could not queue rejected identity image cleanup for user %s: %v (delete error: %v)", userID, queueErr, cleanupErr)
				}
			}
		}
		switch {
		case errors.Is(err, repository.ErrIdentityVerificationAlreadyVerified):
			writeIdentityVerificationError(w, http.StatusConflict, "Your identity is already verified")
		case errors.Is(err, repository.ErrIdentityVerificationOpenRequest):
			writeIdentityVerificationError(w, http.StatusConflict, "You already have an identity verification request in progress")
		case errors.Is(err, repository.ErrIdentityVerificationRateLimited):
			writeIdentityVerificationError(w, http.StatusTooManyRequests, "You have reached the identity verification attempt limit")
		case errors.Is(err, repository.ErrIdentityVerificationPoseUnavailable):
			writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Identity verification is temporarily unavailable")
		default:
			log.Printf("[KYC] Could not create identity verification request for user %s: %v", userID, err)
			writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not start identity verification")
		}
		return
	}

	if err := signIdentityPoseReference(r.Context(), h.Storage, request); err != nil {
		log.Printf("[KYC] Could not sign pose reference for request %s: %v", request.ID, err)
		writeIdentityVerificationError(w, http.StatusBadGateway, "Could not load the verification pose. Your request is saved; retry loading verification status.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(request)
}

func signIdentityPoseReference(ctx context.Context, storage *services.UploadService, request *repository.IdentityVerificationRequest) error {
	if request == nil || request.PoseReferenceKey == "" {
		return nil
	}
	if storage == nil {
		return errors.New("private identity document storage is not configured")
	}
	url, err := storage.PresignPrivateIdentityImage(ctx, request.PoseReferenceKey, 5*time.Minute)
	if err != nil {
		return err
	}
	request.PoseReferenceURL = url
	return nil
}

func (h *SettingsHandler) SubmitIdentityVerificationPose(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if _, err := uuid.Parse(userID); err != nil {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	requestID := chi.URLParam(r, "requestID")
	if _, err := uuid.Parse(requestID); err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Invalid verification request")
		return
	}
	if h.Storage == nil {
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Private identity document storage is not configured")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, (8<<20)+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Upload a valid pose photo up to 8 MB")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("pose_image")
	if err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Capture and upload the requested pose")
		return
	}
	defer file.Close()

	key, err := h.Storage.SavePrivateIdentityImage(r.Context(), file, header, "identity-verification/"+userID)
	if err != nil {
		writeIdentityVerificationUploadError(w, userID, err)
		return
	}
	if err := h.Repo.SubmitIdentityVerificationPose(r.Context(), userID, requestID, key); err != nil {
		if cleanupErr := h.Storage.DeletePrivateIdentityImage(context.Background(), key); cleanupErr != nil {
			if queueErr := h.Repo.QueueIdentityVerificationMediaCleanup(context.Background(), key); queueErr != nil {
				log.Printf("[KYC] Could not queue unsubmitted pose image cleanup for user %s: %v (delete error: %v)", userID, queueErr, cleanupErr)
			}
		}
		switch {
		case errors.Is(err, repository.ErrIdentityVerificationConflict):
			writeIdentityVerificationError(w, http.StatusConflict, "This verification request expired or is no longer available")
		default:
			log.Printf("[KYC] Could not submit identity pose for user %s: %v", userID, err)
			writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not submit the verification photo")
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{"id": requestID, "status": "pending_review"})
}

func (h *SettingsHandler) GetLatestIdentityVerification(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if _, err := uuid.Parse(userID); err != nil {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	request, err := h.Repo.GetLatestIdentityVerificationRequest(r.Context(), userID)
	if err != nil {
		log.Printf("[KYC] Could not load identity verification status for user %s: %v", userID, err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not load verification status")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	if request == nil {
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "none"})
		return
	}
	if err := signIdentityPoseReference(r.Context(), h.Storage, request); err != nil {
		log.Printf("[KYC] Could not sign pose reference for request %s: %v", request.ID, err)
		writeIdentityVerificationError(w, http.StatusBadGateway, "Could not load the verification pose")
		return
	}
	_ = json.NewEncoder(w).Encode(request)
}

func (h *SettingsHandler) GetIdentityVerificationStatus(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if _, err := uuid.Parse(userID); err != nil {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	requestID := chi.URLParam(r, "requestID")
	if _, err := uuid.Parse(requestID); err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Invalid verification request")
		return
	}
	request, err := h.Repo.GetIdentityVerificationStatus(r.Context(), userID, requestID)
	if errors.Is(err, repository.ErrIdentityVerificationNotFound) {
		writeIdentityVerificationError(w, http.StatusNotFound, "Verification request not found")
		return
	}
	if err != nil {
		log.Printf("[KYC] Could not load identity verification status for user %s: %v", userID, err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not load verification status")
		return
	}
	if err := signIdentityPoseReference(r.Context(), h.Storage, request); err != nil {
		log.Printf("[KYC] Could not sign pose reference for request %s: %v", request.ID, err)
		writeIdentityVerificationError(w, http.StatusBadGateway, "Could not load the verification pose")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = json.NewEncoder(w).Encode(request)
}

func (h *AdminHandler) ListIdentityVerificationQueue(w http.ResponseWriter, r *http.Request) {
	items, err := h.Repo.ListIdentityVerificationQueue(r.Context(), 100)
	if err != nil {
		log.Printf("[KYC ADMIN] Could not load identity verification queue: %v", err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not load verification queue")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = json.NewEncoder(w).Encode(items)
}

func (h *AdminHandler) ListIdentityVerificationPoses(w http.ResponseWriter, r *http.Request) {
	if h.Storage == nil {
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Private identity document storage is not configured")
		return
	}
	poses, err := h.Repo.ListIdentityVerificationPoses(r.Context())
	if err != nil {
		log.Printf("[KYC ADMIN] Could not load pose references: %v", err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not load verification poses")
		return
	}
	for i := range poses {
		if !poses[i].HasReferenceImage {
			continue
		}
		url, err := h.Storage.PresignPrivateIdentityImage(r.Context(), poses[i].ReferenceImageKey, 5*time.Minute)
		if err != nil {
			log.Printf("[KYC ADMIN] Could not sign pose reference %s: %v", poses[i].Code, err)
			writeIdentityVerificationError(w, http.StatusBadGateway, "Could not load verification pose images")
			return
		}
		poses[i].ReferenceImageURL = url
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = json.NewEncoder(w).Encode(poses)
}

func (h *AdminHandler) UploadIdentityVerificationPoseReference(w http.ResponseWriter, r *http.Request) {
	adminID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || adminID == "" {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	code := strings.TrimSpace(chi.URLParam(r, "code"))
	if code == "" || len(code) > 50 {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Invalid verification pose")
		return
	}
	if h.Storage == nil {
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Private identity document storage is not configured")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, (8<<20)+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Upload a valid JPEG or PNG pose reference up to 8 MB")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("reference_image")
	if err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Upload the pose reference image")
		return
	}
	defer file.Close()

	key, err := h.Storage.SavePrivateIdentityImage(r.Context(), file, header, "identity-verification/poses")
	if err != nil {
		writeIdentityVerificationUploadError(w, "pose-reference", err)
		return
	}
	previousKey, err := h.Repo.UpdateIdentityVerificationPoseReference(r.Context(), adminID, code, key)
	if err != nil {
		if cleanupErr := h.Storage.DeletePrivateIdentityImage(context.Background(), key); cleanupErr != nil {
			if queueErr := h.Repo.QueueIdentityVerificationMediaCleanup(context.Background(), key); queueErr != nil {
				log.Printf("[KYC ADMIN] Could not queue unreferenced pose image cleanup: %v (delete error: %v)", queueErr, cleanupErr)
			}
		}
		if errors.Is(err, repository.ErrIdentityVerificationPoseUnavailable) {
			writeIdentityVerificationError(w, http.StatusNotFound, "Verification pose not found")
			return
		}
		log.Printf("[KYC ADMIN] Could not save pose reference for %s: %v", code, err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not save pose reference")
		return
	}
	if previousKey != "" && previousKey != key {
		if err := h.Storage.DeletePrivateIdentityImage(r.Context(), previousKey); err != nil {
			if queueErr := h.Repo.QueueIdentityVerificationMediaCleanup(context.Background(), previousKey); queueErr != nil {
				log.Printf("[KYC ADMIN] Could not queue replaced pose image cleanup for %s: %v (delete error: %v)", code, queueErr, err)
			}
		}
	}
	url, err := h.Storage.PresignPrivateIdentityImage(r.Context(), key, 5*time.Minute)
	if err != nil {
		log.Printf("[KYC ADMIN] Could not sign newly uploaded pose reference %s: %v", code, err)
		writeIdentityVerificationError(w, http.StatusBadGateway, "Pose reference saved but could not be previewed")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "reference_image_url": url})
}

func (h *AdminHandler) GetIdentityVerificationAISettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.Repo.GetIdentityVerificationAISettings(r.Context())
	if err != nil {
		log.Printf("[KYC ADMIN] Could not load AI settings: %v", err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not load AI review settings")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = json.NewEncoder(w).Encode(settings)
}

func (h *AdminHandler) UpdateIdentityVerificationAISettings(w http.ResponseWriter, r *http.Request) {
	adminID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || adminID == "" {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if _, err := uuid.Parse(adminID); err != nil {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var settings repository.IdentityVerificationAISettings
	if err := json.NewDecoder(r.Body).Decode(&settings); err != nil ||
		settings.AutoApproveThreshold < 80 || settings.AutoApproveThreshold > 100 {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Provide auto_process_enabled and an auto_approve_threshold from 80 to 100")
		return
	}
	if err := h.Repo.UpdateIdentityVerificationAISettings(r.Context(), adminID, settings); err != nil {
		log.Printf("[KYC ADMIN] Could not update AI settings: %v", err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not update AI review settings")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(settings)
}

func (h *AdminHandler) GetIdentityVerificationMedia(w http.ResponseWriter, r *http.Request) {
	requestID := chi.URLParam(r, "requestID")
	if _, err := uuid.Parse(requestID); err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Invalid verification request")
		return
	}
	if h.Storage == nil {
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Private identity document storage is not configured")
		return
	}
	media, err := h.Repo.GetIdentityVerificationMedia(r.Context(), requestID)
	if errors.Is(err, repository.ErrIdentityVerificationNotFound) {
		writeIdentityVerificationError(w, http.StatusNotFound, "Verification media is no longer available")
		return
	}
	if err != nil {
		log.Printf("[KYC ADMIN] Could not load verification media for request %s: %v", requestID, err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not load verification media")
		return
	}
	frontURL, err := h.Storage.PresignPrivateIdentityImage(r.Context(), media.FrontKey, 5*time.Minute)
	if err != nil {
		log.Printf("[KYC ADMIN] Could not sign front ID image for request %s: %v", requestID, err)
		writeIdentityVerificationError(w, http.StatusBadGateway, "Could not load verification media")
		return
	}
	backURL, err := h.Storage.PresignPrivateIdentityImage(r.Context(), media.BackKey, 5*time.Minute)
	if err != nil {
		log.Printf("[KYC ADMIN] Could not sign back ID image for request %s: %v", requestID, err)
		writeIdentityVerificationError(w, http.StatusBadGateway, "Could not load verification media")
		return
	}
	poseURL, err := h.Storage.PresignPrivateIdentityImage(r.Context(), media.PoseImageKey, 5*time.Minute)
	if err != nil {
		log.Printf("[KYC ADMIN] Could not sign pose image for request %s: %v", requestID, err)
		writeIdentityVerificationError(w, http.StatusBadGateway, "Could not load verification media")
		return
	}
	referenceURL := ""
	if media.PoseReferenceKey != "" {
		referenceURL, err = h.Storage.PresignPrivateIdentityImage(r.Context(), media.PoseReferenceKey, 5*time.Minute)
		if err != nil {
			log.Printf("[KYC ADMIN] Could not sign reference pose image for request %s: %v", requestID, err)
			writeIdentityVerificationError(w, http.StatusBadGateway, "Could not load verification media")
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"id_front_url":       frontURL,
		"id_back_url":        backURL,
		"pose_url":           poseURL,
		"pose_reference_url": referenceURL,
	})
}

func (h *AdminHandler) AnalyzeIdentityVerificationPose(w http.ResponseWriter, r *http.Request) {
	adminID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || adminID == "" {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if _, err := uuid.Parse(adminID); err != nil {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	requestID := chi.URLParam(r, "requestID")
	if _, err := uuid.Parse(requestID); err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Invalid verification request")
		return
	}
	if h.Gemini == nil || !h.Gemini.Available() {
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Gemini identity assessment is not configured")
		return
	}
	if h.Storage == nil {
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Private identity document storage is not configured")
		return
	}
	input, err := h.Repo.ClaimIdentityVerificationAIRequest(r.Context(), requestID)
	if errors.Is(err, repository.ErrIdentityVerificationNotFound) {
		writeIdentityVerificationError(w, http.StatusConflict, "This request is already being assessed or is no longer available")
		return
	}
	if err != nil {
		log.Printf("[KYC ADMIN] Could not claim AI assessment for request %s: %v", requestID, err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not start AI assessment")
		return
	}
	if !input.Consented {
		writeIdentityVerificationError(w, http.StatusForbidden, "This request did not consent to Gemini pose assessment")
		return
	}

	readImage := func(key string) ([]byte, string, error) {
		return h.Storage.ReadPrivateIdentityImage(r.Context(), key)
	}
	referenceImage, referenceMIMEType, err := readImage(input.ReferenceImageKey)
	if err != nil {
		log.Printf("[KYC ADMIN] Could not read pose reference for request %s: %v", requestID, err)
		if releaseErr := h.Repo.ReleaseIdentityVerificationAIRequest(context.Background(), requestID); releaseErr != nil {
			log.Printf("[KYC ADMIN] Could not release AI assessment claim for request %s: %v", requestID, releaseErr)
		}
		writeIdentityVerificationError(w, http.StatusBadGateway, "Could not load the stored reference pose")
		return
	}
	poseImage, poseMIMEType, err := readImage(input.PoseImageKey)
	if err != nil {
		log.Printf("[KYC ADMIN] Could not read submitted pose for request %s: %v", requestID, err)
		if releaseErr := h.Repo.ReleaseIdentityVerificationAIRequest(context.Background(), requestID); releaseErr != nil {
			log.Printf("[KYC ADMIN] Could not release AI assessment claim for request %s: %v", requestID, releaseErr)
		}
		writeIdentityVerificationError(w, http.StatusBadGateway, "Could not load the submitted pose photo")
		return
	}
	idFrontImage, idFrontMIMEType, err := readImage(input.IDFrontImageKey)
	if err != nil {
		log.Printf("[KYC ADMIN] Could not read ID front for request %s: %v", requestID, err)
		if releaseErr := h.Repo.ReleaseIdentityVerificationAIRequest(context.Background(), requestID); releaseErr != nil {
			log.Printf("[KYC ADMIN] Could not release AI assessment claim for request %s: %v", requestID, releaseErr)
		}
		writeIdentityVerificationError(w, http.StatusBadGateway, "Could not load the front of the submitted ID")
		return
	}
	assessment, err := h.Gemini.AssessIdentityVerification(
		r.Context(), input.Instruction, referenceImage, poseImage, idFrontImage,
		referenceMIMEType, poseMIMEType, idFrontMIMEType,
	)
	if err != nil {
		log.Printf("[KYC ADMIN] Gemini identity assessment failed for request %s: %v", requestID, err)
		if releaseErr := h.Repo.ReleaseIdentityVerificationAIRequest(context.Background(), requestID); releaseErr != nil {
			log.Printf("[KYC ADMIN] Could not release AI assessment claim for request %s: %v", requestID, releaseErr)
		}
		writeIdentityVerificationError(w, http.StatusBadGateway, "Gemini could not assess these images. You can retry or review them manually.")
		return
	}
	outcome, err := h.Repo.SaveIdentityVerificationAssessment(
		r.Context(), adminID, requestID, h.Gemini.ModelName(),
		repository.IdentityVerificationAssessmentResult{
			PoseMatched: assessment.PoseMatched,
			PoseScore:   assessment.PoseScore,
			FaceMatched: assessment.FaceMatched,
			FaceScore:   assessment.FaceScore,
			Feedback:    assessment.Feedback,
		},
	)
	if errors.Is(err, repository.ErrIdentityVerificationConflict) {
		writeIdentityVerificationError(w, http.StatusConflict, "The request changed while its AI assessment was running")
		return
	}
	if err != nil {
		log.Printf("[KYC ADMIN] Could not save identity assessment for request %s: %v", requestID, err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not save AI assessment")
		return
	}
	status := "needs_review"
	if assessment.PoseMatched && assessment.FaceMatched &&
		assessment.PoseScore >= outcome.Threshold && assessment.FaceScore >= outcome.Threshold {
		status = "eligible"
	}
	if outcome.AutoApproved {
		status = "auto_approved"
		if h.Events != nil {
			go h.Events.ProcessEvent(context.Background(), services.AppEvent{
				RecipientID: outcome.UserID,
				WSEventType: "PROFILE_VERIFIED",
				WSPayload: map[string]string{
					"title":   "Identity verified",
					"message": "Your identity verification was approved after an AI assessment.",
					"type":    "success",
				},
			})
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":        status,
		"pose_matched":  assessment.PoseMatched,
		"pose_score":    assessment.PoseScore,
		"face_matched":  assessment.FaceMatched,
		"face_score":    assessment.FaceScore,
		"feedback":      assessment.Feedback,
		"model":         h.Gemini.ModelName(),
		"threshold":     outcome.Threshold,
		"auto_approved": outcome.AutoApproved,
	})
}

func (h *AdminHandler) ReviewIdentityVerification(w http.ResponseWriter, r *http.Request) {
	adminID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || adminID == "" {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if _, err := uuid.Parse(adminID); err != nil {
		writeIdentityVerificationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	requestID := chi.URLParam(r, "requestID")
	if _, err := uuid.Parse(requestID); err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Invalid verification request")
		return
	}
	var payload struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&payload); err != nil {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Invalid review request")
		return
	}
	payload.Decision = strings.ToLower(strings.TrimSpace(payload.Decision))
	payload.Reason = strings.TrimSpace(payload.Reason)
	if payload.Decision != "approve" && payload.Decision != "reject" {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Decision must be approve or reject")
		return
	}
	if payload.Decision == "reject" && payload.Reason == "" {
		writeIdentityVerificationError(w, http.StatusBadRequest, "A rejection reason is required")
		return
	}
	if len(payload.Reason) > 1000 {
		writeIdentityVerificationError(w, http.StatusBadRequest, "Review reason is too long")
		return
	}
	media, err := h.Repo.ReviewIdentityVerification(r.Context(), adminID, requestID, payload.Decision, payload.Reason)
	switch {
	case errors.Is(err, repository.ErrIdentityVerificationNotFound):
		writeIdentityVerificationError(w, http.StatusNotFound, "Verification request not found")
		return
	case errors.Is(err, repository.ErrIdentityVerificationConflict):
		writeIdentityVerificationError(w, http.StatusConflict, "Verification request is no longer available")
		return
	case err != nil:
		log.Printf("[KYC ADMIN] Could not review verification request %s: %v", requestID, err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not save verification decision")
		return
	}

	if h.Storage != nil {
		deleted := true
		keys := []string{media.FrontKey, media.BackKey}
		if !media.RetainPoseImage {
			keys = append(keys, media.PoseImageKey)
		}
		for _, key := range keys {
			if key == "" {
				continue
			}
			if err := h.Storage.DeletePrivateIdentityImage(r.Context(), key); err != nil {
				log.Printf("[KYC ADMIN] Could not delete reviewed identity image for request %s: %v", requestID, err)
				deleted = false
			}
		}
		if deleted {
			if err := h.Repo.ClearIdentityVerificationMedia(r.Context(), requestID); err != nil {
				log.Printf("[KYC ADMIN] Could not clear reviewed image keys for request %s: %v", requestID, err)
			}
		}
	}
	if h.Events != nil {
		title := "Identity verification update"
		message := "Your identity verification was not approved. Review the note in your settings and try again."
		eventType := "PROFILE_VERIFICATION_REJECTED"
		eventLevel := "warning"
		if payload.Decision == "approve" {
			title = "Identity verified"
			message = "Your identity verification was approved."
			eventType = "PROFILE_VERIFIED"
			eventLevel = "success"
		}
		go h.Events.ProcessEvent(context.Background(), services.AppEvent{
			RecipientID: media.UserID,
			WSEventType: eventType,
			WSPayload: map[string]string{
				"title":   title,
				"message": message,
				"type":    eventLevel,
			},
		})
	}
	status := "rejected"
	if payload.Decision == "approve" {
		status = "approved"
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{"id": requestID, "status": status})
}

func writeIdentityVerificationUploadError(w http.ResponseWriter, userID string, err error) {
	writeIdentityVerificationUploadErrorForField(w, userID, "image", err)
}

func writeIdentityVerificationUploadErrorForField(w http.ResponseWriter, userID, field string, err error) {
	if errors.Is(err, services.ErrPrivateIdentityStorageNotConfigured) {
		log.Printf("[KYC] upload failed stage=configuration field=%s user=%s cause=%v", field, userID, err)
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Identity verification is temporarily unavailable. Please try again later.")
		return
	}
	if errors.Is(err, services.ErrInvalidIdentityImage) {
		log.Printf("[KYC] upload failed stage=validation field=%s user=%s cause=%v", field, userID, err)
		writeIdentityVerificationError(w, http.StatusBadRequest, "Upload a valid JPEG or PNG image up to 8 MB with supported dimensions.")
		return
	}
	if errors.Is(err, services.ErrPrivateIdentityStorageFailure) {
		log.Printf("[KYC] upload failed stage=storage field=%s user=%s cause=%v", field, userID, err)
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Secure image storage is temporarily unavailable. Please try again later.")
		return
	}
	log.Printf("[KYC] upload failed stage=internal field=%s user=%s cause=%v", field, userID, err)
	writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not process the verification image.")
}

func writeIdentityVerificationError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
