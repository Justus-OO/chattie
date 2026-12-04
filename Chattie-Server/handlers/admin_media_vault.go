package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"chattie-backend/middlewares"
	"chattie-backend/repository"
	"chattie-backend/services"

	"github.com/go-chi/chi/v5"
)

type AdminMediaHandler struct {
	Repo    *repository.Repository
	Storage *services.UploadService
}

func (h *AdminMediaHandler) GetProfilePhotoReviews(w http.ResponseWriter, r *http.Request) {
	limit := 30
	offset := 0
	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 100 {
			sendAdminError(w, http.StatusBadRequest, "Limit must be between 1 and 100")
			return
		}
		limit = parsed
	}
	if value := r.URL.Query().Get("offset"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			sendAdminError(w, http.StatusBadRequest, "Offset must be zero or greater")
			return
		}
		offset = parsed
	}
	reviews, err := h.Repo.GetPendingProfilePhotoReviews(r.Context(), limit, offset)
	if err != nil {
		log.Printf("[ADMIN PROFILE PHOTO] Could not load review queue: %v", err)
		sendAdminError(w, http.StatusInternalServerError, localized(r.Context(), "ErrFailedLoadProfilePhotoReviews", "Failed to load profile photo reviews"))
		return
	}
	for i := range reviews {
		reviews[i].URL, err = presignMediaURL(r.Context(), h.Storage, reviews[i].URL)
		if err != nil {
			sendAdminError(w, http.StatusBadGateway, localized(r.Context(), "ErrCouldNotLoadProfileImages", "Could not load profile images"))
			return
		}
		if reviews[i].PrimaryURL != "" {
			reviews[i].PrimaryURL, err = presignMediaURL(r.Context(), h.Storage, reviews[i].PrimaryURL)
			if err != nil {
				sendAdminError(w, http.StatusBadGateway, localized(r.Context(), "ErrCouldNotLoadProfileImages", "Could not load profile images"))
				return
			}
		}
	}
	sendAdminJSON(w, http.StatusOK, reviews)
}

func (h *AdminMediaHandler) ReviewProfilePhoto(w http.ResponseWriter, r *http.Request) {
	adminID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || adminID == "" {
		sendAdminError(w, http.StatusUnauthorized, localized(r.Context(), "ErrUnauthorized", "Unauthorized"))
		return
	}
	var request struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&request); err != nil {
		sendAdminError(w, http.StatusBadRequest, localized(r.Context(), "ErrInvalidRequestBody", "Invalid request body"))
		return
	}
	request.Decision = strings.ToLower(strings.TrimSpace(request.Decision))
	if err := h.Repo.ReviewProfilePhoto(r.Context(), adminID, chi.URLParam(r, "reviewId"), request.Decision, request.Reason); err != nil {
		if err == repository.ErrProfilePhotoReviewNotFound {
			sendAdminError(w, http.StatusNotFound, "Pending profile photo review not found")
			return
		}
		sendAdminError(w, http.StatusInternalServerError, localized(r.Context(), "ErrCouldNotReviewProfilePhoto", "Could not save profile photo review"))
		return
	}
	sendAdminJSON(w, http.StatusOK, map[string]string{"status": "success"})
}

func NewAdminMediaHandler(repo *repository.Repository, storage *services.UploadService) *AdminMediaHandler {
	return &AdminMediaHandler{Repo: repo, Storage: storage}
}

// GetVaults handles GET /api/admin/media/vaults
func (h *AdminMediaHandler) GetVaults(w http.ResponseWriter, r *http.Request) {
	vaults, err := h.Repo.GetAdminPersonaVaults(r.Context())
	if err != nil {
		sendAdminError(w, http.StatusInternalServerError, localized(r.Context(), "ErrFailedLoadPersonaVaults", "Failed to load persona vaults"))
		return
	}
	for i := range vaults {
		if vaults[i].PrimaryImage == "" {
			continue
		}
		vaults[i].PrimaryImage, err = presignMediaURL(r.Context(), h.Storage, vaults[i].PrimaryImage)
		if err != nil {
			sendAdminError(w, http.StatusBadGateway, localized(r.Context(), "ErrCouldNotLoadProfileImages", "Could not load vault images"))
			return
		}
	}
	sendAdminJSON(w, http.StatusOK, vaults)
}

// GetVaultGallery handles GET /api/admin/media/vaults/{id}/gallery
func (h *AdminMediaHandler) GetVaultGallery(w http.ResponseWriter, r *http.Request) {
	personaID := chi.URLParam(r, "id")
	items, err := h.Repo.GetVaultGallery(r.Context(), personaID)
	if err != nil {
		sendAdminError(w, http.StatusInternalServerError, localized(r.Context(), "ErrFailedLoadVaultGallery", "Failed to load vault gallery"))
		return
	}
	for i := range items {
		if items[i].URL == "" {
			continue
		}
		items[i].URL, err = presignMediaURL(r.Context(), h.Storage, items[i].URL)
		if err != nil {
			sendAdminError(w, http.StatusBadGateway, localized(r.Context(), "ErrCouldNotLoadProfileImages", "Could not load vault images"))
			return
		}
	}
	sendAdminJSON(w, http.StatusOK, items)
}

// SetPrimary handles PATCH /api/admin/media/vaults/{id}/primary/{mediaId}
func (h *AdminMediaHandler) SetPrimary(w http.ResponseWriter, r *http.Request) {
	personaID := chi.URLParam(r, "id")
	mediaID := chi.URLParam(r, "mediaId")

	if err := h.Repo.SetPrimaryVaultImage(r.Context(), personaID, mediaID); err != nil {
		sendAdminError(w, http.StatusInternalServerError, localized(r.Context(), "ErrFailedSetPrimaryAsset", "Failed to set primary asset"))
		return
	}
	_ = h.Repo.LogMediaAudit(r.Context(), "SET_PRIMARY", personaID, "ROOT_ADMIN", mediaID)
	sendAdminJSON(w, http.StatusOK, map[string]string{"message": localized(r.Context(), "MsgPrimaryUpdated", "Primary updated successfully")})
}

// DeleteMedia handles DELETE /api/admin/media/assets/{mediaId}
func (h *AdminMediaHandler) DeleteMedia(w http.ResponseWriter, r *http.Request) {
	mediaID := chi.URLParam(r, "mediaId")
	if err := h.Repo.DeleteVaultMedia(r.Context(), mediaID); err != nil {
		sendAdminError(w, http.StatusInternalServerError, localized(r.Context(), "ErrFailedDeleteAsset", "Failed to delete asset"))
		return
	}
	_ = h.Repo.LogMediaAudit(r.Context(), "DELETE_MEDIA", "", "ROOT_ADMIN", mediaID)
	sendAdminJSON(w, http.StatusOK, map[string]string{"message": localized(r.Context(), "MsgAssetDeleted", "Asset deleted successfully")})
}

// GetAuditLogs handles GET /api/admin/media/audit-logs
func (h *AdminMediaHandler) GetAuditLogs(w http.ResponseWriter, r *http.Request) {
	logs, err := h.Repo.GetMediaAuditLogs(r.Context())
	if err != nil {
		sendAdminError(w, http.StatusInternalServerError, localized(r.Context(), "ErrFailedLoadAuditLogs", "Failed to load audit logs"))
		return
	}
	sendAdminJSON(w, http.StatusOK, logs)
}

// InjectAssets handles POST /api/admin/media/vaults/{id}/inject (Bulk file uploads)
func (h *AdminMediaHandler) InjectAssets(w http.ResponseWriter, r *http.Request) {
	personaID := chi.URLParam(r, "id")

	// Check if the Persona actually exists in the database
	var exists bool
	err := h.Repo.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM managed_profiles WHERE id = $1)`, personaID).Scan(&exists)
	if err != nil || !exists {
		sendAdminError(w, http.StatusNotFound, localized(r.Context(), "ErrPersonaVaultNotFound", "Persona vault not found in database"))
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 50<<20)
	err = r.ParseMultipartForm(10 << 20)
	if err != nil {
		sendAdminError(w, http.StatusBadRequest, localized(r.Context(), "ErrInvalidMultipartForm", "Files too large or invalid multipart form"))
		return
	}

	form := r.MultipartForm
	files := form.File["files"]
	if h.Storage == nil {
		sendAdminError(w, http.StatusServiceUnavailable, "Media storage is unavailable")
		return
	}

	for _, fileHeader := range files {
		file, err := fileHeader.Open()
		if err != nil {
			sendAdminError(w, http.StatusBadRequest, "Could not read uploaded media")
			return
		}
		fileURL, sizeBytes, uploadErr := h.Storage.SaveFile(file, fileHeader, "vaults")
		closeErr := file.Close()
		if uploadErr != nil {
			sendAdminError(w, http.StatusBadGateway, "Could not store uploaded media")
			return
		}
		if closeErr != nil {
			if deleteErr := h.Storage.DeleteFile(fileURL); deleteErr != nil {
				log.Printf("[ADMIN MEDIA] Failed to remove media after upload close error: %v", deleteErr)
			}
			sendAdminError(w, http.StatusInternalServerError, "Could not finish uploaded media")
			return
		}

		_, err = h.Repo.DB.ExecContext(r.Context(), `
          INSERT INTO user_media (user_id, url, is_primary, size_bytes, mime_type)
          VALUES ($1, $2, FALSE, $3, $4)
       `, personaID, fileURL, sizeBytes, fileHeader.Header.Get("Content-Type"))
		if err != nil {
			if deleteErr := h.Storage.DeleteFile(fileURL); deleteErr != nil {
				log.Printf("[ADMIN MEDIA] Failed to remove unreferenced media after database error: %v", deleteErr)
			}
			sendAdminError(w, http.StatusInternalServerError, "Could not save uploaded media")
			return
		}

		_ = h.Repo.LogMediaAudit(r.Context(), "INJECT_MEDIA", personaID, "ROOT_ADMIN", fileHeader.Filename)
	}

	sendAdminJSON(w, http.StatusCreated, map[string]string{"message": localized(r.Context(), "MsgAssetsInjected", "Assets successfully injected into vault")})
}
