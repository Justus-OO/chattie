package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"

	"chattie-backend/middlewares"
	"chattie-backend/models"
	"chattie-backend/services"
)

// NSFWCheckResponse represents the JSON response from Sightengine
type NSFWCheckResponse struct {
	Status string `json:"status"`
	Nudity struct {
		Safe   float64 `json:"safe"`
		Sexual float64 `json:"sexual"`
	} `json:"nudity"`
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

var errNSFWModerationUnavailable = errors.New("explicit-content moderation is not configured")

// CheckNSFW sends the image buffer to an external moderation API
func CheckNSFW(fileBytes []byte, filename string) (bool, error) {
	apiUser := strings.TrimSpace(os.Getenv("NSFW_API_USER"))
	apiSecret := strings.TrimSpace(os.Getenv("NSFW_API_SECRET"))
	if apiUser == "" || apiSecret == "" || apiUser == "NSFW_API_USER" || apiSecret == "NSFW_API_SECRET" {
		return false, errNSFWModerationUnavailable
	}

	payload := &bytes.Buffer{}
	writer := multipart.NewWriter(payload)

	part, err := writer.CreateFormFile("media", filename)
	if err != nil {
		return false, err
	}
	if _, err := part.Write(fileBytes); err != nil {
		return false, err
	}

	if err := writer.WriteField("models", "nudity-2.0"); err != nil {
		return false, err
	}
	if err := writer.WriteField("api_user", apiUser); err != nil {
		return false, err
	}
	if err := writer.WriteField("api_secret", apiSecret); err != nil {
		return false, err
	}
	if err := writer.Close(); err != nil {
		return false, err
	}

	req, err := http.NewRequest("POST", "https://api.sightengine.com/1.0/check.json", payload)
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return false, fmt.Errorf("explicit-content moderation returned HTTP %d", resp.StatusCode)
	}

	var result NSFWCheckResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false, err
	}

	if result.Status != "success" {
		return false, fmt.Errorf("API Error: %s", result.Error.Message)
	}

	// If the image is highly sexual/explicit, flag it
	// Sightengine returns confidence scores from 0.0 to 1.0
	if result.Nudity.Sexual > 0.5 {
		return true, nil
	}

	return false, nil
}

type ChatMediaHandler struct {
	Storage *services.UploadService
}

func NewChatMediaHandler(storage *services.UploadService) *ChatMediaHandler {
	return &ChatMediaHandler{Storage: storage}
}

// UploadChatMedia moderates and stores chat media in durable object storage.
func (h *ChatMediaHandler) UploadChatMedia(w http.ResponseWriter, r *http.Request) {
	// 1. Get the user ID from the JWT context
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "ErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}

	// 2. Parse the incoming form data (limit to 10MB)
	r.Body = http.MaxBytesReader(w, r.Body, 11<<20)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, localized(r.Context(), "ErrCouldNotReadImage", "Could not read image file"), http.StatusBadRequest)
		return
	}
	file, handler, err := r.FormFile("image")
	if err != nil {
		file, handler, err = r.FormFile("file")
		if err != nil {
			http.Error(w, localized(r.Context(), "ErrCouldNotReadImage", "Could not read image file"), http.StatusBadRequest)
			return
		}
	}
	defer file.Close()

	// 3. Read the file into memory
	fileBytes, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedProcessImage", "Failed to process image"), http.StatusInternalServerError)
		return
	}

	// Audio notes are not visual media and should not be sent to image moderation.
	if !strings.HasPrefix(strings.ToLower(handler.Header.Get("Content-Type")), "audio/") {
		isNSFW, err := CheckNSFW(fileBytes, handler.Filename)
		if err != nil {
			log.Printf("[MODERATION] Could not inspect chat media for user %s: %v", userID, err)
			http.Error(w, localized(r.Context(), "ErrExplicitModerationUnavailable", "Media could not be uploaded because explicit-content moderation is unavailable"), http.StatusServiceUnavailable)
			return
		}

		if isNSFW {
			ActionLogQueue <- models.ActionLog{
				UserID:     userID,
				ActionType: "NSFW_FLAG",
				IP:         r.RemoteAddr,
				Metadata:   `{"reason": "Explicit image blocked before upload"}`,
			}

			http.Error(w, localized(r.Context(), "ErrExplicitContentGuidelines", "Image violates community guidelines regarding explicit content."), http.StatusUnprocessableEntity)
			return
		}
	}

	if h.Storage == nil {
		http.Error(w, localized(r.Context(), "ErrFailedSaveImage", "Media storage is unavailable"), http.StatusServiceUnavailable)
		return
	}

	// 5. Store approved media in object storage rather than an ephemeral server directory.
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedSaveImage", "Failed to save image"), http.StatusInternalServerError)
		return
	}
	storageURL, _, err := h.Storage.SaveFile(file, handler, "chat")
	if err != nil {
		fmt.Printf("[CHAT MEDIA UPLOAD ERROR] user=%s error=%v\n", userID, err)
		http.Error(w, localized(r.Context(), "ErrFailedWriteImage", "Failed to write image"), http.StatusInternalServerError)
		return
	}

	mediaURL, err := h.Storage.ReadURL(r.Context(), storageURL, 24*time.Hour)
	if err != nil {
		if deleteErr := h.Storage.DeleteFile(storageURL); deleteErr != nil {
			fmt.Printf("[CHAT MEDIA CLEANUP ERROR] user=%s error=%v\n", userID, deleteErr)
		}
		http.Error(w, localized(r.Context(), "ErrFailedWriteImage", "Could not prepare uploaded image"), http.StatusBadGateway)
		return
	}

	ActionLogQueue <- models.ActionLog{
		UserID:     userID,
		ActionType: "CHAT_MEDIA_UPLOAD",
		IP:         r.RemoteAddr,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"media_url":   mediaURL,
		"url":         mediaURL,
		"storage_url": storageURL,
	})
}
