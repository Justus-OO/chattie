package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"chattie-backend/middlewares"
	"chattie-backend/models"
	"chattie-backend/repository"
	"chattie-backend/services"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/livekit/protocol/auth"
)

type ADChatHandler struct {
	Repo          *repository.ADChatRepository
	MediaRepo     *repository.ADMediaRepository
	UploadService *services.UploadService
	Hub           *Hub
	Events        *services.EventHandler
}

func NewADChatHandler(repo *repository.ADChatRepository, mediaRepo *repository.ADMediaRepository, uploadService *services.UploadService, hub *Hub, events *services.EventHandler) *ADChatHandler {
	return &ADChatHandler{Repo: repo, MediaRepo: mediaRepo, UploadService: uploadService, Hub: hub, Events: events}
}

// POST /api/afterdark/conversations
// Used by frontend when clicking "Message Creator" to ensure a thread exists
func (h *ADChatHandler) InitConversation(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}

	var req struct {
		TargetUserID string `json:"target_user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TargetUserID == "" {
		http.Error(w, localized(r.Context(), "ErrInvalidRequest", "Invalid request"), http.StatusBadRequest)
		return
	}
	if req.TargetUserID == userID {
		http.Error(w, localized(r.Context(), "ErrCannotStartAConversationWithYourself", "Cannot start a conversation with yourself"), http.StatusBadRequest)
		return
	}

	targetUserID, dmControl, isSubscriber, err := h.Repo.ResolveMessageTarget(r.Context(), userID, req.TargetUserID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToResolveConversationTarget", "Failed to resolve conversation target"), http.StatusInternalServerError)
		return
	}
	if dmControl == "none" {
		http.Error(w, localized(r.Context(), "ErrThisCreatorIsNotAcceptingDirectMessages", "This creator is not accepting direct messages"), http.StatusForbidden)
		return
	}
	blocked, err := h.Repo.IsBlocked(r.Context(), userID, targetUserID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyBlockStatus", "Failed to verify block status"), http.StatusInternalServerError)
		return
	}
	if blocked {
		http.Error(w, localized(r.Context(), "ErrMessagingIsUnavailableForThisConversation", "Messaging is unavailable for this conversation"), http.StatusForbidden)
		return
	}

	convID, err := h.Repo.GetOrCreateConversation(r.Context(), userID, targetUserID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToInitializeConversation", "Failed to initialize conversation"), http.StatusInternalServerError)
		return
	}
	hasAccess := dmControl == "all" || isSubscriber
	if !hasAccess && dmControl == "subscribers" {
		hasAccess, err = h.Repo.HasChatEntitlement(r.Context(), userID, targetUserID)
		if err != nil {
			http.Error(w, localized(r.Context(), "ErrFailedToVerifyChatAccess", "Failed to verify chat access"), http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"conversation_id":  convID,
		"creator_id":       targetUserID,
		"other_user_id":    targetUserID,
		"has_access":       hasAccess,
		"requires_payment": dmControl == "subscribers" && !hasAccess,
		"dm_control":       dmControl,
		"chat_price_cents": repository.ChatAccessPriceCents,
	})
}

// GET /api/afterdark/conversations
func (h *ADChatHandler) GetConversations(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}
	conversations, err := h.Repo.GetConversations(r.Context(), userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToFetchConversations", "Failed to fetch conversations"), http.StatusInternalServerError)
		return
	}
	for i := range conversations {
		if conversations[i].OtherUser.AvatarURL == "" || h.UploadService == nil {
			continue
		}
		conversations[i].OtherUser.AvatarURL, err = presignMediaURLWithLifetime(
			r.Context(), h.UploadService, conversations[i].OtherUser.AvatarURL, 24*time.Hour,
		)
		if err != nil {
			log.Printf("[AFTERDARK CHAT] Could not sign avatar for user %s: %v", conversations[i].OtherUserID, err)
			http.Error(w, localized(r.Context(), "ErrCouldNotLoadMessageAttachment", "Could not load conversation avatar"), http.StatusBadGateway)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(conversations)
}

// POST /api/afterdark/conversations/{conversationId}/attachments
func (h *ADChatHandler) UploadAttachment(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}
	if h.UploadService == nil {
		http.Error(w, localized(r.Context(), "ErrAttachmentStorageIsUnavailable", "Attachment storage is unavailable"), http.StatusServiceUnavailable)
		return
	}
	conversationID := chi.URLParam(r, "conversationId")
	isParticipant, err := h.Repo.IsParticipant(r.Context(), conversationID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyConversationAccess", "Failed to verify conversation access"), http.StatusInternalServerError)
		return
	}
	if !isParticipant {
		http.Error(w, localized(r.Context(), "ErrConversationNotFound", "Conversation not found"), http.StatusNotFound)
		return
	}
	otherUserID, err := h.Repo.GetOtherParticipant(r.Context(), conversationID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToResolveConversationParticipant", "Failed to resolve conversation participant"), http.StatusInternalServerError)
		return
	}
	blocked, err := h.Repo.IsBlocked(r.Context(), userID, otherUserID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyBlockStatus2", "Failed to verify block status"), http.StatusInternalServerError)
		return
	}
	if blocked {
		http.Error(w, localized(r.Context(), "ErrMessagingIsUnavailableForThisConversation2", "Messaging is unavailable for this conversation"), http.StatusForbidden)
		return
	}
	canSend, err := h.Repo.CanSendMessage(r.Context(), conversationID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyMessagingAccess", "Failed to verify messaging access"), http.StatusInternalServerError)
		return
	}
	if !canSend {
		http.Error(w, localized(r.Context(), "ErrUnlockThisCreatorSChatOrSubscribeToContinueMessaging", "Unlock this creator's chat or subscribe to continue messaging"), http.StatusPaymentRequired)
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, localized(r.Context(), "ErrFileUploadTooLargeOrInvalid", "File upload too large or invalid"), http.StatusBadRequest)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFileIsRequired", "File is required"), http.StatusBadRequest)
		return
	}
	defer file.Close()

	mimeType, err := sniffUploadType(file)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToReadUploadedFile", "Failed to read uploaded file"), http.StatusBadRequest)
		return
	}
	if !strings.HasPrefix(mimeType, "image/") &&
		!strings.HasPrefix(mimeType, "video/") &&
		!strings.HasPrefix(mimeType, "audio/") &&
		mimeType != "application/pdf" {
		http.Error(w, localized(r.Context(), "ErrUnsupportedAttachmentType", "Unsupported attachment type"), http.StatusUnsupportedMediaType)
		return
	}
	uploadURL, size, err := h.UploadService.SaveFile(file, header, "afterdark/messages")
	if err != nil {
		log.Printf("[AFTERDARK CHAT] Failed to upload attachment for user %s: %v", userID, err)
		http.Error(w, localized(r.Context(), "ErrFailedToUploadAttachment", "Failed to upload attachment"), http.StatusInternalServerError)
		return
	}
	previewURL, err := presignMediaURLWithLifetime(r.Context(), h.UploadService, uploadURL, 24*time.Hour)
	if err != nil {
		if deleteErr := h.UploadService.DeleteFile(uploadURL); deleteErr != nil {
			log.Printf("[AFTERDARK CHAT] Failed to clean up attachment after signing error: %v", deleteErr)
		}
		http.Error(w, localized(r.Context(), "ErrCouldNotPrepareAttachmentForDisplay", "Could not prepare attachment for display"), http.StatusBadGateway)
		return
	}
	asset := &models.ADAsset{
		ID: uuid.New().String(), OwnerID: userID, StorageKey: uploadURL,
		MimeType: mimeType, SizeBytes: size, Status: "ready",
		ModerationStatus: "pending", CreatedAt: time.Now(),
	}
	if err := h.MediaRepo.CreateAsset(r.Context(), asset); err != nil {
		if deleteErr := h.UploadService.DeleteFile(uploadURL); deleteErr != nil {
			log.Printf("[AFTERDARK CHAT] Failed to clean up uploaded attachment: %v", deleteErr)
		}
		http.Error(w, localized(r.Context(), "ErrFailedToSaveAttachmentRecord", "Failed to save attachment record"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"media_asset_id": asset.ID,
		"url":            previewURL,
		"mime_type":      asset.MimeType,
		"size_bytes":     asset.SizeBytes,
	})
}

// POST /api/afterdark/conversations/{conversationId}/messages
func (h *ADChatHandler) SendMessage(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}

	convID := chi.URLParam(r, "conversationId")
	isParticipant, err := h.Repo.IsParticipant(r.Context(), convID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyConversationAccess2", "Failed to verify conversation access"), http.StatusInternalServerError)
		return
	}
	if !isParticipant {
		http.Error(w, localized(r.Context(), "ErrConversationNotFound2", "Conversation not found"), http.StatusNotFound)
		return
	}
	otherUserID, err := h.Repo.GetOtherParticipant(r.Context(), convID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToResolveConversationParticipant2", "Failed to resolve conversation participant"), http.StatusInternalServerError)
		return
	}
	blocked, err := h.Repo.IsBlocked(r.Context(), userID, otherUserID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyBlockStatus3", "Failed to verify block status"), http.StatusInternalServerError)
		return
	}
	if blocked {
		http.Error(w, localized(r.Context(), "ErrMessagingIsUnavailableForThisConversation3", "Messaging is unavailable for this conversation"), http.StatusForbidden)
		return
	}
	canSend, err := h.Repo.CanSendMessage(r.Context(), convID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyMessagingAccess2", "Failed to verify messaging access"), http.StatusInternalServerError)
		return
	}
	if !canSend {
		http.Error(w, localized(r.Context(), "ErrUnlockThisCreatorSChatOrSubscribeToContinueMessaging2", "Unlock this creator's chat or subscribe to continue messaging"), http.StatusPaymentRequired)
		return
	}

	var req struct {
		Content          string `json:"content"`
		MediaAssetID     string `json:"media_asset_id"` // Optional if they uploaded an attachment first
		IsExplicit       bool   `json:"is_explicit"`
		ReplyToMessageID string `json:"reply_to_message_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, localized(r.Context(), "ErrInvalidRequest2", "Invalid request"), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Content) == "" && req.MediaAssetID == "" {
		http.Error(w, localized(r.Context(), "ErrMessageContentOrAnAttachmentIsRequired", "Message content or an attachment is required"), http.StatusBadRequest)
		return
	}
	if req.ReplyToMessageID != "" {
		if _, err := uuid.Parse(req.ReplyToMessageID); err != nil {
			http.Error(w, localized(r.Context(), "ErrReplyToMessageIdMustBeAUUID", "reply_to_message_id must be a UUID"), http.StatusBadRequest)
			return
		}
	}

	msg := &models.ADMessage{
		ID:               uuid.New().String(),
		ConversationID:   convID,
		SenderID:         userID,
		Content:          req.Content,
		MediaAssetID:     req.MediaAssetID,
		IsExplicit:       req.IsExplicit,
		MessageKind:      "chat",
		ReplyToMessageID: req.ReplyToMessageID,
		CreatedAt:        time.Now(),
	}

	if err := h.Repo.SaveMessage(r.Context(), msg); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, localized(r.Context(), "MsgMessageWasNotSavedCheckAttachmentOwnershipAndConversati", "Message was not saved; check attachment ownership and conversation access"), http.StatusBadRequest)
			return
		}
		http.Error(w, localized(r.Context(), "ErrFailedToSaveMessage", "Failed to save message"), http.StatusInternalServerError)
		return
	}
	if msg.MediaURL != "" {
		msg.MediaURL, err = presignMediaURLWithLifetime(r.Context(), h.UploadService, msg.MediaURL, 24*time.Hour)
		if err != nil {
			log.Printf("[AFTERDARK CHAT] Message %s was saved but its media URL could not be signed: %v", msg.ID, err)
			http.Error(w, localized(r.Context(), "ErrCouldNotPrepareAttachmentForDisplay", "Could not prepare attachment for display"), http.StatusBadGateway)
			return
		}
	}

	recipientID, err := h.Repo.GetOtherParticipant(r.Context(), convID, userID)
	if err != nil {
		log.Printf("[AFTERDARK CHAT] Message %s saved, but recipient lookup failed: %v", msg.ID, err)
	} else if h.Hub != nil {
		if err := h.Hub.SendToUser(r.Context(), recipientID, map[string]interface{}{
			"type":            "ad_message",
			"conversation_id": convID,
			"message":         msg,
		}); err != nil {
			log.Printf("[AFTERDARK CHAT] Message %s saved, but realtime delivery failed: %v", msg.ID, err)
		}
	}
	if recipientID != "" && h.Events != nil {
		detachedCtx := context.WithoutCancel(r.Context())
		go h.Events.ProcessEvent(detachedCtx, services.AppEvent{
			RecipientID: recipientID,
			WSEventType: "AFTER_DARK_MESSAGE",
			WSPayload: map[string]interface{}{
				"title": localized(r.Context(), "MsgNewAfterDarkMessage", "New After Dark message"), "message": localized(r.Context(), "MsgYouReceivedANewMessage", "You received a new message."),
				"conversation_id": convID, "action_url": "/afterdark/chats", "action_label": "Open conversation", "category": "messages",
			},
			EmailTemplate: "afterdark_notification",
			EmailData: map[string]interface{}{
				"Title": "New After Dark message", "Message": "You received a new message.",
			},
			AfterDarkEmailCategory: "messages",
		})
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(msg)
}

// GET /api/afterdark/conversations/{conversationId}/messages
func (h *ADChatHandler) GetMessages(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}
	convID := chi.URLParam(r, "conversationId")
	isParticipant, err := h.Repo.IsParticipant(r.Context(), convID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyConversationAccess3", "Failed to verify conversation access"), http.StatusInternalServerError)
		return
	}
	if !isParticipant {
		http.Error(w, localized(r.Context(), "ErrConversationNotFound3", "Conversation not found"), http.StatusNotFound)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		http.Error(w, localized(r.Context(), "ErrInvalidOffset", "Invalid offset"), http.StatusBadRequest)
		return
	}

	messages, err := h.Repo.GetMessages(r.Context(), convID, userID, limit, offset)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToFetchMessages", "Failed to fetch messages"), http.StatusInternalServerError)
		return
	}
	for i := range messages {
		if messages[i].MediaURL == "" {
			continue
		}
		messages[i].MediaURL, err = presignMediaURLWithLifetime(r.Context(), h.UploadService, messages[i].MediaURL, 24*time.Hour)
		if err != nil {
			log.Printf("[AFTERDARK CHAT] Could not sign media for conversation %s message %s: %v", convID, messages[i].ID, err)
			http.Error(w, localized(r.Context(), "ErrCouldNotLoadMessageAttachment", "Could not load message attachment"), http.StatusBadGateway)
			return
		}
	}

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(messages)
}

func (h *ADChatHandler) PinMessage(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}
	conversationID := chi.URLParam(r, "conversationId")
	var request struct {
		MessageID string `json:"message_id"`
		Pinned    *bool  `json:"pinned"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.MessageID == "" || request.Pinned == nil {
		http.Error(w, localized(r.Context(), "ErrMessageIdAndPinnedAreRequired", "message_id and pinned are required"), http.StatusBadRequest)
		return
	}
	if _, err := uuid.Parse(request.MessageID); err != nil {
		http.Error(w, localized(r.Context(), "ErrMessageIdMustBeAUUID", "message_id must be a UUID"), http.StatusBadRequest)
		return
	}
	if err := h.Repo.PinMessage(r.Context(), conversationID, userID, request.MessageID, *request.Pinned); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, localized(r.Context(), "ErrMessageNotFoundInThisConversation", "Message not found in this conversation"), http.StatusNotFound)
			return
		}
		log.Printf("[AFTERDARK CHAT] Failed to pin message %s in conversation %s: %v", request.MessageID, conversationID, err)
		http.Error(w, localized(r.Context(), "ErrUnableToUpdateMessagePin", "Unable to update message pin"), http.StatusInternalServerError)
		return
	}
	otherUserID, err := h.Repo.GetOtherParticipant(r.Context(), conversationID, userID)
	if err != nil {
		log.Printf("[AFTERDARK CHAT] Pin saved but recipient lookup failed for conversation %s: %v", conversationID, err)
	} else if h.Hub != nil {
		if err := h.Hub.SendToUser(r.Context(), otherUserID, map[string]interface{}{
			"type": "ad_message_pin", "conversation_id": conversationID,
			"message_id": request.MessageID, "is_pinned": *request.Pinned,
		}); err != nil {
			log.Printf("[AFTERDARK CHAT] Pin saved but recipient %s is not connected: %v", otherUserID, err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ADChatHandler) ToggleMessageReaction(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}
	conversationID := chi.URLParam(r, "conversationId")
	var request struct {
		MessageID string `json:"message_id"`
		Emoji     string `json:"emoji"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.MessageID == "" {
		http.Error(w, localized(r.Context(), "ErrMessageIdAndEmojiAreRequired", "message_id and emoji are required"), http.StatusBadRequest)
		return
	}
	if _, err := uuid.Parse(request.MessageID); err != nil {
		http.Error(w, localized(r.Context(), "ErrMessageIdMustBeAUUID2", "message_id must be a UUID"), http.StatusBadRequest)
		return
	}
	request.Emoji = strings.TrimSpace(request.Emoji)
	allowedEmoji := map[string]bool{"❤️": true, "👍": true, "😂": true, "🔥": true, "😮": true, "🙏": true}
	if !allowedEmoji[request.Emoji] {
		http.Error(w, localized(r.Context(), "ErrUnsupportedReaction", "Unsupported reaction"), http.StatusBadRequest)
		return
	}
	added, err := h.Repo.ToggleMessageReaction(r.Context(), conversationID, userID, request.MessageID, request.Emoji)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, localized(r.Context(), "ErrMessageNotFoundInThisConversation2", "Message not found in this conversation"), http.StatusNotFound)
			return
		}
		log.Printf("[AFTERDARK CHAT] Failed to update reaction for message %s: %v", request.MessageID, err)
		http.Error(w, localized(r.Context(), "ErrUnableToUpdateMessageReaction", "Unable to update message reaction"), http.StatusInternalServerError)
		return
	}
	reactions, err := h.Repo.GetMessageReactions(r.Context(), conversationID, userID, request.MessageID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrUnableToLoadMessageReactions", "Unable to load message reactions"), http.StatusInternalServerError)
		return
	}
	otherUserID, err := h.Repo.GetOtherParticipant(r.Context(), conversationID, userID)
	if err != nil {
		log.Printf("[AFTERDARK CHAT] Reaction saved but recipient lookup failed for conversation %s: %v", conversationID, err)
	} else if h.Hub != nil {
		recipientReactions, reactionErr := h.Repo.GetMessageReactions(r.Context(), conversationID, otherUserID, request.MessageID)
		if reactionErr != nil {
			log.Printf("[AFTERDARK CHAT] Reaction saved but recipient reaction state could not be loaded: %v", reactionErr)
		} else if err := h.Hub.SendToUser(r.Context(), otherUserID, map[string]interface{}{
			"type": "ad_message_reaction", "conversation_id": conversationID,
			"message_id": request.MessageID, "reactions": recipientReactions,
		}); err != nil {
			log.Printf("[AFTERDARK CHAT] Reaction saved but recipient %s is not connected: %v", otherUserID, err)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"added": added, "reactions": reactions})
}

func (h *ADChatHandler) GenerateCallToken(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}
	conversationID := chi.URLParam(r, "conversationId")
	isParticipant, err := h.Repo.IsParticipant(r.Context(), conversationID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyConversationAccess4", "Failed to verify conversation access"), http.StatusInternalServerError)
		return
	}
	if !isParticipant {
		http.Error(w, localized(r.Context(), "ErrConversationNotFound4", "Conversation not found"), http.StatusNotFound)
		return
	}
	otherUserID, err := h.Repo.GetOtherParticipant(r.Context(), conversationID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToResolveConversationParticipant3", "Failed to resolve conversation participant"), http.StatusInternalServerError)
		return
	}
	blocked, err := h.Repo.IsBlocked(r.Context(), userID, otherUserID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyBlockStatus4", "Failed to verify block status"), http.StatusInternalServerError)
		return
	}
	if blocked {
		http.Error(w, localized(r.Context(), "MsgCallsAreUnavailableWhileThisConversationIsBlocked", "Calls are unavailable while this conversation is blocked"), http.StatusForbidden)
		return
	}
	canSend, err := h.Repo.CanSendMessage(r.Context(), conversationID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyMessagingAccess3", "Failed to verify messaging access"), http.StatusInternalServerError)
		return
	}
	otherCanSend, err := h.Repo.CanSendMessage(r.Context(), conversationID, otherUserID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyParticipantAccess", "Failed to verify participant access"), http.StatusInternalServerError)
		return
	}
	if !canSend || !otherCanSend {
		http.Error(w, localized(r.Context(), "ErrUnlockThisCreatorSChatOrSubscribeToStartACall", "Unlock this creator's chat or subscribe to start a call"), http.StatusPaymentRequired)
		return
	}
	var request struct {
		ParticipantName string `json:"participant_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, localized(r.Context(), "ErrInvalidCallTokenRequest", "Invalid call token request"), http.StatusBadRequest)
		return
	}
	participantName, err := h.Repo.GetChatDisplayName(r.Context(), userID)
	if err != nil {
		log.Printf("[AFTERDARK CHAT] Failed to resolve call identity for user %s: %v", userID, err)
		http.Error(w, localized(r.Context(), "ErrFailedToResolveConversationParticipant3", "Failed to resolve conversation participant"), http.StatusInternalServerError)
		return
	}

	participants := []string{userID, otherUserID}
	sort.Strings(participants)
	roomID := "ad_call_" + strings.Join(participants, "_")
	apiKey, apiSecret := os.Getenv("LIVEKIT_API_KEY"), os.Getenv("LIVEKIT_API_SECRET")
	if apiKey == "" || apiSecret == "" {
		apiKey, apiSecret = "devkey", "secret"
	}
	canPublish, canSubscribe := true, true
	grant := &auth.VideoGrant{
		RoomJoin: true, Room: roomID, CanPublish: &canPublish, CanSubscribe: &canSubscribe,
	}
	token := auth.NewAccessToken(apiKey, apiSecret)
	token.AddGrant(grant).SetIdentity(userID).SetValidFor(10 * time.Minute)
	token.SetName(participantName)
	jwt, err := token.ToJWT()
	if err != nil {
		log.Printf("[AFTERDARK CHAT] Failed to issue call token for user %s: %v", userID, err)
		http.Error(w, localized(r.Context(), "ErrFailedToGenerateSecureCallToken", "Failed to generate secure call token"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{
		"token": jwt, "room_id": roomID, "target_user_id": otherUserID,
	}); err != nil {
		log.Printf("[AFTERDARK CHAT] Failed to encode call token response for user %s: %v", userID, err)
	}
}

func (h *ADChatHandler) RecordCallEvent(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}
	conversationID := chi.URLParam(r, "conversationId")
	isParticipant, err := h.Repo.IsParticipant(r.Context(), conversationID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyConversationAccess5", "Failed to verify conversation access"), http.StatusInternalServerError)
		return
	}
	if !isParticipant {
		http.Error(w, localized(r.Context(), "ErrConversationNotFound5", "Conversation not found"), http.StatusNotFound)
		return
	}
	var request struct {
		Event string `json:"event"`
		Mode  string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, localized(r.Context(), "ErrInvalidCallEvent", "Invalid call event"), http.StatusBadRequest)
		return
	}
	if request.Mode != "audio" && request.Mode != "video" {
		http.Error(w, localized(r.Context(), "ErrModeMustBeAudioOrVideo", "mode must be audio or video"), http.StatusBadRequest)
		return
	}
	eventLabels := map[string]string{
		"started": "started", "connected": "connected", "ended": "ended",
		"missed": "missed", "declined": "declined",
	}
	label, valid := eventLabels[request.Event]
	if !valid {
		http.Error(w, localized(r.Context(), "ErrUnsupportedCallEvent", "Unsupported call event"), http.StatusBadRequest)
		return
	}
	otherUserID, err := h.Repo.GetOtherParticipant(r.Context(), conversationID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToResolveConversationParticipant4", "Failed to resolve conversation participant"), http.StatusInternalServerError)
		return
	}
	if request.Event == "started" || request.Event == "connected" {
		blocked, err := h.Repo.IsBlocked(r.Context(), userID, otherUserID)
		if err != nil {
			http.Error(w, localized(r.Context(), "ErrFailedToVerifyBlockStatus5", "Failed to verify block status"), http.StatusInternalServerError)
			return
		}
		canSend, err := h.Repo.CanSendMessage(r.Context(), conversationID, userID)
		if err != nil {
			http.Error(w, localized(r.Context(), "ErrFailedToVerifyMessagingAccess4", "Failed to verify messaging access"), http.StatusInternalServerError)
			return
		}
		otherCanSend, err := h.Repo.CanSendMessage(r.Context(), conversationID, otherUserID)
		if err != nil {
			http.Error(w, localized(r.Context(), "ErrFailedToVerifyParticipantAccess2", "Failed to verify participant access"), http.StatusInternalServerError)
			return
		}
		if blocked || !canSend || !otherCanSend {
			http.Error(w, localized(r.Context(), "ErrCallHistoryCannotBeAddedToAnUnavailableConversation", "Call history cannot be added to an unavailable conversation"), http.StatusForbidden)
			return
		}
	}
	message := &models.ADMessage{
		ID: uuid.NewString(), ConversationID: conversationID, SenderID: userID,
		Content:     strings.ToUpper(request.Mode[:1]) + request.Mode[1:] + " call " + label,
		MessageKind: "call_event", CallMode: request.Mode, CreatedAt: time.Now(),
	}
	if err := h.Repo.SaveMessage(r.Context(), message); err != nil {
		log.Printf("[AFTERDARK CHAT] Failed to save call event in conversation %s: %v", conversationID, err)
		http.Error(w, localized(r.Context(), "ErrUnableToSaveCallHistory", "Unable to save call history"), http.StatusInternalServerError)
		return
	}
	if h.Hub != nil {
		if err := h.Hub.SendToUser(r.Context(), otherUserID, map[string]interface{}{
			"type": "ad_message", "conversation_id": conversationID, "message": message,
		}); err != nil {
			log.Printf("[AFTERDARK CHAT] Call event %s saved but recipient %s is not connected: %v", message.ID, otherUserID, err)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(message); err != nil {
		log.Printf("[AFTERDARK CHAT] Failed to encode call event %s: %v", message.ID, err)
	}
}

// POST /api/afterdark/conversations/{conversationId}/read
func (h *ADChatHandler) MarkRead(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}
	convID := chi.URLParam(r, "conversationId")
	isParticipant, err := h.Repo.IsParticipant(r.Context(), convID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyConversationAccess6", "Failed to verify conversation access"), http.StatusInternalServerError)
		return
	}
	if !isParticipant {
		http.Error(w, localized(r.Context(), "ErrConversationNotFound6", "Conversation not found"), http.StatusNotFound)
		return
	}

	if err := h.Repo.UpdateReadCursor(r.Context(), convID, userID); err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToUpdateReadCursor", "Failed to update read cursor"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "read"})
}

func (h *ADChatHandler) SetConversationBlock(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}
	conversationID := chi.URLParam(r, "conversationId")
	isParticipant, err := h.Repo.IsParticipant(r.Context(), conversationID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyConversationAccess7", "Failed to verify conversation access"), http.StatusInternalServerError)
		return
	}
	if !isParticipant {
		http.Error(w, localized(r.Context(), "ErrConversationNotFound7", "Conversation not found"), http.StatusNotFound)
		return
	}
	otherUserID, err := h.Repo.GetOtherParticipant(r.Context(), conversationID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToResolveConversationParticipant5", "Failed to resolve conversation participant"), http.StatusInternalServerError)
		return
	}
	var req struct {
		Blocked *bool `json:"blocked"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Blocked == nil {
		http.Error(w, localized(r.Context(), "ErrInvalidRequest3", "Invalid request"), http.StatusBadRequest)
		return
	}
	if err := h.Repo.SetBlock(r.Context(), userID, otherUserID, *req.Blocked); err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToUpdateBlock", "Failed to update block"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"blocked": *req.Blocked})
}

func (h *ADChatHandler) UnlockChat(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middlewares.UserIDKey).(string)
	if !ok || userID == "" {
		http.Error(w, localized(r.Context(), "SupportErrUnauthorized", "Unauthorized"), http.StatusUnauthorized)
		return
	}
	conversationID := chi.URLParam(r, "conversationId")
	isParticipant, err := h.Repo.IsParticipant(r.Context(), conversationID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyConversationAccess8", "Failed to verify conversation access"), http.StatusInternalServerError)
		return
	}
	if !isParticipant {
		http.Error(w, localized(r.Context(), "ErrConversationNotFound8", "Conversation not found"), http.StatusNotFound)
		return
	}
	otherUserID, err := h.Repo.GetOtherParticipant(r.Context(), conversationID, userID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToResolveConversationParticipant6", "Failed to resolve conversation participant"), http.StatusInternalServerError)
		return
	}
	blocked, err := h.Repo.IsBlocked(r.Context(), userID, otherUserID)
	if err != nil {
		http.Error(w, localized(r.Context(), "ErrFailedToVerifyBlockStatus6", "Failed to verify block status"), http.StatusInternalServerError)
		return
	}
	if blocked {
		http.Error(w, localized(r.Context(), "ErrMessagingIsUnavailableForThisConversation4", "Messaging is unavailable for this conversation"), http.StatusForbidden)
		return
	}
	if err := h.Repo.PurchaseChatAccess(r.Context(), conversationID, userID); err != nil {
		switch err.Error() {
		case "insufficient funds":
			http.Error(w, localized(r.Context(), "ErrInsufficientWalletBalance2", "Insufficient wallet balance"), http.StatusPaymentRequired)
		case "creators cannot purchase their own chat", "creator is not accepting direct messages":
			http.Error(w, err.Error(), http.StatusForbidden)
		case "chat access is already included":
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": "success", "has_access": true, "already_unlocked": true})
		default:
			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, localized(r.Context(), "ErrConversationOrCreatorNotFound", "Conversation or creator not found"), http.StatusNotFound)
				return
			}
			http.Error(w, localized(r.Context(), "ErrChatAccessPurchaseFailed", "Chat access purchase failed"), http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": "success", "has_access": true})
}

func sniffUploadType(file multipart.File) (string, error) {
	buffer := make([]byte, 512)
	n, err := file.Read(buffer)
	if err != nil && err != io.EOF {
		return "", err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return http.DetectContentType(buffer[:n]), nil
}
