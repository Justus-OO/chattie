package handlers

import (
	"encoding/json"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"

	"chattie-backend/middlewares"
	"chattie-backend/repository"
	"chattie-backend/services"
)

type LocationHandler struct {
	catalog *services.GeoCatalog
	repo    *repository.Repository
}

func NewLocationHandler(catalog *services.GeoCatalog, repo *repository.Repository) *LocationHandler {
	return &LocationHandler{catalog: catalog, repo: repo}
}

func (h *LocationHandler) SearchCities(w http.ResponseWriter, r *http.Request) {
	if h.catalog == nil {
		writeLocationError(w, http.StatusServiceUnavailable, "local city catalog is unavailable")
		return
	}

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(query)) < 2 || len([]rune(query)) > 100 {
		writeLocationError(w, http.StatusBadRequest, "q must contain between 2 and 100 characters")
		return
	}
	limit := 20
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsedLimit, err := strconv.Atoi(rawLimit)
		if err != nil || parsedLimit < 1 || parsedLimit > 50 {
			writeLocationError(w, http.StatusBadRequest, "limit must be between 1 and 50")
			return
		}
		limit = parsedLimit
	}

	writeLocationJSON(w, http.StatusOK, h.catalog.SearchCities(query, limit))
}

func (h *LocationHandler) GetNearestCity(w http.ResponseWriter, r *http.Request) {
	if h.catalog == nil {
		writeLocationError(w, http.StatusServiceUnavailable, "local city catalog is unavailable")
		return
	}

	latitude, err := strconv.ParseFloat(r.URL.Query().Get("latitude"), 64)
	if err != nil || math.IsNaN(latitude) || math.IsInf(latitude, 0) || latitude < -90 || latitude > 90 {
		writeLocationError(w, http.StatusBadRequest, "latitude must be between -90 and 90")
		return
	}
	longitude, err := strconv.ParseFloat(r.URL.Query().Get("longitude"), 64)
	if err != nil || math.IsNaN(longitude) || math.IsInf(longitude, 0) || longitude < -180 || longitude > 180 {
		writeLocationError(w, http.StatusBadRequest, "longitude must be between -180 and 180")
		return
	}

	city, err := h.catalog.NearestCity(latitude, longitude)
	if err != nil {
		log.Printf("[Location] Nearest city lookup failed: %v", err)
		writeLocationError(w, http.StatusServiceUnavailable, "nearest city lookup failed")
		return
	}
	writeLocationJSON(w, http.StatusOK, city)
}

func (h *LocationHandler) UpdateCurrentLocation(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		writeLocationError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if h.catalog == nil {
		writeLocationError(w, http.StatusServiceUnavailable, "local city catalog is unavailable")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	var coordinates struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	}
	if err := json.NewDecoder(r.Body).Decode(&coordinates); err != nil {
		writeLocationError(w, http.StatusBadRequest, "valid latitude and longitude are required")
		return
	}
	if math.IsNaN(coordinates.Latitude) || math.IsInf(coordinates.Latitude, 0) ||
		coordinates.Latitude < -90 || coordinates.Latitude > 90 ||
		math.IsNaN(coordinates.Longitude) || math.IsInf(coordinates.Longitude, 0) ||
		coordinates.Longitude < -180 || coordinates.Longitude > 180 {
		writeLocationError(w, http.StatusBadRequest, "coordinates are outside valid ranges")
		return
	}

	city, err := h.catalog.NearestCity(coordinates.Latitude, coordinates.Longitude)
	if err != nil {
		log.Printf("[Location] Nearest city lookup failed for user %s: %v", userID, err)
		writeLocationError(w, http.StatusServiceUnavailable, "nearest city lookup failed")
		return
	}
	if err := h.repo.UpdateUserLocation(r.Context(), userID, coordinates.Latitude, coordinates.Longitude, city.Name, city.Country, city.CountryCode); err != nil {
		log.Printf("[Location] Failed to save current location for user %s: %v", userID, err)
		writeLocationError(w, http.StatusInternalServerError, "could not save current location")
		return
	}

	var blocked bool
	if err := h.repo.DB.QueryRowContext(r.Context(), `
		SELECT EXISTS (
			SELECT 1 FROM regional_country_blocks WHERE country_code = $1
		)
	`, city.CountryCode).Scan(&blocked); err != nil {
		log.Printf("[Location] Failed to check country access for user %s: %v", userID, err)
		writeLocationError(w, http.StatusInternalServerError, "could not verify regional access")
		return
	}
	if blocked {
		writeLocationError(w, http.StatusUnavailableForLegalReasons, "This service is not available in your country")
		return
	}

	language, languageAuto, err := h.repo.UpdateLocationLanguage(r.Context(), userID, services.DefaultLanguageForCountry(city.CountryCode))
	if err != nil {
		log.Printf("[Location] Failed to update language preference for user %s: %v", userID, err)
		writeLocationError(w, http.StatusInternalServerError, "could not update location-based language")
		return
	}
	writeLocationJSON(w, http.StatusOK, map[string]interface{}{
		"city":          city.Name,
		"country":       city.Country,
		"country_code":  city.CountryCode,
		"language":      language,
		"language_auto": languageAuto,
	})
}

func writeLocationJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("[Location] Failed writing JSON response: %v", err)
	}
}

func writeLocationError(w http.ResponseWriter, status int, message string) {
	writeLocationJSON(w, status, map[string]string{"error": message})
}
