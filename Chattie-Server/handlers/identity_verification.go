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
	if h.Storage == nil {
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Private identity document storage is not configured")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 17<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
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
	poseAIConsent := false
	if consentValue := strings.TrimSpace(r.FormValue("gemini_pose_consent")); consentValue != "" {
		parsedConsent, err := strconv.ParseBool(consentValue)
		if err != nil {
			writeIdentityVerificationError(w, http.StatusBadRequest, "Gemini pose assessment consent must be true or false")
			return
		}
		poseAIConsent = parsedConsent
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
		writeIdentityVerificationUploadError(w, userID, err)
		return
	}
	backKey, err := h.Storage.SavePrivateIdentityImage(r.Context(), backFile, backHeader, prefix)
	if err != nil {
		if cleanupErr := h.Storage.DeletePrivateIdentityImage(context.Background(), frontKey); cleanupErr != nil {
			if queueErr := h.Repo.QueueIdentityVerificationMediaCleanup(context.Background(), frontKey); queueErr != nil {
				log.Printf("[KYC] Could not queue incomplete identity image cleanup for user %s: %v (delete error: %v)", userID, queueErr, cleanupErr)
			}
		}
		writeIdentityVerificationUploadError(w, userID, err)
		return
	}

	requestID := uuid.NewString()
	request, err := h.Repo.CreateIdentityVerificationRequest(
		r.Context(), userID, requestID, frontKey, backKey, poseAIConsent,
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

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(request)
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
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"id_front_url": frontURL,
		"id_back_url":  backURL,
		"pose_url":     poseURL,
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
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Gemini pose assessment is not configured")
		return
	}
	if h.Storage == nil {
		writeIdentityVerificationError(w, http.StatusServiceUnavailable, "Private identity document storage is not configured")
		return
	}
	input, err := h.Repo.GetIdentityPoseAnalysisInput(r.Context(), requestID)
	if errors.Is(err, repository.ErrIdentityVerificationNotFound) {
		writeIdentityVerificationError(w, http.StatusNotFound, "Verification request is no longer available")
		return
	}
	if err != nil {
		log.Printf("[KYC ADMIN] Could not load pose assessment input for request %s: %v", requestID, err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not load pose assessment")
		return
	}
	if !input.Consented {
		writeIdentityVerificationError(w, http.StatusForbidden, "This request did not consent to Gemini pose assessment")
		return
	}
	if input.Status != "not_analyzed" && input.Score != nil {
		writeIdentityPoseAssessment(w, input.Status, input.Matched, *input.Score, input.Detected, input.Feedback, input.Model, input.AnalyzedAt, repository.IdentityPoseAutoPassThreshold)
		return
	}

	imageData, mimeType, err := h.Storage.ReadPrivateIdentityImage(r.Context(), input.ImageKey)
	if err != nil {
		log.Printf("[KYC ADMIN] Could not read pose image for request %s: %v", requestID, err)
		writeIdentityVerificationError(w, http.StatusBadGateway, "Could not load the private pose image")
		return
	}
	assessment, err := h.Gemini.AssessIdentityPose(r.Context(), input.Instruction, imageData, mimeType)
	if err != nil {
		log.Printf("[KYC ADMIN] Gemini pose assessment failed for request %s: %v", requestID, err)
		writeIdentityVerificationError(w, http.StatusBadGateway, "Gemini could not assess this pose. You can retry or review it manually.")
		return
	}
	status := "needs_review"
	if assessment.Matched && assessment.Score >= repository.IdentityPoseAutoPassThreshold {
		status = "passed"
	}
	model := h.Gemini.ModelName()
	if err := h.Repo.SaveIdentityPoseAssessment(
		r.Context(), adminID, requestID, status, assessment.Matched,
		assessment.Score, repository.IdentityPoseAutoPassThreshold,
		assessment.DetectedPose, assessment.Feedback, model,
	); errors.Is(err, repository.ErrIdentityVerificationConflict) {
		writeIdentityVerificationError(w, http.StatusConflict, "The pose assessment was already completed or this request changed")
		return
	} else if err != nil {
		log.Printf("[KYC ADMIN] Could not save Gemini pose assessment for request %s: %v", requestID, err)
		writeIdentityVerificationError(w, http.StatusInternalServerError, "Could not save pose assessment")
		return
	}
	writeIdentityPoseAssessment(w, status, assessment.Matched, assessment.Score, assessment.DetectedPose, assessment.Feedback, model, nil, repository.IdentityPoseAutoPassThreshold)
}

func writeIdentityPoseAssessment(
	w http.ResponseWriter,
	status string,
	matched bool,
	score int,
	detected, feedback, model string,
	analyzedAt *time.Time,
	threshold int,
) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":        status,
		"matched":       matched,
		"score":         score,
		"detected_pose": detected,
		"feedback":      feedback,
		"model":         model,
		"analyzed_at":   analyzedAt,
		"threshold":     threshold,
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
		for _, key := range []string{media.FrontKey, media.BackKey, media.PoseImageKey} {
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
	log.Printf("[KYC] Private identity upload failed for user %s: %v", userID, err)
	writeIdentityVerificationError(w, http.StatusBadRequest, "Upload a valid JPEG or PNG image up to 8 MB")
}

func writeIdentityVerificationError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
