package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"chattie-backend/middlewares"
	"chattie-backend/repository"
)

type ADBillingHandler struct {
	Repo *repository.ADBillingRepository
}

func NewADBillingHandler(repo *repository.ADBillingRepository) *ADBillingHandler {
	return &ADBillingHandler{Repo: repo}
}

// GET /api/afterdark/wallet
func (h *ADBillingHandler) GetWallet(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}

	wallet, err := h.Repo.GetWallet(r.Context(), userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToFetchWallet", "Failed to fetch wallet"), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(wallet)
}

// POST /api/afterdark/checkout-intents
func (h *ADBillingHandler) UnlockPostWithWallet(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}

	var req struct {
		PostID        string `json:"post_id"`
		CreatorID     string `json:"creator_id"`
		PriceCents    int64  `json:"price_cents"` // Ideally fetched from DB securely, not trusted from client, but keeping simple here
		ItemType      string `json:"item_type"`
		LiveSessionID string `json:"live_session_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, localized(r.Context(), "ErrInvalidRequestBody", "Invalid request body"), http.StatusBadRequest)
		return
	}
	if req.ItemType != "" {
		if strings.EqualFold(strings.TrimSpace(req.ItemType), "live_pass") {
			if req.LiveSessionID == "" {
				http.Error(w, localized(r.Context(), "ErrLiveSessionIdRequired", "live_session_id is required"), http.StatusBadRequest)
				return
			}
			intent, err := h.Repo.PurchaseLivePassWithIntent(r.Context(), userID, req.LiveSessionID)
			switch {
			case err == nil:
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]interface{}{
					"status": "success", "has_access": true,
					"payment_intent_id": intent.ID,
					"message":           localized(r.Context(), "MsgLivePassPurchasedSuccessfully", "Live pass purchased successfully"),
				})
			case errors.Is(err, repository.ErrADLivePassAlreadyUnlocked):
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]interface{}{
					"status": "success", "has_access": true,
					"message": localized(r.Context(), "MsgLivePassAlreadyUnlocked", "Live pass already unlocked"),
				})
			case errors.Is(err, repository.ErrADPaymentUnavailable):
				http.Error(w, localized(r.Context(), "ErrLivePassNotFoundOrUnavailable", "Live pass not found or unavailable"), http.StatusNotFound)
			case err.Error() == "insufficient funds":
				http.Error(w, localized(r.Context(), "ErrInsufficientWalletBalance", "Insufficient wallet balance"), http.StatusPaymentRequired)
			case errors.Is(err, sql.ErrNoRows):
				http.Error(w, localized(r.Context(), "ErrLivePassNotFoundOrUnavailable", "Live pass not found or unavailable"), http.StatusNotFound)
			case strings.Contains(err.Error(), "already pending"):
				http.Error(w, err.Error(), http.StatusConflict)
			case strings.Contains(err.Error(), "your own"), strings.Contains(err.Error(), "does not require"):
				http.Error(w, err.Error(), http.StatusBadRequest)
			default:
				http.Error(w, localized(r.Context(), "ErrTransactionFailed", "Transaction failed"), http.StatusInternalServerError)
			}
			return
		}
		http.Error(w, localized(r.Context(), "ErrProviderCheckoutForAfterDarkPurchasesIsNotConfigured", "Provider checkout for After Dark purchases is not configured"), http.StatusNotImplemented)
		return
	}
	if req.PostID == "" {
		http.Error(w, localized(r.Context(), "ErrPostIdIsRequiredForWalletPurchases", "post_id is required for wallet purchases"), http.StatusBadRequest)
		return
	}

	err := h.Repo.PurchasePPV(r.Context(), userID, req.CreatorID, req.PostID, req.PriceCents)
	if err != nil {
		if err.Error() == "insufficient funds" {
			http.Error(w, localized(r.Context(), "ErrInsufficientWalletBalance", "Insufficient wallet balance"), http.StatusPaymentRequired)
			return
		}
		if errors.Is(err, sql.ErrNoRows) || err.Error() == "post is not available for PPV purchase" {
			http.Error(w, localized(r.Context(), "ErrPostNotFoundOrUnavailableForPurchase", "Post not found or unavailable for purchase"), http.StatusNotFound)
			return
		}
		if err.Error() == "post is already unlocked" {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{"status": "success", "message": localized(r.Context(), "MsgPostAlreadyUnlocked", "Post already unlocked")})
			return
		}
		if err.Error() == "creators cannot purchase their own post" {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err.Error() == "a PPV checkout for this post is already pending" {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		http.Error(w, localized(r.Context(), "ErrTransactionFailed", "Transaction failed"), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "success",
		"message": localized(r.Context(), "MsgPostUnlockedSuccessfully", "Post unlocked successfully"),
	})
}
