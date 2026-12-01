package handlers

import (
	"encoding/json"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"

	"chattie-backend/services"
)

type LocationHandler struct {
	catalog *services.GeoCatalog
}

func NewLocationHandler(catalog *services.GeoCatalog) *LocationHandler {
	return &LocationHandler{catalog: catalog}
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
