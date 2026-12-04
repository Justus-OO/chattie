import React, { lazy, Suspense, useState, useEffect, useRef, useMemo } from 'react';
import { useNavigate, useLocation, useOutletContext } from 'react-router-dom';
import { 
  MessageSquare, Search, MoreVertical, BellOff, 
  Trash2, CheckCircle2, Flame,
  Loader2, RefreshCw, Send, ArrowLeft, Bot, Sparkles, Check, CheckCheck, X, Heart, Info, Mic, Square, Crown,
  Image as ImageIcon, Smile, Upload, Video, PhoneOff, Phone, MapPin,
  Pin, PinOff, PhoneCall
} from 'lucide-react';
import { toast } from 'sonner';
import { useAppStore } from '../../store/useAppStore';
import ChattieLoader from '../../components/ChattieLoader';

// Services
import { chatService } from '../../api/chat.service'; 
import { discoveryService } from '../../api/discovery.service';
import { apiClient, normalizeMediaUrl } from '../../api/client';
import { ChattieService } from '../../api/chattie.service';
import { MediaVaultModal, DeleteConfirmModal, BlockUserModal } from '../../components/chat/ChatModals';
import { useI18n } from '../../i18n';
import useSessionDraft from '../../hooks/useSessionDraft';
import { WEBSOCKET_URL } from '../../config/backend';
import { usePremiumStatus } from '../../hooks/usePremiumStatus';
import { playCallRingtone as playRingtone, stopCallRingtone as stopRingtone } from '../../utils/sounds';
import { formatDistance } from '../../utils/formatDistance';

const EmojiPicker = lazy(() => import('emoji-picker-react'));
const PrivateInboxCall = lazy(() => import('../../components/chat/PrivateInboxCall'));

const getPrivateCallRoomId = (firstUserId, secondUserId) =>
  `dm_call_${[String(firstUserId), String(secondUserId)].sort().join('_')}`;

const CANNED_REPLIES = [
  "Hey there! Thanks for the tip ❤️ Let's chat.",
  "Welcome to my private chat! How's your day going?",
  "Just saw your request, skipping the line for you! 😘",
  "Hey VIP! Let's take this to a private video call?"
];

const getUserTier = (subscriptionTier, flagged, t) => {
  if (flagged) return { label: t('tierFlagged'), color: 'border-red-500', text: 'text-red-500', bg: 'bg-red-500/10' };
  const tier = String(subscriptionTier || '').toLowerCase();
  if (tier === 'premium' || tier === 'ultra') {
    return {
      label: tier === 'ultra' ? t('tierUltra') : t('tierPremium'),
      color: 'border-yellow-400',
      text: 'text-yellow-300',
      bg: 'bg-yellow-400/10'
    };
  }
  return {
    label: t('tierUser'),
    color: 'border-zinc-700',
    text: 'text-zinc-400',
    bg: 'bg-zinc-900/50'
  };
};

const isVideoMessage = (message) => {
  const kind = String(message.messageKind || message.message_kind || '').toLowerCase();
  const mediaType = String(message.mediaType || message.media_type || message.mime_type || '').toLowerCase();
  const mediaURL = String(message.media || message.media_url || '');
  return kind === 'video' || mediaType.startsWith('video/')
    || /\.(mp4|m4v|mov|webm|ogv)(?:$|[?#])/i.test(mediaURL);
};

// ============================================================================
// MAIN COMPONENT
// ============================================================================
export default function PrivateInbox() {
  const navigate = useNavigate();
  const location = useLocation();
  const { setIsInboxConversationOpen } = useOutletContext();
  const { t, formatCurrency } = useI18n();
  const isPremium = usePremiumStatus();
  const theme = useAppStore((state) => state.userPreferences?.theme || 'dark');

  // --- STATE ---
  const [conversations, setConversations] = useState([]);
  const [newMatches, setNewMatches] = useState([]);
  const [isLoading, setIsLoading] = useState(true);
  const [searchQuery, setSearchQuery] = useState('');
  const [activeTab, setActiveTab] = useState('All');
  
  // --- REAL CHAT MODAL STATE ---
  const [activeChat, setActiveChat] = useState(null); 
  const [messages, setMessages] = useState([]);
  const draftOwnerId = useAppStore(state => state.user?.id || '');
  const [inputText, setInputText] = useSessionDraft(
    draftOwnerId && activeChat?.id ? `private-inbox-draft:${draftOwnerId}:${activeChat.id}` : ''
  );
  const [isSending, setIsSending] = useState(false);
  const [aiSuggestions, setAISuggestions] = useState([]);
  const [isGeneratingAISuggestions, setIsGeneratingAISuggestions] = useState(false);
  const [aiAutoReplyEnabled, setAIAutoReplyEnabled] = useState(false);
  const [isLoadingAIAutoReply, setIsLoadingAIAutoReply] = useState(false);
  const [isUpdatingAIAutoReply, setIsUpdatingAIAutoReply] = useState(false);
  
  // --- CALL / WEBRTC STATE ---
  const [callToken, setCallToken] = useState("");
  const [isInCall, setIsInCall] = useState(false);
  const [isConnectingCall, setIsConnectingCall] = useState(false);
  const [callMode, setCallMode] = useState('video');
  const [callRoomId, setCallRoomId] = useState('');
  const [outgoingCallData, setOutgoingCallData] = useState(null);
  const [callStartedAt, setCallStartedAt] = useState(null);
  const [callElapsedSec, setCallElapsedSec] = useState(0);
  const [activeCallPeerId, setActiveCallPeerId] = useState('');
  const [pinningMessageId, setPinningMessageId] = useState(null);
  const [profilePreview, setProfilePreview] = useState(null);
  const [profileImageIndex, setProfileImageIndex] = useState(0);
  const [imagePreviewUrl, setImagePreviewUrl] = useState('');
  
  // Incoming call / ringing state
  const [incomingCallData, setIncomingCallData] = useState(null); 
  const notificationSocketRef = useRef(null);

  useEffect(() => {
    setIsInboxConversationOpen(Boolean(activeChat));
    return () => setIsInboxConversationOpen(false);
  }, [activeChat, setIsInboxConversationOpen]);
  const callTimeoutRef = useRef(null);
  const outgoingCallRef = useRef(null);
  const incomingCallRef = useRef(null);
  const pendingAnswerRef = useRef(null);
  const endingCallRef = useRef('');
  const callConnectedRef = useRef(false);
  const isInCallRef = useRef(false);
  const callRoomRef = useRef('');
  const activeCallPeerRef = useRef('');
  const notificationReconnectAttempts = useRef(0);
  const notificationIntentionalClose = useRef(false);

  const audioCtxRef = useRef(null);
  const [micGain, setMicGain] = useState(1.0);
  const [micEnabled, setMicEnabled] = useState(false);
  const [micLevel, setMicLevel] = useState(0);
  // --- TEXTING FEATURES STATE ---
  const [showMediaVault, setShowMediaVault] = useState(false);
  const [showBlockModal, setShowBlockModal] = useState(false);
  const [showEmojiPicker, setShowEmojiPicker] = useState(false);
  const [attachedMedia, setAttachedMedia] = useState(null);
  const [attachedFile, setAttachedFile] = useState(null);
  const [uploadProgress, setUploadProgress] = useState(0);
  const [attachedMediaMeta, setAttachedMediaMeta] = useState(null);
  const [attachedMediaType, setAttachedMediaType] = useState(null);
  const [isRecordingVoiceNote, setIsRecordingVoiceNote] = useState(false);
  const [isStartingVoiceRecording, setIsStartingVoiceRecording] = useState(false);
  const [isUploadingVoiceNote, setIsUploadingVoiceNote] = useState(false);
  const [recordingSeconds, setRecordingSeconds] = useState(0);
  const [revealedMediaIds, setRevealedMediaIds] = useState(new Set());
  const [vaultImages, setVaultImages] = useState([]);
  const [isLoadingVault, setIsLoadingVault] = useState(false);
  
  const socketRef = useRef(null);
  const pendingMessageTimeoutsRef = useRef(new Map());
  const messagesEndRef = useRef(null);
  const messageRefs = useRef(new Map());
  const socketMetaRef = useRef({ reconnectAttempts: 0, manuallyClosed: false, reconnectTimer: null });
  const activeChatRef = useRef(null);
  const conversationsRef = useRef(conversations);
  const lastIncomingCallRef = useRef(null);
  const lastTypingTimeRef = useRef(0);
  const typingTimeoutRef = useRef(null);
  const voiceRecorderRef = useRef(null);
  const voiceRecordingStreamRef = useRef(null);
  const voiceRecordingChunksRef = useRef([]);
  const voiceRecordingTimerRef = useRef(null);
  const isStartingVoiceRecordingRef = useRef(false);
  const voiceRecordingRequestRef = useRef(0);
  const [isPartnerTyping, setIsPartnerTyping] = useState(false);
  const [partnerPresence, setPartnerPresence] = useState('offline');
  const [replyingTo, setReplyingTo] = useState(null);
  const [firstUnreadId, setFirstUnreadId] = useState(null);
  const currentUser = useAppStore((s) => s.user) || { id: 'me', name: t('you') };
  const appToken = useAppStore((state) => state.token);
  const currentUserRef = useRef(currentUser);
  activeChatRef.current = activeChat;
  conversationsRef.current = conversations;
  currentUserRef.current = currentUser;
  outgoingCallRef.current = outgoingCallData;
  incomingCallRef.current = incomingCallData;
  isInCallRef.current = isInCall;
  callRoomRef.current = callRoomId;
  activeCallPeerRef.current = activeCallPeerId;

  useEffect(() => () => {
    pendingMessageTimeoutsRef.current.forEach((timeout) => window.clearTimeout(timeout));
    pendingMessageTimeoutsRef.current.clear();
  }, []);

  useEffect(() => {
    let cancelled = false;
    setAISuggestions([]);
    setAIAutoReplyEnabled(false);
    if (!activeChat?.id || activeChat.type !== 'dm') {
      setIsLoadingAIAutoReply(false);
      return () => { cancelled = true; };
    }

    setIsLoadingAIAutoReply(true);
    chatService.getAIAutoReplyPreference(activeChat.id)
      .then(({ enabled }) => {
        if (!cancelled) setAIAutoReplyEnabled(Boolean(enabled));
      })
      .catch((error) => {
        if (!cancelled) {
          toast.error(error.response?.data?.error || t('aiAutoReplyLoadFailed'));
        }
      })
      .finally(() => {
        if (!cancelled) setIsLoadingAIAutoReply(false);
      });

    return () => { cancelled = true; };
  }, [activeChat?.id, activeChat?.type, t]);

  const handleGenerateAISuggestions = async () => {
    if (!activeChat?.id || activeChat.type !== 'dm' || isGeneratingAISuggestions) return;
    const targetId = activeChat.id;
    setIsGeneratingAISuggestions(true);
    try {
      const response = await chatService.generateAISuggestions(targetId);
      if (activeChatRef.current?.id === targetId) {
        setAISuggestions(Array.isArray(response.suggestions) ? response.suggestions : []);
      }
    } catch (error) {
      const message = typeof error.response?.data === 'string'
        ? error.response.data
        : error.response?.data?.error || t('aiSuggestionsUnavailable');
      toast.error(message);
    } finally {
      setIsGeneratingAISuggestions(false);
    }
  };

  const handleToggleAIAutoReply = async () => {
    if (!activeChat?.id || activeChat.type !== 'dm' || isUpdatingAIAutoReply) return;
    const targetId = activeChat.id;
    const enabled = !aiAutoReplyEnabled;
    setIsUpdatingAIAutoReply(true);
    try {
      const response = await chatService.setAIAutoReplyPreference(targetId, enabled);
      if (activeChatRef.current?.id === targetId) {
        setAIAutoReplyEnabled(Boolean(response.enabled));
      }
      toast.success(t(enabled ? 'aiAutoReplyEnabled' : 'aiAutoReplyDisabled'));
    } catch (error) {
      const message = typeof error.response?.data === 'string'
        ? error.response.data
        : error.response?.data?.error || t('aiAutoReplyUpdateFailed');
      toast.error(message);
    } finally {
      setIsUpdatingAIAutoReply(false);
    }
  };

  const applyPinUpdate = (message) => {
    if (!message.message_id) return;
    setMessages((previous) => previous.map((item) => item.id === message.message_id
      ? { ...item, isPinned: Boolean(message.is_pinned) }
      : item));
  };

  const appendCallEventMessage = (message) => {
    const isFromCurrentUser = String(message.sender_id || '') === String(currentUserRef.current?.id || '');
    const partnerId = isFromCurrentUser
      ? message.recipient_id
      : message.sender_id;
    const chatMessage = {
      id: message.id,
      sender: isFromCurrentUser ? 'me' : 'partner',
      text: message.content || message.text || '',
      messageKind: message.message_kind || 'call_event',
      callMode: message.call_mode || 'audio',
      status: message.status || 'sent',
      time: formatChatTimestamp(message.created_at || Date.now())
    };

    if (String(activeChatRef.current?.id || '') === String(partnerId || '')) {
      setMessages((previous) => previous.some((item) => item.id === chatMessage.id)
        ? previous
        : [...previous, chatMessage]);
    }
    setConversations((previous) => {
      const exists = previous.some((chat) => chat.id === partnerId);
      if (!exists) return previous;
      return previous.map((chat) => chat.id === partnerId
        ? { ...chat, lastMessage: chatMessage.text, timestamp: chatMessage.time }
        : chat);
    });
  };

  const recordCallEvent = async (targetId, event, mode) => {
    const message = await chatService.recordDirectCallEvent(targetId, event, mode);
    appendCallEventMessage(message);
    return message;
  };

  const sendCallSignal = (type, targetId, extra = {}) => {
    const payload = {
      type,
      target_id: targetId,
      from: currentUserRef.current?.id,
      ...extra
    };
    const socket = [socketRef.current, notificationSocketRef.current]
      .find((candidate) => candidate?.readyState === WebSocket.OPEN);
    if (!socket) throw new Error('Call signaling is not connected');
    socket.send(JSON.stringify(payload));
  };

  const clearCallTimeout = () => {
    if (callTimeoutRef.current) {
      clearTimeout(callTimeoutRef.current);
      callTimeoutRef.current = null;
    }
  };

  const receiveIncomingCall = (incoming) => {
    const callerId = incoming.from || incoming.sender_id;
    if (!callerId || callerId === currentUserRef.current?.id || !incoming.room_id) return;
    if (incoming.room_id !== getPrivateCallRoomId(callerId, currentUserRef.current?.id)) return;
    if (isInCallRef.current || outgoingCallRef.current) {
      try {
        sendCallSignal('call_rejected', callerId, {
          room_id: incoming.room_id,
          reason: 'busy'
        });
      } catch (error) {
        console.warn('Could not decline a call while busy:', error);
      }
      return;
    }
    if (lastIncomingCallRef.current === incoming.room_id) return;

    lastIncomingCallRef.current = incoming.room_id;
    const caller = conversationsRef.current.find((chat) => chat.id === callerId);
    setActiveChat((current) => current?.id === callerId ? current : {
      id: callerId,
      type: 'dm',
      name: incoming.from_name || incoming.sender_name || caller?.name || t('caller'),
      avatar: caller?.avatar || '',
      lifetimeSpend: caller?.lifetimeSpend || 0,
      flagged: caller?.flagged || false,
      bio: caller?.bio || ''
    });
    setIncomingCallData({
      fromId: callerId,
      fromName: incoming.from_name || incoming.sender_name || caller?.name || t('caller'),
      roomId: incoming.room_id,
      mode: incoming.mode === 'audio' ? 'audio' : 'video'
    });
  };

  const handleCallAnswered = (incoming) => {
    const pending = outgoingCallRef.current;
    const senderId = incoming.sender_id || incoming.from;
    if (!pending || pending.roomId !== incoming.room_id || senderId !== pending.targetId) return;
    clearCallTimeout();
    outgoingCallRef.current = null;
    setOutgoingCallData(null);
    setCallToken(pending.token);
    setCallMode(pending.mode);
    setCallRoomId(pending.roomId);
    setActiveCallPeerId(pending.targetId);
    setIsInCall(true);
    setCallStartedAt(Date.now());
    recordCallEvent(pending.targetId, 'connected', pending.mode)
      .catch((error) => {
        console.error('Could not save call history:', error);
        toast.error(t('callHistorySaveFailed'));
      });
    ensureAudioPlayback();
  };

  const handleCallRejected = (incoming) => {
    const pending = outgoingCallRef.current;
    const senderId = incoming.sender_id || incoming.from;
    if (!pending || pending.roomId !== incoming.room_id || senderId !== pending.targetId) return;
    clearCallTimeout();
    outgoingCallRef.current = null;
    setOutgoingCallData(null);
    setCallToken('');
    setCallStartedAt(null);
    setCallRoomId('');
    setActiveCallPeerId('');
    try { localStorage.removeItem('chattie.activeCall'); } catch (error) {
      console.warn('Could not clear active call state:', error);
    }
    stopRingtone();
    toast.error(incoming.reason === 'busy' ? t('otherCallBusy') : t('callRejectedInbox'));
  };

  const finishCallFromSignal = (incoming) => {
    const senderId = incoming.sender_id || incoming.from;
    if (!callRoomRef.current || incoming.room_id !== callRoomRef.current ||
      senderId !== activeCallPeerRef.current) return;
    pendingAnswerRef.current = null;
    callConnectedRef.current = false;
    endingCallRef.current = '';
    setIsInCall(false);
    setCallToken('');
    setCallStartedAt(null);
    setCallElapsedSec(0);
    setCallRoomId('');
    setActiveCallPeerId('');
  };

  const handleCallSignal = (incoming) => {
    if (incoming.type === 'incoming_call') {
      receiveIncomingCall(incoming);
    } else if (incoming.type === 'call_answered') {
      handleCallAnswered(incoming);
    } else if (incoming.type === 'call_rejected') {
      handleCallRejected(incoming);
    } else if (incoming.type === 'call_ended') {
      finishCallFromSignal(incoming);
    } else if (incoming.type === 'call_cancelled') {
      if (incomingCallRef.current?.roomId === incoming.room_id &&
        (incoming.sender_id || incoming.from) === incomingCallRef.current.fromId) {
        setIncomingCallData(null);
        lastIncomingCallRef.current = null;
        stopRingtone();
      }
    }
  };
  
  const [contextMenuTarget, setContextMenuTarget] = useState(null);
  const [showDeleteModal, setShowDeleteModal] = useState(null);
  
  const [focusedIndex, setFocusedIndex] = useState(-1);
  const listRef = useRef(null);

  const formatChatTimestamp = (value) => {
    if (!value) return '';
    const date = value instanceof Date ? value : new Date(value);
    if (Number.isNaN(date.getTime())) return String(value);
    return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  };

  const parseMessageContent = (text = '') => {
    if (typeof text !== 'string') return { quoted: null, text: '' };
    const match = text.match(/^\[REPLY\]([\s\S]*?)\[\/REPLY\]([\s\S]*)$/i);
    if (!match) return { quoted: null, text: text.trim() };
    return {
      quoted: match[1].trim() || null,
      text: (match[2] || '').trim()
    };
  };

  const getPresenceText = (status) => {
    if (status === 'online' || status === 'active') return t('activeNow');
    if (status === 'away') return t('away');
    return t('offline');
  };

  // ============================================================================
  // EFFECTS & DATA FETCHING
  // ============================================================================
  const fetchInboxData = async ({ silent = false } = {}) => {
    if (!silent) setIsLoading(true);
    try {
      const [inboxRes, matchesRes] = await Promise.allSettled([
        chatService.getInbox(),
        discoveryService.getMatches()
      ]);
      
      let matchesList = [];
      if (matchesRes.status === 'fulfilled') {
        const matchData = matchesRes.value;
        matchesList = Array.isArray(matchData) ? matchData : (matchData?.matches || matchData?.data || []);
        setNewMatches(matchesList);
      }

      if (inboxRes.status === 'fulfilled') {
        const inboxData = inboxRes.value || [];
        const formatted = inboxData.map(chat => {
          const partnerId = chat.partner_id || chat.id;
          const matchRecord = matchesList.find(m => (m.id || m.user_id) === partnerId);

          let finalName = chat.name || chat.partner_name || t('unknownUser');
          if (finalName === 'Unknown' || finalName === 'Unknown User' || finalName === t('unknownUser')) {
            finalName = matchRecord?.name || matchRecord?.display_name || finalName;
          }

          let finalAvatar = chat.avatar || chat.avatar_url || chat.primary_image || chat.primaryImage || '';
          if (!finalAvatar) {
            finalAvatar = matchRecord?.avatar || matchRecord?.avatar_url || matchRecord?.primary_image || matchRecord?.primaryImage || '';
          }
          finalAvatar = normalizeMediaUrl(finalAvatar);

          return {
            id: chat.type === 'room' ? chat.room_id : partnerId,
            type: chat.type || 'dm',
            name: finalName,
            avatar: finalAvatar,
            lastMessage: chat.last_message || chat.content || t('noMessagesYet'),
            timestamp: chat.last_message_time || chat.created_at
              ? new Date(chat.last_message_time || chat.created_at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) 
              : t('justNow'),
            unreadCount: Number(chat.unread_count ?? chat.unreadCount ?? 0),
            missedCallCount: Number(chat.missed_call_count ?? chat.missedCallCount ?? 0),
            isTyping: false,
            status: chat.status || 'offline',
            isMuted: chat.is_muted || false,
            lifetimeSpend: Number(chat.lifetime_spend ?? chat.lifetimeSpend ?? 0),
            flagged: chat.flagged || false,
            subscriptionTier: chat.subscription_tier || chat.subscriptionTier || '',
            isPremium: Boolean(chat.is_premium ?? chat.isPremium),
            bio: chat.bio || ''
          };
        });
        setConversations(formatted);
      }
    } catch (error) {
      console.error("Failed to load inbox data:", error);
    } finally {
      if (!silent) setIsLoading(false);
    }
  };

  useEffect(() => {
    fetchInboxData();
  }, []);

  useEffect(() => {
    const refreshInbox = () => {
      if (document.visibilityState === 'visible') fetchInboxData({ silent: true });
    };
    const intervalId = window.setInterval(refreshInbox, 30000);
    document.addEventListener('visibilitychange', refreshInbox);
    return () => {
      window.clearInterval(intervalId);
      document.removeEventListener('visibilitychange', refreshInbox);
    };
  }, []);

  useEffect(() => {
    const selectedUserId = location.state?.selectedUserId;
    if (!selectedUserId || isLoading) return;

    const existing = conversations.find((chat) => chat.id === selectedUserId);
    const match = newMatches.find((item) => (item.id || item.user_id) === selectedUserId);
    setActiveChat(existing || {
      id: selectedUserId,
      type: 'dm',
      name: location.state?.selectedMatchName || match?.name || match?.display_name || t('matchedUser'),
      avatar: match?.avatar || match?.avatar_url || match?.primary_image || match?.primaryImage || '',
      lifetimeSpend: match?.lifetime_spend || match?.lifetimeSpend || 0,
      flagged: false,
      subscriptionTier: match?.subscription_tier || match?.subscriptionTier || '',
      isPremium: Boolean(match?.is_premium ?? match?.isPremium),
      bio: ''
    });
  }, [conversations, isLoading, location.state, newMatches, t]);

  useEffect(() => {
    if (!showMediaVault) return;
    fetchVaultImages();
  }, [showMediaVault]);

  // ============================================================================
  // WEBSOCKET SETUP WHEN ACTIVE CHAT OPENS (ROBUST BACKOFF)
  // ============================================================================
  useEffect(() => {
    let disposed = false;
    const chatSockets = new Set();
    if (typingTimeoutRef.current) {
      clearTimeout(typingTimeoutRef.current);
      typingTimeoutRef.current = null;
    }
    setIsPartnerTyping(false);
    setPartnerPresence(activeChat?.status === 'online' ? 'online' : 'offline');
    setFirstUnreadId(null);
    setReplyingTo(null);
    activeChatRef.current = activeChat;

    if (!activeChat) {
      if (socketRef.current) {
        // CLEAN DISCONNECT: Sends code 1000 to backend so it doesn't log 1005 errors
        socketRef.current.close(1000, "User left chat");
        socketRef.current = null;
      }
      setIsInCall(false);
      setCallToken("");
      return;
    }

    const connectWsForChat = () => {
      socketMetaRef.current.manuallyClosed = false;

      const doConnect = () => {
        if (disposed) return;
        let token = appToken || '';
        try {
          const stored = localStorage.getItem('chattie-session-storage');
          if (!token && stored) token = JSON.parse(stored)?.state?.token || '';
        } catch (e) {}

        const cleanToken = token.startsWith('Bearer ') ? token.slice(7) : token;
        const shouldUseRoom = activeChatRef.current?.type === 'room';
        const chatTarget = activeChatRef.current?.id;
        
        // USE ROBUST URL BUILDER
        const wsUrl = `${WEBSOCKET_URL}?${shouldUseRoom ? `room_id=${chatTarget}` : `target_id=${chatTarget}`}&token=${encodeURIComponent(cleanToken)}`;

        try {
          const ws = new WebSocket(wsUrl);
          chatSockets.add(ws);
          socketRef.current = ws;

          ws.onopen = () => {
            if (disposed) {
              ws.close(1000, "Chat view closed");
              return;
            }
            socketMetaRef.current.reconnectAttempts = 0;
            const presencePayload = activeChatRef.current?.type === 'room'
              ? { type: 'presence', status: 'online', room_id: activeChatRef.current.id }
              : { type: 'presence', status: 'online', target_id: activeChatRef.current?.id };
            try { ws.send(JSON.stringify(presencePayload)); } catch (e) {}
            
            if (activeChatRef.current?.type === 'dm') {
              try { apiClient.patch(`/chats/${activeChatRef.current.id}/read`).catch(()=>{}); } catch(e){}
              try { ws.send(JSON.stringify({ type: 'read_receipt', target_id: activeChatRef.current.id })); } catch(e){}
            }
          };

          ws.onmessage = (event) => {
            if (disposed) return;
            try {
              const incoming = JSON.parse(event.data);

              if (incoming.type === 'mark_read' || incoming.type === 'read_receipt') {
                setMessages(prev => prev.map(msg => msg.sender === 'me' ? { ...msg, status: 'read' } : msg));
                return;
              }
              if (incoming.type === 'delivery_receipt') {
                const messageId = incoming.message_id || incoming.id;
                setMessages((previous) => previous.map((message) => message.id === messageId && message.status !== 'read'
                  ? { ...message, status: 'delivered' }
                  : message));
                return;
              }

              if (incoming.type === 'presence') {
                const isMatching = incoming.target_id === activeChatRef.current?.id || incoming.room_id === activeChatRef.current?.id;
                if (isMatching) {
                  setPartnerPresence(incoming.status === 'online' ? 'online' : incoming.status === 'away' ? 'away' : 'offline');
                }
                return;
              }

              if (incoming.type === 'typing' || incoming.type === 'stop_typing') {
                const senderId = incoming.sender_id || incoming.from;
                if (senderId === activeChatRef.current?.id) {
                  if (typingTimeoutRef.current) clearTimeout(typingTimeoutRef.current);
                  if (incoming.type === 'stop_typing') {
                    typingTimeoutRef.current = null;
                    setIsPartnerTyping(false);
                  } else {
                    setIsPartnerTyping(true);
                    typingTimeoutRef.current = window.setTimeout(() => {
                      typingTimeoutRef.current = null;
                      setIsPartnerTyping(false);
                    }, 3000);
                  }
                }
                return;
              }

              if (['incoming_call', 'call_answered', 'call_rejected', 'call_ended', 'call_cancelled'].includes(incoming.type)) {
                handleCallSignal(incoming);
                return;
              }

              if (incoming.type === 'error') {
                const pendingTimeout = pendingMessageTimeoutsRef.current.get(incoming.client_message_id);
                if (pendingTimeout) {
                  window.clearTimeout(pendingTimeout);
                  pendingMessageTimeoutsRef.current.delete(incoming.client_message_id);
                }
                if (incoming.client_message_id) {
                  setMessages((previous) => previous.map((message) =>
                    message.id === incoming.client_message_id
                      ? { ...message, status: 'failed' }
                      : message));
                }
                toast.error(incoming.reason || t('sendMessageFailed'));
                return;
              }

              if (incoming.type === 'chat' && incoming.message_kind === 'call_event') {
                appendCallEventMessage(incoming);
                return;
              }
              if (incoming.type === 'chat' &&
                !String(incoming.content || incoming.text || '').trim() &&
                !String(incoming.media || incoming.media_url || '').trim()) return;
              if (incoming.client_message_id) {
                const pendingTimeout = pendingMessageTimeoutsRef.current.get(incoming.client_message_id);
                if (pendingTimeout) {
                  window.clearTimeout(pendingTimeout);
                  pendingMessageTimeoutsRef.current.delete(incoming.client_message_id);
                }
              }
              if (incoming.type === 'pin_update') {
                applyPinUpdate(incoming);
                return;
              }
              if (incoming.type !== 'chat') return;

              const newMsg = {
                id: incoming.id || Date.now().toString(),
                sender: String(incoming.sender_id || '') === String(activeChatRef.current?.id) ? 'partner' : 'me',
                text: incoming.content || incoming.text || '',
                media: normalizeMediaUrl(incoming.media) || null,
                messageKind: incoming.message_kind || incoming.messageKind || 'chat',
                nsfw: incoming.nsfw || incoming.is_flagged || incoming.flagged || false,
                flagged: incoming.flagged || incoming.is_flagged || incoming.isFlagged || false,
                isPinned: incoming.is_pinned || false,
                isAIGenerated: Boolean(incoming.is_ai_generated),
                callMode: incoming.call_mode || '',
                status: incoming.status || 'sent',
                time: new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
              };
              setConversations((previous) => previous.map((chat) => chat.id === activeChatRef.current?.id
                ? { ...chat, lastMessage: newMsg.text || (newMsg.media ? t('attachment') : chat.lastMessage), timestamp: newMsg.time }
                : chat));
              setMessages(prev => {
                if (prev.some(m => m.id === newMsg.id)) return prev;
                const optimisticIndex = incoming.client_message_id
                  ? prev.findIndex(message => message.id === incoming.client_message_id)
                  : -1;
                if (optimisticIndex >= 0) {
                  const next = [...prev];
                  next[optimisticIndex] = { ...next[optimisticIndex], ...newMsg, status: 'delivered' };
                  return next;
                }
                const next = [...prev, newMsg];
                if (activeChatRef.current?.type === 'dm' &&
                  String(incoming.sender_id || '') === String(activeChatRef.current?.id)) {
                  try {
                    socketRef.current?.send(JSON.stringify({
                      type: 'delivered_receipt',
                      target_id: incoming.sender_id,
                      message_id: newMsg.id
                    }));
                  } catch (error) {
                    console.warn('Could not acknowledge message delivery:', error);
                  }
                  setTimeout(() => {
                    if (socketRef.current && socketRef.current.readyState === WebSocket.OPEN) {
                      try { socketRef.current.send(JSON.stringify({ type: 'read_receipt', target_id: activeChatRef.current.id })); } catch (e) {}
                    }
                  }, 150);
                }
                return next;
              });
            } catch (e) {}
          };

          ws.onclose = () => {
            chatSockets.delete(ws);
            if (socketRef.current === ws) socketRef.current = null;
            if (disposed || socketMetaRef.current.manuallyClosed) return;
            socketMetaRef.current.reconnectAttempts = (socketMetaRef.current.reconnectAttempts || 0) + 1;
            const attempt = socketMetaRef.current.reconnectAttempts;
            const delay = Math.min(30000, Math.pow(2, attempt) * 500);
            if (socketMetaRef.current.reconnectTimer) clearTimeout(socketMetaRef.current.reconnectTimer);
            socketMetaRef.current.reconnectTimer = setTimeout(doConnect, delay);
          };
        } catch (e) {
          socketMetaRef.current.reconnectAttempts = (socketMetaRef.current.reconnectAttempts || 0) + 1;
          const attempt = socketMetaRef.current.reconnectAttempts;
          const delay = Math.min(30000, Math.pow(2, attempt) * 500);
          socketMetaRef.current.reconnectTimer = setTimeout(doConnect, delay);
        }
      };

      doConnect();
    };

    const loadChatHistoryAndConnect = async () => {
      try {
        const history = await chatService.getChatHistory(activeChat.id, activeChat.type || 'dm');
        const formatted = (Array.isArray(history) ? history : [])
          .filter((msg) => (msg.message_kind || msg.messageKind) === 'call_event' ||
            String(msg.content || msg.text || '').trim() ||
            String(msg.media || msg.media_url || '').trim())
          .map(msg => ({
          id: msg.id || Math.random().toString(),
          sender: (String(msg.sender_id || '') === String(activeChat.id) || msg.sender === 'partner') ? 'partner' : 'me',
          text: msg.content || msg.text || '',
          media: normalizeMediaUrl(msg.media || msg.media_url) || null,
          nsfw: msg.nsfw || msg.is_flagged || msg.isFlagged || false,
          flagged: msg.flagged || msg.is_flagged || msg.isFlagged || false,
          isPinned: msg.is_pinned || false,
          isAIGenerated: Boolean(msg.is_ai_generated),
          messageKind: msg.message_kind || msg.messageKind || 'chat',
          callMode: msg.call_mode || '',
          status: (msg.status || (msg.read === false ? 'unread' : undefined)) || 'delivered',
          time: formatChatTimestamp(msg.created_at || msg.timestamp || msg.createdAt || msg.sent_at || Date.now()) || t('justNow')
        }));
        const initialMessages = formatted;
        setMessages(initialMessages);
        const firstUnread = initialMessages.find(m => m.unread || m.is_unread || m.status === 'unread')
          || (activeChat?.unreadCount > 0 ? initialMessages.filter(m => m.sender === 'partner')[Math.max(0, initialMessages.filter(m => m.sender === 'partner').length - activeChat.unreadCount)] : null);
        setFirstUnreadId(firstUnread?.id || null);
      } catch (err) {
        setMessages([]);
      }

      connectWsForChat();
    };

    loadChatHistoryAndConnect();

    return () => {
      disposed = true;
      if (typingTimeoutRef.current) clearTimeout(typingTimeoutRef.current);
      typingTimeoutRef.current = null;
      try {
        socketMetaRef.current.manuallyClosed = true;
        if (socketMetaRef.current.reconnectTimer) { clearTimeout(socketMetaRef.current.reconnectTimer); socketMetaRef.current.reconnectTimer = null; }
        if (socketRef.current && socketRef.current.readyState === WebSocket.OPEN) {
          const presencePayload = activeChat && activeChat.type === 'room'
            ? { type: 'presence', status: 'offline', room_id: activeChat.id }
            : { type: 'presence', status: 'offline', target_id: activeChat?.id };
          try { socketRef.current.send(JSON.stringify(presencePayload)); } catch(e){}
        }
      } catch (e) {}
      // CLEAN DISCONNECT
      chatSockets.forEach((ws) => {
        if (ws.readyState === WebSocket.CONNECTING) {
          ws.onopen = () => ws.close(1000, "Intentional disconnect");
        } else if (ws.readyState === WebSocket.OPEN) {
          ws.close(1000, "Intentional disconnect");
        }
      });
      if (socketRef.current && chatSockets.has(socketRef.current)) socketRef.current = null;
    };
  }, [activeChat, appToken, t]);

  // ============================================================================
  // GLOBAL NOTIFICATION SOCKET (WITH EXPONENTIAL BACKOFF)
  // ============================================================================
  useEffect(() => {
    let disposed = false;
    let reconnectTimer;
    let activeToken = appToken;
    if (!activeToken) {
      try {
        const stored = localStorage.getItem('chattie-session-storage');
        if (stored) activeToken = JSON.parse(stored)?.state?.token || '';
      } catch (e) {}
    }

    if (!activeToken) return;

    const connectGlobalNotifications = () => {
      if (disposed) return;
      notificationIntentionalClose.current = false;
      const cleanToken = activeToken.startsWith('Bearer ') ? activeToken.slice(7) : activeToken;
      
      // USE ROBUST URL BUILDER
      const notifyUrl = `${WEBSOCKET_URL}?token=${encodeURIComponent(cleanToken)}`;

      try {
        const nws = new WebSocket(notifyUrl);
        notificationSocketRef.current = nws;

        nws.onopen = () => {
          if (disposed) {
            nws.close(1000, "Notifications view closed");
            return;
          }
          notificationReconnectAttempts.current = 0;
          console.log('✅ Global Notification Socket Connected');
        };

        nws.onmessage = (ev) => {
          if (disposed) return;
          try {
            const incoming = JSON.parse(ev.data);
            if (['incoming_call', 'call_answered', 'call_rejected', 'call_ended', 'call_cancelled'].includes(incoming.type)) {
              handleCallSignal(incoming);
              return;
            }
            if (incoming.type === 'chat' && incoming.message_kind === 'call_event') {
              appendCallEventMessage(incoming);
              return;
            }
            if (incoming.type === 'pin_update') {
              applyPinUpdate(incoming);
              return;
            }
          } catch (e) {}
        };

        nws.onclose = () => {
          if (disposed || notificationIntentionalClose.current) return;
          // Exponential backoff for notification socket
          const attempt = notificationReconnectAttempts.current;
          const delay = Math.min(30000, Math.pow(2, attempt) * 1000);
          notificationReconnectAttempts.current += 1;
          reconnectTimer = setTimeout(connectGlobalNotifications, delay);
        };
      } catch (e) {
        // Fallback retry
        reconnectTimer = setTimeout(connectGlobalNotifications, 2000);
      }
    };

    connectGlobalNotifications();

    return () => {
      disposed = true;
      if (reconnectTimer) clearTimeout(reconnectTimer);
      notificationIntentionalClose.current = true;
      if (notificationSocketRef.current) {
        const ws = notificationSocketRef.current;
        if (ws.readyState === WebSocket.CONNECTING) {
          ws.onopen = () => ws.close(1000, "Intentional disconnect");
        } else if (ws.readyState === WebSocket.OPEN) {
          try { ws.close(1000, "Intentional disconnect"); } catch (e) {}
        }
        notificationSocketRef.current = null;
      }
    };
  }, [appToken, currentUser?.id, t]);

  // A LiveKit room cannot be resumed from a saved token after a page reload.
  useEffect(() => {
    try {
      localStorage.removeItem('chattie.activeCall');
    } catch (error) {
      console.warn('Could not clear stale call state:', error);
    }
  }, []);

  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages, attachedMedia]);

  useEffect(() => {
    if (!isInCall || !callStartedAt) {
      setCallElapsedSec(0);
      return;
    }
    const id = setInterval(() => {
      setCallElapsedSec(Math.floor((Date.now() - callStartedAt) / 1000));
    }, 1000);
    return () => clearInterval(id);
  }, [isInCall, callStartedAt]);

  useEffect(() => {
    if (incomingCallData) playRingtone();
    else stopRingtone();
    return () => stopRingtone();
  }, [incomingCallData]);

  useEffect(() => {
    if (isInCall) {
      stopRingtone();
      setIncomingCallData(null);
    }
  }, [isInCall]);

  // ============================================================================
  // CALL HANDLERS
  // ============================================================================
  const startCall = async (mode = 'video') => {
    if (!activeChat?.id || isInCall || outgoingCallData) return;
    endingCallRef.current = '';
    pendingAnswerRef.current = null;
    callConnectedRef.current = false;
    setCallMode(mode);
    setIsConnectingCall(true);
    try {
      const res = await apiClient.post(`/chats/${activeChat.id}/voice-token`, {
        participant_name: currentUser?.name || 'Host'
      });
      if (!res?.data?.token || !res.data.room_id) throw new Error('No direct call token was returned');
      const roomId = res.data.room_id;
      if (roomId !== getPrivateCallRoomId(activeChat.id, currentUserRef.current?.id)) {
        throw new Error('The call token returned an unexpected room');
      }

      outgoingCallRef.current = {
        roomId,
        mode,
        token: res.data.token,
        targetId: activeChat.id,
        targetName: activeChat.name
      };
      setOutgoingCallData(outgoingCallRef.current);
      recordCallEvent(activeChat.id, 'started', mode).catch((error) => {
        console.error('Could not save call history:', error);
        toast.error(t('callHistorySaveFailedStarted'));
      });
      sendCallSignal('incoming_call', activeChat.id, {
        from_name: currentUser?.name || 'Caller',
        room_id: roomId,
        mode
      });
      clearCallTimeout();
      callTimeoutRef.current = window.setTimeout(() => {
        const pending = outgoingCallRef.current;
        if (!pending || pending.roomId !== roomId) return;
        outgoingCallRef.current = null;
        setOutgoingCallData(null);
        try {
          sendCallSignal('call_cancelled', activeChat.id, { room_id: roomId });
        } catch (error) {
          console.warn('Could not send call timeout signal:', error);
        }
        recordCallEvent(activeChat.id, 'no_answer', mode).catch((error) => {
          console.error('Could not save unanswered call history:', error);
          toast.error(t('unansweredCallHistoryFailed'));
        });
        toast.info(t('callUnanswered', { name: activeChat.name }));
      }, 45000);
    } catch (err) {
      outgoingCallRef.current = null;
      setOutgoingCallData(null);
      clearCallTimeout();
      console.error('Failed to start private call:', err);
      toast.error(t('secureCallFailedInbox'));
    } finally {
      setIsConnectingCall(false);
    }
  };

  const endCall = () => {
    const peerId = activeCallPeerId || activeChatRef.current?.id;
    const mode = callMode;
    const roomId = callRoomRef.current;
    if (!roomId || endingCallRef.current === roomId) return;
    endingCallRef.current = roomId;
    const pendingAnswer = pendingAnswerRef.current;
    pendingAnswerRef.current = null;
    callConnectedRef.current = false;
    if (pendingAnswer) {
      try {
        sendCallSignal('call_rejected', pendingAnswer.fromId, {
          room_id: roomId,
          reason: 'connection_failed'
        });
      } catch (error) {
        console.warn('Could not notify the caller that the connection was cancelled:', error);
      }
    } else if (peerId) {
      recordCallEvent(peerId, 'ended', mode).catch((error) => {
        console.error('Could not save ended call history:', error);
        toast.error(t('endedCallHistoryFailed'));
      });
      try {
        sendCallSignal('call_ended', peerId, { room_id: roomId });
      } catch (error) {
        console.warn('Could not notify the other participant that the call ended:', error);
      }
    }
    clearCallTimeout();
    outgoingCallRef.current = null;
    setOutgoingCallData(null);
    setIsInCall(false);
    setCallToken("");
    setCallStartedAt(null);
    setCallElapsedSec(0);
    setCallRoomId('');
    setActiveCallPeerId('');
  };

  const acceptCall = async () => {
    const incoming = incomingCallRef.current;
    if (!incoming || isConnectingCall) return;
    const mode = incoming.mode || 'video';
    setCallMode(mode);
    stopRingtone();
    setIsConnectingCall(true);
    try {
      const res = await apiClient.post(`/chats/${incoming.fromId}/voice-token`, {
        participant_name: currentUser?.name || 'Guest'
      });
      if (!res?.data?.token || res.data.room_id !== incoming.roomId) {
        throw new Error('The caller token did not match the requested room');
      }
      endingCallRef.current = '';
      callConnectedRef.current = false;
      pendingAnswerRef.current = incoming;
      setCallToken(res.data.token);
      setIsInCall(true);
      setCallStartedAt(null);
      setCallRoomId(incoming.roomId);
      setActiveCallPeerId(incoming.fromId);
      stopRingtone();
      setIncomingCallData(null);
      lastIncomingCallRef.current = null;
      await ensureAudioPlayback();
    } catch (err) {
      console.error('Failed to accept private call:', err);
      toast.error(t('joinCallFailedInbox'));
    } finally {
      setIsConnectingCall(false);
    }
  };

  const handleCallConnected = () => {
    if (callConnectedRef.current) return;
    const pending = pendingAnswerRef.current;
    if (pending) {
      try {
        sendCallSignal('call_answered', pending.fromId, { room_id: pending.roomId });
      } catch (error) {
        console.error('Could not confirm the connected call:', error);
        toast.error(t('callConnectionFailed'));
        endCall();
        return;
      }
      pendingAnswerRef.current = null;
    }
    callConnectedRef.current = true;
    setCallStartedAt((startedAt) => startedAt || Date.now());
    toast.success(t('callConnected', { type: t(callMode === 'video' ? 'video' : 'audio') }));
  };

  const handleCallConnectionError = (error) => {
    console.error('Private LiveKit call failed:', error);
    if (pendingAnswerRef.current) {
      const pending = pendingAnswerRef.current;
      pendingAnswerRef.current = null;
      try {
        sendCallSignal('call_rejected', pending.fromId, {
          room_id: pending.roomId,
          reason: 'connection_failed'
        });
      } catch (signalError) {
        console.warn('Could not notify the caller about the failed connection:', signalError);
      }
      endingCallRef.current = '';
      callConnectedRef.current = false;
      setIsInCall(false);
      setCallToken('');
      setCallStartedAt(null);
      setCallElapsedSec(0);
      setCallRoomId('');
      setActiveCallPeerId('');
    } else {
      endCall();
    }
    toast.error(error.message || t('callConnectionFailed'));
  };

  const rejectCall = (reason = 'rejected') => {
    const incoming = incomingCallRef.current;
    if (!incoming) return;
    const event = reason === 'rejected' ? 'declined' : 'missed';
    recordCallEvent(incoming.fromId, event, incoming.mode || 'audio')
      .catch((error) => {
        console.error('Could not save declined call history:', error);
        toast.error(event === 'declined' ? t('declinedCallHistoryFailed') : t('missedCallHistoryFailed'));
      });
    try {
      sendCallSignal('call_rejected', incoming.fromId, {
        room_id: incoming.roomId,
        reason
      });
    } catch (error) {
      console.error('Could not notify the caller that the call was declined:', error);
      toast.error(t('declineNoticeFailed'));
    }
    setIncomingCallData(null);
    lastIncomingCallRef.current = null;
    stopRingtone();
  };

  const reconnectCall = (mode = 'audio') => {
    if (!activeChat?.id) return;
    startCall(mode);
  };

  const ensureAudioPlayback = async () => {
    try {
      const AC = window.AudioContext || window.webkitAudioContext;
      if (!AC) return;
      if (!audioCtxRef.current) audioCtxRef.current = new AC();
      if (audioCtxRef.current.state === 'suspended') await audioCtxRef.current.resume();
    } catch (e) {}
  };

  // ============================================================================
  // DATA PROCESSING & ACTIONS
  // ============================================================================
  const processedConversations = useMemo(() => {
    let result = [...conversations];
    if (activeTab === 'Unread') result = result.filter(c => c.unreadCount > 0);
    if (searchQuery.trim()) {
      const q = searchQuery.toLowerCase();
      result = result.filter(c => c.name.toLowerCase().includes(q) || c.lastMessage.toLowerCase().includes(q));
    }
    return result;
  }, [conversations, searchQuery, activeTab]);

  const pinnedMessages = useMemo(
    () => messages.filter((message) => message.isPinned),
    [messages]
  );
  const latestPinnedMessage = pinnedMessages[pinnedMessages.length - 1];

  const toggleDirectMessagePin = async (message) => {
    if (!activeChat?.id || !message?.id || pinningMessageId) return;
    const pinned = !message.isPinned;
    setPinningMessageId(message.id);
    try {
      await chatService.pinDirectMessage(activeChat.id, message.id, pinned);
      setMessages((previous) => previous.map((item) => item.id === message.id
        ? { ...item, isPinned: pinned }
        : item));
      toast.success(t(pinned ? 'messagePinned' : 'messageUnpinned'));
    } catch (error) {
      console.error('Failed to update direct message pin:', error);
      toast.error(t('pinUpdateFailed'));
    } finally {
      setPinningMessageId(null);
    }
  };

  const handleOpenChatModal = (id, name, avatar, type = 'dm', extraData = {}) => {
    if (!id) return;
    setContextMenuTarget(null);
    setActiveChat({
      id,
      type,
      name: name || t('tierUser'),
      avatar: avatar || '',
      lifetimeSpend: extraData.lifetimeSpend || extraData.lifetime_spend || 0,
      subscriptionTier: extraData.subscriptionTier || extraData.subscription_tier || '',
      isPremium: Boolean(extraData.isPremium ?? extraData.is_premium),
      flagged: extraData.flagged || false,
      bio: extraData.bio || ''
    });
    setConversations(prev => prev.map(chat => chat.id === id ? { ...chat, unreadCount: 0 } : chat));
  };

  const handleSendMessage = async (overrideText = null) => {
    const textToSend = overrideText !== null ? overrideText : inputText;
    if (!textToSend.trim() && !attachedMedia && !isSending) return;

    if (!socketRef.current || socketRef.current.readyState !== WebSocket.OPEN) {
      toast.error(t('chatOffline'));
      return;
    }

    const isRoomChat = activeChat?.type === 'room';
    const isDmChat = activeChat?.type === 'dm';
    const localMessageId = `local-${Date.now()}-${Math.random()}`;
    const newMsg = {
      id: localMessageId,
      sender: 'me',
      text: textToSend,
      media: attachedMedia,
      messageKind: attachedMediaType?.startsWith('audio/')
        ? 'voice_note'
        : attachedMediaType?.startsWith('video/') ? 'video' : 'chat',
      status: 'sending',
      time: new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
    };
    setMessages(prev => [...prev, newMsg]);
    setIsSending(true);
    const sendPayload = async () => {
      if (attachedFile && !attachedMedia) {
        try { await uploadChatFile(attachedFile); } 
        catch (e) { toast.error(t('uploadFailed')); setIsSending(false); return; }
      }

      const payload = {
        client_message_id: localMessageId,
        room_id: isRoomChat ? activeChat.id : "",
        recipient_id: isDmChat ? activeChat.id : "",
        target_id: isDmChat ? activeChat.id : "",
        content: textToSend,
        text: textToSend,
        reply_to_id: replyingTo?.id,
        media: attachedMedia,
        message_kind: attachedMediaType?.startsWith('audio/')
          ? 'voice_note'
          : attachedMediaType?.startsWith('video/') ? 'video' : 'chat'
      };

      try {
        socketRef.current.send(JSON.stringify(payload));
        const ackTimeout = window.setTimeout(() => {
          pendingMessageTimeoutsRef.current.delete(localMessageId);
          setMessages((previous) => previous.map((message) =>
            message.id === localMessageId && message.status === 'sending'
              ? { ...message, status: 'failed' }
              : message));
          toast.error(t('sendMessageFailed'));
        }, 12000);
        pendingMessageTimeoutsRef.current.set(localMessageId, ackTimeout);
      } catch (err) {
        throw err;
      }
    };

    try {
      await sendPayload();
      const previewText = textToSend || (attachedMedia ? t('attachment') : '');
      setConversations((previous) => previous.map((chat) => chat.id === activeChat?.id
        ? { ...chat, lastMessage: previewText, timestamp: newMsg.time, unreadCount: 0 }
        : chat));
      if (overrideText === null) setInputText('');
      setAttachedMedia(null);
      setAttachedFile(null);
      setAttachedMediaMeta(null);
      setAttachedMediaType(null);
      setShowEmojiPicker(false);
      setReplyingTo(null);
    } catch (err) {
      const pendingTimeout = pendingMessageTimeoutsRef.current.get(localMessageId);
      if (pendingTimeout) {
        window.clearTimeout(pendingTimeout);
        pendingMessageTimeoutsRef.current.delete(localMessageId);
      }
      setMessages((previous) => previous.map((message) => message.id === localMessageId
        ? { ...message, status: 'failed' }
        : message));
      toast.error(t('sendMessageFailed'));
    } finally {
      setIsSending(false);
    }
  };

  const fileInputRef = useRef(null);
  const handlePickFileClick = () => fileInputRef.current?.click();
  const uploadChatFile = async (file, expectedChatId = activeChatRef.current?.id) => {
    try {
      setUploadProgress(0);
      const data = await chatService.uploadChatMedia(file, (ev) => {
          if (ev.total) setUploadProgress(Math.round((ev.loaded / ev.total) * 100));
      });
      if (expectedChatId && activeChatRef.current?.id !== expectedChatId) {
        const error = new Error('Inbox conversation changed before the media upload completed.');
        error.code = 'ACTIVE_CHAT_CHANGED';
        throw error;
      }
      const uploadData = data || {};
      const url = uploadData.url || uploadData.media_url || uploadData.path || (uploadData.data && uploadData.data.url) || null;
      if (!url) throw new Error('Chat media upload returned no media URL.');
      setAttachedMedia(url);
      setAttachedMediaMeta(uploadData || null);
      try {
        const inferred = file && file.type ? file.type : (uploadData.type || uploadData.mime_type || null) || (url && url.endsWith('.mp4') ? 'video/mp4' : null);
        setAttachedMediaType(inferred);
      } catch (e) {}

      if (uploadData.nsfw || uploadData.is_flagged) {
        toast.warning(t('mediaFlagged'));
      }

      try {
        setMessages(prev => {
          const out = [...prev];
          for (let i = out.length - 1; i >= 0; i--) {
            const m = out[i];
            if (m && String(m.id).startsWith('local-') && m.sender === 'me' && !m.media) {
              out[i] = { ...m, media: url, nsfw: !!(uploadData.nsfw || uploadData.is_flagged), flagged: !!(uploadData.flagged || uploadData.is_flagged) };
              break;
            }
          }
          return out;
        });
      } catch (e) {}
      return data;
    } catch (err) {
      console.error('uploadChatFile error', err);
      throw err;
    } finally {
      setUploadProgress(0);
    }
  };

  const handleFilePicked = async (e) => {
    const f = e.target.files && e.target.files[0];
    if (!f) return;
    setAttachedFile(f);
    try { setAttachedMediaType(f.type || null); } catch (e) {}
    try {
      await uploadChatFile(f);
      toast.success(t('fileAttached'));
    } catch (e) {
      setAttachedFile(null);
      toast.error(t('fileUploadFailed'));
    }
    try { e.target.value = ''; } catch (e) {}
  };

  useEffect(() => {
    setIsRecordingVoiceNote(false);
    setRecordingSeconds(0);
    return () => {
      const recorder = voiceRecorderRef.current;
      if (recorder && recorder.state !== 'inactive') {
        recorder.ondataavailable = null;
        recorder.onstop = null;
        recorder.onerror = null;
        recorder.stop();
      }
      voiceRecordingRequestRef.current += 1;
      voiceRecorderRef.current = null;
      voiceRecordingChunksRef.current = [];
      voiceRecordingStreamRef.current?.getTracks().forEach((track) => track.stop());
      voiceRecordingStreamRef.current = null;
      if (voiceRecordingTimerRef.current) {
        window.clearInterval(voiceRecordingTimerRef.current);
        voiceRecordingTimerRef.current = null;
      }
      isStartingVoiceRecordingRef.current = false;
      setIsStartingVoiceRecording(false);
      setIsRecordingVoiceNote(false);
      setRecordingSeconds(0);
    };
  }, [activeChat?.id]);

  const startVoiceRecording = async () => {
    if (isStartingVoiceRecordingRef.current || isRecordingVoiceNote || isUploadingVoiceNote) return;
    if (!activeChat?.id) return;
    if (!navigator.mediaDevices?.getUserMedia || typeof window.MediaRecorder === 'undefined') {
      toast.error(t('voiceRecordingUnsupported'));
      return;
    }

    isStartingVoiceRecordingRef.current = true;
    setIsStartingVoiceRecording(true);
    const requestId = ++voiceRecordingRequestRef.current;
    const chatId = activeChat.id;
    let stream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      if (voiceRecordingRequestRef.current !== requestId || activeChatRef.current?.id !== chatId) {
        stream.getTracks().forEach((track) => track.stop());
        return;
      }

      const supportedMimeType = typeof window.MediaRecorder.isTypeSupported === 'function'
        ? [
            'audio/webm;codecs=opus',
            'audio/webm',
            'audio/ogg;codecs=opus',
            'audio/mp4',
        ].find((type) => window.MediaRecorder.isTypeSupported(type))
        : undefined;
      const recorder = supportedMimeType
        ? new window.MediaRecorder(stream, { mimeType: supportedMimeType })
        : new window.MediaRecorder(stream);
      let recordingFailed = false;
      voiceRecordingStreamRef.current = stream;
      voiceRecordingChunksRef.current = [];
      voiceRecorderRef.current = recorder;
      recorder.ondataavailable = (event) => {
        if (event.data.size > 0) voiceRecordingChunksRef.current.push(event.data);
      };
      recorder.onerror = (event) => {
        recordingFailed = true;
        console.error('Private inbox voice recording failed:', event.error);
        toast.error(t('voiceRecordingFailed'));
        if (recorder.state !== 'inactive') recorder.stop();
      };
      recorder.onstop = () => {
        voiceRecorderRef.current = null;
        voiceRecordingChunksRef.current = recordingFailed ? [] : voiceRecordingChunksRef.current;
        stream.getTracks().forEach((track) => track.stop());
        voiceRecordingStreamRef.current = null;
        if (voiceRecordingTimerRef.current) {
          window.clearInterval(voiceRecordingTimerRef.current);
          voiceRecordingTimerRef.current = null;
        }
        setIsRecordingVoiceNote(false);
        setRecordingSeconds(0);
        if (recordingFailed) return;

        const recordingType = recorder.mimeType || supportedMimeType || 'audio/webm';
        const recording = new Blob(voiceRecordingChunksRef.current, { type: recordingType });
        voiceRecordingChunksRef.current = [];
        if (!recording.size) {
          toast.error(t('voiceRecordingEmpty'));
          return;
        }

        const extension = recordingType.includes('ogg')
          ? 'ogg'
          : recordingType.includes('mp4')
            ? 'm4a'
            : 'webm';
        const file = new File([recording], `voice-note-${Date.now()}.${extension}`, { type: recordingType });
        setIsUploadingVoiceNote(true);
        void uploadChatFile(file, chatId)
          .then(() => toast.success(t('fileAttached')))
          .catch((error) => {
            if (error?.code === 'ACTIVE_CHAT_CHANGED') {
              toast.info(t('voiceNoteConversationChanged'));
            } else {
              console.error('Failed to upload private inbox voice note:', error);
              toast.error(t('fileUploadFailed'));
            }
          })
          .finally(() => setIsUploadingVoiceNote(false));
      };

      recorder.start();
      setIsRecordingVoiceNote(true);
      setRecordingSeconds(0);
      voiceRecordingTimerRef.current = window.setInterval(() => {
        setRecordingSeconds((seconds) => seconds + 1);
      }, 1000);
    } catch (error) {
      stream?.getTracks().forEach((track) => track.stop());
      if (voiceRecordingRequestRef.current === requestId) {
        voiceRecorderRef.current = null;
        voiceRecordingChunksRef.current = [];
        voiceRecordingStreamRef.current = null;
        console.error('Could not start private inbox voice recording:', error);
        toast.error(t('microphonePermissionFailed'));
      }
    } finally {
      if (voiceRecordingRequestRef.current === requestId) {
        isStartingVoiceRecordingRef.current = false;
        setIsStartingVoiceRecording(false);
      }
    }
  };

  const stopVoiceRecording = () => {
    const recorder = voiceRecorderRef.current;
    if (recorder && recorder.state !== 'inactive') recorder.stop();
  };

  const handleTyping = (event) => {
    const nextText = event.target.value;
    setInputText(nextText);

    if (!socketRef.current || socketRef.current.readyState !== WebSocket.OPEN) return;
    if (!activeChat?.id) return;

    const now = Date.now();
    if (now - lastTypingTimeRef.current < 1500) return;
    lastTypingTimeRef.current = now;

    const typingPayload = activeChat.type === 'room'
      ? { type: 'typing', room_id: activeChat.id }
      : { type: 'typing', target_id: activeChat.id };

    try { socketRef.current.send(JSON.stringify(typingPayload)); } catch (e) {}
  };

  const handleToggleMute = (chatId) => {
    setConversations(prev => prev.map(chat => chat.id === chatId ? { ...chat, isMuted: !chat.isMuted } : chat));
    setContextMenuTarget(null);
  };

  const handleDeleteChat = async () => {
    if (!showDeleteModal) return;
    try {
      await chatService.deleteChat(showDeleteModal.id, showDeleteModal.type || 'dm');
      setConversations(prev => prev.filter(chat => chat.id !== showDeleteModal.id));
      if (activeChat?.id === showDeleteModal.id) setActiveChat(null);
      setShowDeleteModal(null);
      toast.success(t('conversationDeletedToast'));
    } catch (err) {
      const responseMessage = err?.response?.data?.error || err?.response?.data;
      toast.error(typeof responseMessage === 'string' ? responseMessage : t('deleteConversationFailedToast'));
    }
  };

  const fetchVaultImages = async () => {
    setIsLoadingVault(true);
    try {
        const media = await ChattieService.getMediaVault();
        setVaultImages(media || []);
    } catch (err) {
      console.error("Failed to fetch media vault", err);
    } finally {
      setIsLoadingVault(false);
    }
  };

  const handleUploadMedia = async (file) => {
    if (!file) return;
    setIsLoadingVault(true);
    try {
      await ChattieService.uploadVaultMedia(file);
      await fetchVaultImages();
      toast.success(t('vaultPhotoUploadedToast'));
    } catch (err) {
      toast.error(t('uploadFailedToast'));
    } finally {
      setIsLoadingVault(false);
    }
  };

  const handleBlockUser = async () => {
    if (!activeChat) return;
    try {
      await discoveryService.blockUser(activeChat.id);
      setConversations(prev => prev.filter(chat => chat.id !== activeChat.id));
      if (activeChat?.id) setActiveChat(null);
      setShowBlockModal(false);
      toast.success(t('blockedUser', { name: activeChat.name }));
    } catch (err) {
      toast.error(err.message || t('blockFailedToast'));
    }
  };

  const handleEmojiSelect = (emojiData) => {
    setInputText(prev => prev + emojiData.emoji);
    setShowEmojiPicker(false);
  };

  const handleViewProfile = async () => {
    if (!activeChat?.id) return;
    setProfileImageIndex(0);
    setProfilePreview({ loading: true, profile: null, error: '' });
    try {
      const profile = await discoveryService.getFullProfile(activeChat.id);
      setProfilePreview({ loading: false, profile, error: '' });
    } catch (error) {
      const message = error.response?.data?.error || error.message || t('profileLoadFailed');
      setProfilePreview({ loading: false, profile: null, error: message });
    }
  };

  const totalUnread = conversations.reduce((acc, curr) => acc + curr.unreadCount, 0);

  if (isLoading) {
    return (
      <div className="flex h-full min-h-0 min-w-0 w-full flex-1 flex-col items-center justify-center p-6 text-center bg-black text-zinc-300" style={{ fontFamily: 'Plus Jakarta Sans, sans-serif' }}>
        <ChattieLoader size={76} label={t('loadingConversations')} />
      </div>
    );
  }

  return (
    <div className="private-inbox flex h-full min-h-0 min-w-0 flex-1 flex-col w-full relative overflow-hidden bg-black text-zinc-300" style={{ fontFamily: 'Plus Jakarta Sans, sans-serif' }}>
      
      {/* HEADER */}
      <header className="p-3 md:p-6 shrink-0 flex flex-col gap-4 z-10 bg-zinc-950 border-b-2 border-zinc-800">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-4">
            <div className="hidden h-10 w-10 items-center justify-center border-2 border-zinc-700 bg-black md:flex">
              <MessageSquare className="w-5 h-5 text-yellow-400" />
            </div>
            <div>
              <h1 className="hidden font-black text-xl uppercase tracking-widest text-white md:block md:text-2xl">{t('inbox')}</h1>
              <p className="mt-0 text-[10px] font-bold uppercase tracking-widest text-zinc-500 md:mt-1">
                {totalUnread > 0 ? t('unreadMessages', { count: totalUnread }) : t('caughtUp')}
              </p>
            </div>
          </div>
          <button onClick={fetchInboxData} aria-label={t('refreshInbox')} className="max-md:min-h-11 max-md:min-w-11 p-2.5 border-2 border-zinc-800 bg-black text-zinc-400 hover:border-white hover:text-white transition-colors">
            <RefreshCw className="w-4 h-4" />
          </button>
        </div>

        <div className="relative w-full max-w-xl">
          <Search className="w-4 h-4 absolute left-4 top-1/2 -translate-y-1/2 text-zinc-500" />
          <input 
            type="text" 
            placeholder={t('searchMessages')}
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="max-md:min-h-11 w-full border border-zinc-700 bg-black pl-11 pr-4 py-3 text-base md:text-sm text-white focus:outline-none focus:border-yellow-400 transition-colors placeholder:text-zinc-600"
          />
        </div>
      </header>

      <div className="min-h-0 flex-1 overflow-y-auto flex flex-col bg-black">
        
        {/* NEW MATCHES BAR */}
        {!searchQuery && (
          <div className="shrink-0 pb-2 border-b border-zinc-800 bg-zinc-950">
            <h2 className="text-[10px] font-black px-4 md:px-6 pt-5 pb-3 flex items-center gap-2 tracking-widest uppercase text-zinc-400">
              <Flame className="w-4 h-4 text-yellow-400" /> {t('newMatches')}
            </h2>
            <div className="flex gap-4 overflow-x-auto px-4 pb-2 custom-scrollbar md:gap-5 md:px-6">
              <button type="button" onClick={() => navigate('/likes')} className="flex min-w-[clamp(4rem,9vw,5rem)] shrink-0 cursor-pointer flex-col items-center gap-2 border-0 bg-transparent p-0 text-inherit group">
                <div className="flex size-[clamp(3.5rem,9vw,4rem)] items-center justify-center border-2 border-zinc-700 bg-black transition-colors group-hover:border-yellow-400">
                  <Heart className="w-6 h-6 text-yellow-400" />
                </div>
                <span className="text-xs font-bold uppercase tracking-wider group-hover:text-white transition-colors text-zinc-400">{t('likes')}</span>
              </button>

              {newMatches.length === 0 ? (
                <div className="flex min-h-[clamp(3.5rem,8vw,4rem)] w-full items-center justify-center">
                  <span className="text-xs font-bold uppercase tracking-widest text-zinc-600">{t('noNewMatches')}</span>
                </div>
              ) : (
                newMatches.map(match => {
                  const matchId = match.targetId || match.target_id || match.recipient_id || match.partner_id || match.user_id || match.id;
                  return (
                    <button
                      type="button"
                      key={match.id || match.user_id}
                      onClick={() => handleOpenChatModal(matchId, match.name || match.display_name, match.avatar || match.avatar_url || match.primary_image || match.primaryImage, 'dm', match)}
                      className="flex min-w-[clamp(4rem,9vw,5rem)] max-w-[clamp(4.5rem,10vw,5.25rem)] shrink-0 cursor-pointer flex-col items-center gap-2 border-0 bg-transparent p-0 text-inherit group"
                    >
                      <div className="relative">
                        {match.avatar || match.avatar_url || match.primary_image || match.primaryImage ? (
                          <img src={match.avatar || match.avatar_url || match.primary_image || match.primaryImage} alt={t('match')} className="size-[clamp(3.5rem,9vw,4rem)] object-cover border-2 border-transparent group-hover:border-white transition-all" />
                        ) : (
                          <div className="flex size-[clamp(3.5rem,9vw,4rem)] items-center justify-center border-2 border-zinc-700 bg-black text-lg font-bold text-white transition-all group-hover:border-white">
                            {(match.name || match.display_name || 'U').charAt(0).toUpperCase()}
                          </div>
                        )}
                        {match.status === 'online' && <span className="absolute bottom-0 right-0 w-3.5 h-3.5 bg-green-500 border-2 border-black"></span>}
                      </div>
                      <span className="text-[10px] font-bold uppercase tracking-wider group-hover:text-white truncate w-full text-center px-1 transition-colors text-zinc-500">{match.name || match.display_name}</span>
                    </button>
                  );
                })
              )}
            </div>
          </div>
        )}

        {imagePreviewUrl && (
          <div
            className="fixed inset-0 z-[100] flex items-center justify-center bg-black/90 p-4"
            role="presentation"
            onMouseDown={(event) => {
              if (event.target === event.currentTarget) setImagePreviewUrl('');
            }}
          >
            <button
              type="button"
              onClick={() => setImagePreviewUrl('')}
              aria-label={t('close')}
              className="absolute right-4 top-4 border border-zinc-600 bg-black/70 p-3 text-white"
            >
              <X className="h-5 w-5" />
            </button>
            <img src={imagePreviewUrl} alt={t('attachment')} className="max-h-full max-w-full object-contain" />
          </div>
        )}

        {/* CHAT TABS */}
        <div className="flex shrink-0 px-4 pt-2 border-b border-zinc-800 bg-black">
          {['All', 'Unread'].map(tab => (
            <button
              key={tab}
              onClick={() => setActiveTab(tab)}
              className={`px-5 py-3 text-sm font-medium transition-colors border-b-2 
                ${activeTab === tab ? 'border-white text-white' : 'border-transparent text-zinc-500 hover:text-zinc-300'}`}
              style={activeTab === tab ? { color: 'var(--text-primary)', borderBottomColor: 'var(--accent)' } : { color: 'var(--text-muted)' }}
            >
              {tab === 'All' ? t('allMessages') : t('unreadMessagesLabel')}
            </button>
          ))}
        </div>

        {/* CONVERSATIONS LIST */}
        <div className="flex-1 overflow-y-auto custom-scrollbar">
          {processedConversations.length === 0 ? (
            <div className="flex-1 flex flex-col items-center justify-center text-center py-24">
              <div className="w-20 h-20 border-2 border-zinc-800 bg-zinc-950 flex items-center justify-center mb-6">
                <MessageSquare className="w-8 h-8 text-zinc-600" />
              </div>
              <h3 className="text-sm font-black uppercase tracking-widest text-white mb-2">{t('noConversations')}</h3>
              <p className="text-xs max-w-xs text-zinc-500">{t('conversationEmpty')}</p>
            </div>
          ) : (
            <div ref={listRef} className="flex flex-col py-2 px-3 gap-1">
              {processedConversations.map((chat, idx) => {
                const isFocused = focusedIndex === idx;

                return (
                  <div key={chat.id} className="relative group">
                    <button 
                      onClick={() => handleOpenChatModal(chat.id, chat.name, chat.avatar, chat.type, chat)}
                      className={`max-md:pr-14 w-full flex items-center justify-between p-3.5 transition-colors text-left border
                        ${isFocused ? 'bg-zinc-900 border-zinc-600' : 'bg-transparent border-transparent hover:bg-zinc-950 hover:border-zinc-800'}`}
                    >
                      <div className="flex items-center gap-4 overflow-hidden">
                        <div className="relative shrink-0 shadow-sm">
                          {chat.avatar ? (
                            <img src={chat.avatar} alt={t('profilePhotoAlt')} className="w-14 h-14 object-cover border border-zinc-700" />
                          ) : (
                            <div className="w-14 h-14 flex items-center justify-center text-lg font-bold border border-zinc-700 bg-black text-white">
                              {chat.name.charAt(0).toUpperCase()}
                            </div>
                          )}
                          {chat.status === 'online' && <span className="absolute bottom-0.5 right-0.5 w-3.5 h-3.5 bg-green-500 border-2 border-black"></span>}
                        </div>
                        <div className="overflow-hidden pr-2">
                          <div className="flex items-center gap-2 mb-1">
                            <h3 className={`text-sm truncate uppercase tracking-wider ${chat.unreadCount > 0 ? 'font-black text-white' : 'font-bold text-zinc-300'}`}>
                              {chat.name}
                            </h3>
                            {chat.isMuted && <BellOff className="w-3.5 h-3.5 shrink-0 text-zinc-600" />}
                          </div>
                          <p className={`text-xs truncate ${chat.unreadCount > 0 ? 'font-semibold text-zinc-300' : 'font-normal text-zinc-500'}`}>
                            {chat.lastMessage}
                          </p>
                        </div>
                      </div>

                      <div className="flex flex-col items-end gap-2 shrink-0 pl-3">
                        <span className={`text-[10px] whitespace-nowrap uppercase tracking-wider ${chat.unreadCount > 0 ? 'font-bold text-white' : 'font-medium text-zinc-600'}`}>
                          {chat.timestamp}
                        </span>
                        <div className="flex items-center gap-2">
                          {chat.missedCallCount > 0 && (
                            <span className="flex items-center gap-1 text-[10px] font-bold text-red-400" title={`${chat.missedCallCount} missed calls`}>
                              <PhoneCall className="h-3.5 w-3.5" />
                              {chat.missedCallCount}
                            </span>
                          )}
                          {chat.unreadCount > 0 ? (
                            <span className="min-w-[22px] h-[22px] px-1.5 flex items-center justify-center bg-yellow-400 text-black text-xs font-black">
                              {chat.unreadCount}
                            </span>
                          ) : (
                            <CheckCircle2 className="w-4 h-4 text-zinc-700" />
                          )}
                        </div>
                      </div>
                    </button>

                    <button 
                      onClick={(e) => {
                        e.stopPropagation();
                        setContextMenuTarget(contextMenuTarget?.id === chat.id ? null : chat);
                      }}
                      aria-label={t('openMenu')}
                      className={`max-md:min-h-11 max-md:min-w-11 max-md:right-1 absolute right-4 top-1/2 -translate-y-1/2 p-2 border border-zinc-700 bg-black text-zinc-400 hover:text-white transition-all shadow-md
                        md:opacity-0 md:group-hover:opacity-100 ${contextMenuTarget?.id === chat.id ? 'opacity-100 z-20' : ''}`}
                    >
                      <MoreVertical className="w-4 h-4" />
                    </button>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>

      {/* ================================================================== */}
      {/* FULL FEATURED LIVE CHAT INTERFACE & CALL OVERLAY */}
      {/* ================================================================== */}
      {activeChat && (() => {
        const tier = getUserTier(activeChat.subscriptionTier, activeChat.flagged, t);
        return (
          <div className="absolute inset-0 z-50 flex flex-col animate-in slide-in-from-right-8 duration-300 bg-black">
            
            {/* Header with Call Triggers */}
            <div className="flex items-center justify-between gap-3 px-3 md:px-6 py-3 shrink-0 z-20 bg-zinc-950 border-b-2 border-zinc-800">
              <div className="flex items-center gap-3 md:gap-5 min-w-0">
                <button
                  onClick={() => setActiveChat(null)}
                  disabled={isInCall || Boolean(outgoingCallData)}
                  aria-label={t('backToInbox')}
                  className="max-md:min-h-11 max-md:min-w-11 p-2 border-2 border-zinc-800 bg-black text-zinc-300 hover:border-white hover:text-white disabled:opacity-40 transition-colors"
                >
                  <ArrowLeft className="w-5 h-5" />
                </button>
                <div className="flex items-center gap-3 min-w-0">
                  <div className="relative">
                    {activeChat.avatar ? (
                      <img src={activeChat.avatar} alt={t('profilePhotoAlt')} className="w-11 h-11 border border-zinc-700 object-cover" />
                    ) : (
                      <div className="w-11 h-11 border border-zinc-700 bg-black flex items-center justify-center text-lg font-bold text-white">
                        {activeChat.name.charAt(0).toUpperCase()}
                      </div>
                    )}
                    <span className="absolute bottom-0 right-0 w-3 h-3 bg-green-500 border-2 border-black"></span>
                  </div>
                  <div className="flex flex-col min-w-0">
                    <h2 className="text-sm font-black uppercase tracking-widest flex items-center gap-2 text-white truncate">
                      <span className="truncate">{activeChat.name}</span>
                      {tier && (
                        <span className={`hidden sm:inline-block px-2 py-0.5 border text-[9px] font-black uppercase tracking-wider ${tier.color} ${tier.text}`}>
                          {tier.label}
                        </span>
                      )}
                    </h2>
                    <span className="text-[10px] font-bold uppercase tracking-wider text-zinc-500">
                      {isPartnerTyping ? t('typing') : getPresenceText(partnerPresence)}
                    </span>
                  </div>
                </div>
              </div>
              
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={handleViewProfile}
                  aria-label={t('viewProfile')}
                  title={t('viewProfile')}
                  className="lg:hidden max-md:min-h-11 max-md:min-w-11 flex items-center justify-center border-2 border-zinc-700 bg-black px-2.5 text-zinc-200 hover:border-white hover:text-white"
                >
                  <Info className="h-4 w-4" />
                </button>
                <button 
                  onClick={() => startCall('audio')}
                  disabled={isConnectingCall || isInCall || Boolean(outgoingCallData)}
                  className="max-md:min-h-11 max-md:min-w-11 px-2.5 md:px-4 py-2 border-2 border-zinc-700 bg-black text-zinc-200 font-black uppercase tracking-wider text-[9px] md:text-[10px] flex items-center gap-2 hover:border-white hover:text-white disabled:opacity-50 transition-colors"
                >
                  <Phone className="w-4 h-4 text-green-400" /> <span className="hidden md:inline">{isConnectingCall && callMode === 'audio' ? t('connecting') : outgoingCallData?.mode === 'audio' ? t('calling') : t('audio')}</span>
                </button>
                <button 
                  onClick={() => startCall('video')}
                  disabled={isConnectingCall || isInCall || Boolean(outgoingCallData)}
                  className="max-md:min-h-11 max-md:min-w-11 px-2.5 md:px-4 py-2 border-2 border-zinc-700 bg-black text-zinc-200 font-black uppercase tracking-wider text-[9px] md:text-[10px] flex items-center gap-2 hover:border-white hover:text-white disabled:opacity-50 transition-colors"
                >
                  <Video className="w-4 h-4 text-yellow-400" /> <span className="hidden md:inline">{isConnectingCall && callMode === 'video' ? t('connecting') : outgoingCallData?.mode === 'video' ? t('calling') : t('video')}</span>
                </button>
              </div>
            </div>

            {latestPinnedMessage && (
              <button
                type="button"
                onClick={() => messageRefs.current.get(latestPinnedMessage.id)?.scrollIntoView({ behavior: 'smooth', block: 'center' })}
                className="flex items-center gap-3 border-b border-zinc-800 bg-zinc-950 px-4 py-2 text-left hover:bg-zinc-900"
              >
                <Pin className="h-4 w-4 shrink-0 text-yellow-400" />
                <span className="shrink-0 text-[9px] font-black uppercase tracking-widest text-yellow-400">
                  {pinnedMessages.length > 1 ? t('pinnedCount', { count: pinnedMessages.length }) : t('pinned')}
                </span>
                <span className="min-w-0 flex-1 truncate text-xs text-zinc-300">{latestPinnedMessage.text || t('attachment')}</span>
              </button>
            )}

            {outgoingCallData && !isInCall && (
              <div className="flex items-center justify-between gap-3 border-b border-zinc-800 bg-zinc-950 px-4 py-3">
                <div className="flex items-center gap-3 text-white">
                  {outgoingCallData.mode === 'video' ? <Video className="h-4 w-4 text-yellow-400" /> : <Phone className="h-4 w-4 text-green-400" />}
                  <span className="text-xs font-black uppercase tracking-widest">{t('callingUser', { name: outgoingCallData.targetName })}</span>
                </div>
                <button
                  type="button"
                  onClick={() => {
                    const pending = outgoingCallRef.current;
                    if (!pending) return;
                    clearCallTimeout();
                    try { sendCallSignal('call_cancelled', pending.targetId, { room_id: pending.roomId }); } catch (error) {
                      console.warn('Could not cancel outgoing call:', error);
                    }
                    outgoingCallRef.current = null;
                    setOutgoingCallData(null);
                    recordCallEvent(pending.targetId, 'no_answer', pending.mode).catch((error) => {
                      console.error('Could not save cancelled call history:', error);
                    });
                  }}
                  className="border-2 border-zinc-700 px-3 py-1.5 text-[9px] font-black uppercase tracking-widest text-zinc-300 hover:border-red-500 hover:text-red-400"
                >
                  {t('cancelCall')}
                </button>
              </div>
            )}

            {/* CALL ROOM OVERLAY (LiveKit WebRTC) */}
            {/* INCOMING CALL RINGING UI */}
            {incomingCallData && !isInCall && (
              <div className="absolute inset-0 z-[80] flex items-center justify-center p-4 bg-black/80">
                <div className="w-full max-w-md border-2 border-zinc-600 bg-zinc-950 p-6 shadow-[8px_8px_0px_rgba(var(--highlight-rgb), 0.12)]">
                  <div className="flex items-center gap-4">
                    <div className="h-14 w-14 border-2 border-yellow-400 bg-black flex items-center justify-center text-xl font-black text-white">
                      {(incomingCallData.fromName || 'C').charAt(0).toUpperCase()}
                    </div>
                    <div className="flex-1 min-w-0">
                      <p className="text-[9px] font-black uppercase tracking-widest text-yellow-400">{t(incomingCallData.mode === 'video' ? 'incomingVideoCallLabel' : 'incomingAudioCallLabel')}</p>
                      <p className="mt-1 truncate text-sm font-black uppercase tracking-widest text-white">{incomingCallData.fromName}</p>
                    </div>
                  </div>
                  <div className="mt-6 grid grid-cols-2 gap-3">
                    <button
                      onClick={() => rejectCall()}
                      className="flex items-center justify-center gap-2 border-2 border-red-500 px-4 py-3 text-[10px] font-black uppercase tracking-widest text-red-400 hover:bg-red-500 hover:text-black"
                    >
                      <PhoneOff className="h-4 w-4" /> {t('decline')}
                    </button>
                    <button
                      onClick={() => acceptCall()}
                      disabled={isConnectingCall}
                      className="flex items-center justify-center gap-2 border-2 border-green-500 bg-green-500 px-4 py-3 text-[10px] font-black uppercase tracking-widest text-black hover:bg-green-400 disabled:opacity-50"
                    >
                      {isConnectingCall ? <Loader2 className="h-4 w-4 animate-spin" /> : <PhoneCall className="h-4 w-4" />}
                      {isConnectingCall ? t('connecting') : t('answer')}
                    </button>
                  </div>
                </div>
              </div>
            )}
            
            {isInCall && callToken && (
              <Suspense fallback={<div className="absolute inset-0 z-50 flex items-center justify-center bg-black text-xs uppercase text-zinc-400">{t('connecting')}</div>}>
                <PrivateInboxCall
                  token={callToken}
                  activeChat={activeChat}
                  callMode={callMode}
                  callElapsedSec={callElapsedSec}
                  micGain={micGain}
                  setMicGain={setMicGain}
                  micEnabled={micEnabled}
                  setMicEnabled={setMicEnabled}
                  micLevel={micLevel}
                  setMicLevel={setMicLevel}
                  endCall={endCall}
                  onConnected={handleCallConnected}
                  onError={handleCallConnectionError}
                />
              </Suspense>
            )}

            <div className="flex flex-1 overflow-hidden relative">
              <div className="flex-1 flex flex-col lg:border-r relative bg-black border-zinc-800">
                
                {/* Messages stream */}
                <div className="min-h-0 flex-1 overflow-y-auto p-2 sm:p-3 lg:p-4 space-y-4 custom-scrollbar">
                  {messages.length === 0 ? (
                    <div className="flex flex-col items-center justify-center h-full text-center px-4">
                      <div className="w-20 h-20 border-2 border-zinc-800 bg-zinc-950 flex items-center justify-center mb-4">
                        <MessageSquare className="w-8 h-8 text-zinc-600" />
                      </div>
                      <h3 className="font-black text-sm uppercase tracking-widest text-white mb-1">{t('sayHelloTo', { name: activeChat.name })}</h3>
                      <p className="text-xs text-zinc-500">{t('conversationEmpty')}</p>
                    </div>
                  ) : (
                    messages.map((msg, index) => {
                      const isCallEvent = msg.messageKind === 'call_event' || msg.message_kind === 'call_event';
                      const isSystem = msg.sender === 'system' || isCallEvent;
                      const isMissedCall = isCallEvent && /missed|not answered/i.test(msg.text || '');
                      const isModel = msg.sender === 'model' || msg.sender === 'me';
                      const showAvatar = !isSystem && !isModel && (index === 0 || messages[index - 1]?.sender !== msg.sender);
                      const { quoted, text: parsedText } = parseMessageContent(msg.text || '');

                      return (
                        <React.Fragment key={msg.id}>
                          {firstUnreadId === msg.id && (
                            <div className="flex items-center justify-center pt-2">
                              <div className="px-3 py-1.5 text-[9px] font-black uppercase tracking-widest text-zinc-400 bg-zinc-950 border border-zinc-800">
                                {t('newMessages')}
                              </div>
                            </div>
                          )}
                          <div
                            ref={(element) => {
                              if (element) messageRefs.current.set(msg.id, element);
                              else messageRefs.current.delete(msg.id);
                            }}
                            className={`flex gap-3 max-w-[90%] md:max-w-[75%] ${isSystem ? 'self-center justify-center' : isModel ? 'self-end items-end ml-auto flex-row-reverse' : 'self-start items-end'}`}
                          >
                          
                          {/* Avatar for partner */}
                          {!isSystem && !isModel && (
                            <div className="shrink-0 w-8 h-8 mb-1">
                              {showAvatar ? (
                                <img src={activeChat.avatar} alt={t('profilePhotoAlt')} className="w-8 h-8 border border-zinc-700 object-cover" />
                              ) : <div className="w-8" />}
                            </div>
                          )}

                          <div className={`flex flex-col ${isSystem ? 'items-center' : isModel ? 'items-end' : 'items-start'}`}>
                            <div className={`chat-bubble ${isSystem ? 'chat-bubble--system' : isModel ? 'chat-bubble--mine' : 'chat-bubble--other'} flex max-w-full flex-col gap-3 border px-4 py-3 text-sm leading-relaxed ${
                              isSystem ? 'border-zinc-700 bg-zinc-950 text-zinc-300' :
                              isModel ? 'border-white/80 bg-gradient-to-br from-white to-zinc-100 text-zinc-950' :
                              'border-zinc-700 bg-gradient-to-br from-zinc-900 to-black text-zinc-100'
                            }`}
                              style={{
                                borderColor: isMissedCall ? 'var(--danger)' : undefined
                              }}>
                              {msg.isAIGenerated && (
                                <span className="text-[9px] font-black uppercase tracking-widest text-yellow-600">
                                  {t('aiGeneratedReply')}
                                </span>
                              )}
                              {msg.media && (
                                <div className="relative overflow-hidden rounded-xl" style={{ backgroundColor: 'var(--surface-muted)' }}>
                                  {msg.messageKind === 'voice_note' ? (
                                    <audio controls src={msg.media} className="max-w-[min(70vw,20rem)]" />
                                  ) : isVideoMessage(msg) ? (
                                    <video
                                      src={msg.media}
                                      controls={!((msg.nsfw || msg.flagged) && !revealedMediaIds.has(msg.id))}
                                      playsInline
                                      preload="metadata"
                                      className="max-h-[min(60vh,28rem)] max-w-[min(75vw,32rem)]"
                                    />
                                  ) : (
                                    <button
                                      type="button"
                                      onClick={() => setImagePreviewUrl(msg.media)}
                                      className="block cursor-zoom-in"
                                      aria-label={t('preview')}
                                    >
                                      <img
                                        src={msg.media}
                                        alt={t('attachment')}
                                        className="h-auto w-full max-w-[min(70vw,16rem)] object-cover rounded-xl"
                                        style={{ filter: (msg.nsfw || msg.flagged) && !revealedMediaIds.has(msg.id) ? 'blur(8px) grayscale(40%)' : 'none' }}
                                      />
                                    </button>
                                  )}
                                  {(msg.nsfw || msg.flagged) && (
                                    <div className="absolute top-2 left-2 px-2 py-1 rounded-full text-xs font-bold" style={{ backgroundColor: 'rgba(var(--shadow-rgb), 0.6)', color: 'var(--warning-bright)' }}>
                                      NSFW
                                    </div>
                                  )}
                                  {(msg.nsfw || msg.flagged) && !revealedMediaIds.has(msg.id) && (
                                    <div className="absolute inset-0 flex items-center justify-center">
                                      <button onClick={() => { setRevealedMediaIds(prev => new Set([...Array.from(prev), msg.id])); }} className="px-3 py-2 rounded-full font-semibold" style={{ backgroundColor: 'var(--accent)', color: 'var(--text-on-accent)' }}>{t('reveal')}</button>
                                    </div>
                                  )}
                                </div>
                              )}
                              {(quoted || (parsedText && !isCallEvent)) && (
                                <div className="flex flex-col gap-3 text-left">
                                  {quoted && (
                                    <div className="border-l-2 border-zinc-500 bg-black p-3 text-sm text-zinc-300">
                                      {quoted}
                                    </div>
                                  )}
                                  {parsedText && (
                                    <div className="whitespace-pre-wrap font-normal text-sm">
                                      {parsedText}
                                    </div>
                                  )}
                                </div>
                              )}
                              {isCallEvent && (
                                <div className="whitespace-pre-wrap font-black uppercase tracking-wide flex items-center gap-2 text-center text-xs">
                                  {msg.callMode === 'video' ? <Video className={`h-4 w-4 ${isMissedCall ? 'text-red-400' : 'text-yellow-400'}`} /> : <PhoneCall className={`h-4 w-4 ${isMissedCall ? 'text-red-400' : 'text-green-400'}`} />}
                                  <span>{msg.text}</span>
                                </div>
                              )}
                              {isMissedCall && (
                                <button
                                  type="button"
                                  onClick={() => reconnectCall(msg.callMode || 'audio')}
                                  className="self-center inline-flex items-center justify-center border border-zinc-700 px-3 py-1.5 text-[9px] font-black uppercase tracking-widest text-zinc-300 hover:border-white hover:text-white transition-colors">
                                  <RefreshCw className="w-3.5 h-3.5 mr-2" /> {t('reconnectCall')}
                                </button>
                              )}
                            </div>
                            {replyingTo && replyingTo.id === msg.id && (
                              <div className="mb-2 px-3 py-2 rounded-2xl bg-zinc-950 border border-zinc-700 text-xs text-zinc-300">
                                {replyingTo.sender === 'me' ? t('replyingToYourself') : t('replyingToUser', { name: activeChat.name })}
                              </div>
                            )}
                            <div className="mt-1 flex items-center justify-between gap-3">
                            <span className="text-[10px] font-medium px-1 flex items-center gap-1 text-zinc-600">
                              {msg.time}
                              {isModel && (
                                msg.status === 'failed'
                                  ? <X className="w-3 h-3 text-red-500" aria-label={t('sendMessageFailed')} />
                                  : msg.status === 'sending'
                                    ? <Loader2 className="w-3 h-3 animate-spin text-zinc-400" aria-label={t('connecting')} />
                                    : !isPremium
                                      ? <CheckCheck className="w-3 h-3 text-zinc-800" />
                                      : msg.status === 'sent'
                                        ? <Check className="w-3 h-3 text-zinc-400" />
                                        : <CheckCheck className={`w-3 h-3 ${msg.status === 'read' ? 'text-green-400' : 'text-zinc-500'}`} />
                              )}
                            </span>
                            {!isSystem && (
                              <button
                                type="button"
                                onClick={() => toggleDirectMessagePin(msg)}
                                disabled={pinningMessageId === msg.id}
                                aria-label={t(msg.isPinned ? 'unpinMessage' : 'pinMessage')}
                                title={t(msg.isPinned ? 'unpinMessage' : 'pinMessage')}
                                className={`inline-flex items-center gap-1 px-2 py-1 text-[9px] font-black uppercase tracking-widest transition-colors ${
                                  msg.isPinned ? 'text-yellow-400' : 'text-zinc-600 hover:text-white'
                                }`}
                              >
                                {pinningMessageId === msg.id ? <Loader2 className="h-3 w-3 animate-spin" /> : msg.isPinned ? <PinOff className="h-3 w-3" /> : <Pin className="h-3 w-3" />}
                                {msg.isPinned ? t('pinned') : ''}
                              </button>
                            )}
                            </div>
                          </div>
                        </div>
                        </React.Fragment>
                      );
                    })
                  )}
                  <div ref={messagesEndRef} className="h-2" />
                </div>

                {activeChat.type === 'dm' && (
                  <div className="shrink-0 border-t border-zinc-800 bg-zinc-950 p-3">
                    <div className="flex flex-wrap items-center gap-2">
                      <button
                        type="button"
                        onClick={handleGenerateAISuggestions}
                        disabled={isGeneratingAISuggestions}
                        className="flex items-center gap-2 border border-zinc-700 bg-black px-3 py-2 text-[10px] font-black uppercase tracking-widest text-zinc-300 transition-colors hover:border-yellow-400 hover:text-white disabled:opacity-50"
                      >
                        {isGeneratingAISuggestions
                          ? <Loader2 className="h-4 w-4 animate-spin" />
                          : <Sparkles className="h-4 w-4" />}
                        {isGeneratingAISuggestions ? t('generatingReplies') : t('draftAiReplies')}
                      </button>
                      <button
                        type="button"
                        onClick={handleToggleAIAutoReply}
                        disabled={isLoadingAIAutoReply || isUpdatingAIAutoReply}
                        aria-pressed={aiAutoReplyEnabled}
                        className={`flex items-center gap-2 border px-3 py-2 text-[10px] font-black uppercase tracking-widest transition-colors disabled:opacity-50 ${
                          aiAutoReplyEnabled
                            ? 'border-yellow-400 text-yellow-300'
                            : 'border-zinc-700 text-zinc-400 hover:border-zinc-500 hover:text-white'
                        }`}
                      >
                        <Bot className="h-4 w-4" />
                        {isUpdatingAIAutoReply
                          ? t('saving')
                          : t(aiAutoReplyEnabled ? 'aiAutoReplyOn' : 'aiAutoReplyOff')}
                      </button>
                      <span className="text-[10px] text-zinc-500">
                        {t('aiSuggestionContext')}
                      </span>
                    </div>
                    {aiSuggestions.length > 0 && (
                      <div className="mt-2 flex gap-2 overflow-x-auto custom-scrollbar">
                        {aiSuggestions.map((suggestion, index) => (
                          <button
                            type="button"
                            key={`${index}-${suggestion}`}
                            onClick={() => setInputText(suggestion)}
                            className="max-w-[22rem] shrink-0 border border-zinc-800 bg-black px-3 py-2 text-left text-xs text-zinc-300 transition-colors hover:border-yellow-400 hover:text-white"
                          >
                            {suggestion}
                          </button>
                        ))}
                      </div>
                    )}
                  </div>
                )}

                {/* Chat Input Area */}
                <div className="p-4 md:px-6 md:pb-6 max-md:pb-[calc(1rem+env(safe-area-inset-bottom))] shrink-0 relative z-30 bg-black border-t border-zinc-800">
                  
                  {/* Emoji Picker Modal */}
                  {showEmojiPicker && (
                    <div className="absolute bottom-[calc(100%+10px)] left-4 md:left-6 z-50 shadow-2xl border border-zinc-700 overflow-hidden">
                      <Suspense fallback={<div className="p-4 text-xs text-zinc-400">{t('loading')}</div>}>
                        <EmojiPicker
                          theme={theme}
                          onEmojiClick={handleEmojiSelect}
                          searchDisabled={true}
                          skinTonesDisabled={true}
                          height={350}
                          width={320}
                        />
                      </Suspense>
                    </div>
                  )}

                  <div className="flex flex-col gap-3">
                    
                    {/* Media Preview before send */}
                    {attachedMedia && (
                      <div className="flex items-center gap-4 p-2.5 w-max border border-zinc-700 bg-zinc-950">
                        <div className="relative">
                          {attachedMediaType?.startsWith('audio/') ? (
                            <audio src={attachedMedia} controls className="max-w-[min(60vw,16rem)]" />
                          ) : attachedMediaType && attachedMediaType.startsWith && attachedMediaType.startsWith('video') ? (
                            <video src={attachedMedia} className="aspect-video w-[clamp(6rem,20vw,8rem)] border border-zinc-700 object-cover" controls muted />
                          ) : (
                            <img src={attachedMedia} alt={t('preview')} className="size-[clamp(3rem,8vw,3.5rem)] border border-zinc-700 object-cover" />
                          )}
                        </div>
                        <div className="flex flex-col pr-4">
                          <span className="text-xs font-bold uppercase tracking-wider text-white">
                            {t(attachedMediaType?.startsWith('audio/')
                              ? 'voiceNoteAttached'
                              : attachedMediaType?.startsWith('video/')
                                ? 'videoAttached'
                                : 'photoAttached')}
                          </span>
                          <span className="text-[10px] mt-0.5 text-zinc-500">{t('readyToSend')}</span>
                        </div>
                        <button 
                          onClick={() => {
                            setAttachedMedia(null);
                            setAttachedFile(null);
                            setAttachedMediaMeta(null);
                            setAttachedMediaType(null);
                          }}
                          className="p-1.5 border border-zinc-700 bg-black text-zinc-400 hover:text-white transition-colors ml-2"
                        >
                          <X className="w-4 h-4" />
                        </button>
                      </div>
                    )}

                    <div className="flex items-end gap-2 border border-zinc-700 bg-zinc-950 p-1.5 transition-colors">
                      <div className="flex items-center gap-1 shrink-0 mb-1 pl-1">
                        <input ref={fileInputRef} onChange={handleFilePicked} type="file" accept="image/*,video/*,audio/*" className="hidden" />
                        <button onClick={() => fileInputRef.current?.click()} className="p-2.5 border border-transparent text-zinc-400 hover:border-zinc-700 hover:text-white transition-colors" title={t('attachMedia')} aria-label={t('attachMedia')}>
                          <ImageIcon className="w-5 h-5" />
                        </button>
                        <button
                          type="button"
                          onClick={isRecordingVoiceNote ? stopVoiceRecording : startVoiceRecording}
                          disabled={isStartingVoiceRecording || isUploadingVoiceNote || isSending || Boolean(attachedMedia || attachedFile)}
                          aria-label={t(isRecordingVoiceNote ? 'stopVoiceNote' : 'recordVoiceNote')}
                          aria-pressed={isRecordingVoiceNote}
                          title={t(isRecordingVoiceNote ? 'stopVoiceNote' : 'recordVoiceNote')}
                          className={`p-2.5 border border-transparent transition-colors disabled:cursor-not-allowed disabled:opacity-50 ${
                            isRecordingVoiceNote
                              ? 'border-red-500/40 text-red-500 hover:border-red-500'
                              : 'border-red-500/20 bg-red-500/5 text-red-400 hover:border-red-500/50 hover:bg-red-500/10 hover:text-red-300'
                          }`}
                        >
                          {isStartingVoiceRecording || isUploadingVoiceNote
                            ? <Loader2 className="h-5 w-5 animate-spin" />
                            : isRecordingVoiceNote
                              ? <Square className="h-5 w-5 fill-current" />
                              : <Mic className="h-5 w-5" />}
                        </button>
                        <button onClick={() => setShowMediaVault(true)} className="p-2.5 border border-transparent text-zinc-400 hover:border-zinc-700 hover:text-white transition-colors" style={{ color: 'var(--text-secondary)' }} title={t('vault')} aria-label={t('vault')}>
                          <Upload className="w-5 h-5" />
                        </button>
                        <button onClick={() => setShowEmojiPicker(!showEmojiPicker)} aria-label={t('chooseEmoji')} className="hidden md:block p-2.5 border border-transparent text-zinc-400 hover:border-zinc-700 hover:text-white transition-colors">
                          <Smile className="w-5 h-5" />
                        </button>
                      </div>

                      <textarea 
                        value={inputText} 
                        onChange={(e) => handleTyping(e)}
                        onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); handleSendMessage(); } }}
                        placeholder={t('typeMessage')}
                        className="flex-1 bg-transparent py-3.5 px-2 font-normal text-base md:text-sm resize-none outline-none custom-scrollbar disabled:opacity-50 placeholder:text-zinc-500"
                        rows="1"
                        style={{ color: 'var(--text-primary)', minHeight: '48px', maxHeight: '120px' }}
                      />
                      
                      <button 
                        onClick={() => handleSendMessage()} 
                        disabled={(!inputText.trim() && !attachedMedia) || isSending || isRecordingVoiceNote || isStartingVoiceRecording || isUploadingVoiceNote}
                        className="h-[44px] w-[44px] md:w-auto md:px-6 mb-1 mr-1 border-2 border-white bg-white text-black font-black uppercase tracking-widest text-[10px] disabled:opacity-50 transition-colors flex items-center justify-center gap-2 hover:bg-zinc-200"
                      >
                        <span className="hidden md:inline">{t('send')}</span>
                        <Send className="w-4 h-4" />
                      </button>
                    </div>
                    {isRecordingVoiceNote && (
                      <div role="status" className="flex items-center gap-2 pl-2 text-xs font-semibold text-red-400">
                        <span className="size-2 animate-pulse rounded-full bg-red-500" />
                        <span>{t('recordingVoiceNote')}</span>
                        <span className="tabular-nums">
                          {String(Math.floor(recordingSeconds / 60)).padStart(2, '0')}:
                          {String(recordingSeconds % 60).padStart(2, '0')}
                        </span>
                      </div>
                    )}
                  </div>
                </div>
              </div>

              {/* Right Profile Panel (Desktop Only) */}
              <div className="hidden w-[clamp(14rem,22vw,20rem)] flex-col overflow-y-auto border-l border-zinc-800 bg-zinc-950 custom-scrollbar lg:flex">
                <div className="p-8 flex flex-col items-center text-center border-b border-zinc-800">
                  <div className="relative mb-4">
                    <img 
                      src={activeChat.avatar || 'https://images.unsplash.com/photo-1534528741775-53994a69daeb?auto=format&fit=crop&w=400&q=80'} 
                      alt={t('profilePhotoAlt')}
                      className="size-[clamp(6rem,14vw,8rem)] border-4 border-yellow-400 bg-black object-cover"
                    />
                    <div className={`absolute bottom-1 right-3 h-4 w-4 border-2 border-black ${partnerPresence === 'online' ? 'bg-green-400' : 'bg-zinc-600'}`} />
                  </div>
                  <h2 className="text-xl font-black uppercase tracking-wide text-white">{activeChat.name}</h2>
                  <span className={`px-3 py-1 border text-[10px] font-black uppercase tracking-widest mt-3 ${tier.bg} ${tier.text} ${tier.color}`}>
                    {tier.label}
                  </span>
                </div>
                
                <div className="p-6 space-y-6">
                  <div>
                    <h3 className="text-[10px] font-black uppercase tracking-widest mb-2 text-zinc-500">{t('about')}</h3>
                    <p className="text-sm leading-relaxed p-4 border border-zinc-800 bg-black text-zinc-300">
                      {activeChat.bio ? `"${activeChat.bio}"` : t('noBio')}
                    </p>
                  </div>

                  <div>
                    <h3 className="text-[10px] font-black uppercase tracking-widest mb-2 text-zinc-500">{t('supportHistory')}</h3>
                    <div className="p-4 border border-zinc-800 bg-black flex items-center gap-3">
                      <div className="w-10 h-10 border border-yellow-400/40 bg-yellow-400/10 text-yellow-400 flex items-center justify-center">
                        <Flame className="w-5 h-5" />
                      </div>
                      <div>
                        <div className="text-lg font-black text-white">{formatCurrency(activeChat.lifetimeSpend, 'USD')}</div>
                        <div className="text-xs text-zinc-500">{t('lifetimeContribution')}</div>
                      </div>
                    </div>
                  </div>
                  
                  <div className="pt-4 space-y-3">
                    <button onClick={handleViewProfile} className="w-full border border-zinc-700 bg-black py-3.5 text-[10px] font-black uppercase tracking-widest text-white transition-colors hover:border-white">
                      {t('viewProfile')}
                    </button>
                    <button onClick={() => setShowBlockModal(true)} className="w-full border border-red-500/50 bg-transparent py-3.5 text-[10px] font-black uppercase tracking-widest text-red-400 transition-colors hover:bg-red-500/10">
                      {t('blockUser')}
                    </button>
                  </div>
                </div>
              </div>
            </div>
          </div>
        );
      })()}

      <MediaVaultModal
        isOpen={showMediaVault}
        images={vaultImages}
        onClose={() => setShowMediaVault(false)}
        onSelect={(url) => {
          setAttachedMedia(url);
          setShowMediaVault(false);
        }}
        isLoading={isLoadingVault}
        onUpload={handleUploadMedia}
      />

      <BlockUserModal
        isOpen={showBlockModal}
        targetName={activeChat?.name || t('thisUser')}
        onClose={() => setShowBlockModal(false)}
        onBlock={handleBlockUser}
      />

      <DeleteConfirmModal
        isOpen={Boolean(showDeleteModal)}
        targetName={showDeleteModal?.name || t('thisConversation')}
        onClose={() => setShowDeleteModal(null)}
        onConfirm={handleDeleteChat}
      />

      {/* CONTEXT MENU */}
      {contextMenuTarget && (
        <div className="fixed inset-0 z-[70] flex items-end md:items-center justify-center p-4">
          <div className="absolute inset-0 md:bg-transparent" onClick={() => setContextMenuTarget(null)} style={{ backgroundColor: 'rgba(var(--scrim-rgb), 0.25)' }} />
          <div className="relative flex w-full flex-col border border-zinc-700 bg-zinc-950 p-2 shadow-2xl animate-in zoom-in-95 duration-100 md:w-[clamp(12rem,24vw,18rem)]">
            <div className="p-3 mb-2 border-b border-zinc-800">
              <span className="text-sm font-black uppercase tracking-widest truncate block text-white">{contextMenuTarget.name}</span>
            </div>
            <button onClick={() => handleToggleMute(contextMenuTarget.id)} className="w-full flex items-center gap-3 p-3 text-sm font-bold text-zinc-300 text-left transition-colors hover:bg-zinc-900 hover:text-white">
              <BellOff className="w-4 h-4 text-zinc-500" /> {contextMenuTarget.isMuted ? t('unmuteChat') : t('muteNotifications')}
            </button>
            <button onClick={() => { setShowDeleteModal(contextMenuTarget); setContextMenuTarget(null); }} className="w-full flex items-center gap-3 p-3 text-sm font-bold text-red-400 text-left transition-colors hover:bg-red-500/10 mt-1">
              <Trash2 className="w-4 h-4" /> {t('deleteConversation')}
            </button>
          </div>
        </div>
      )}

      {profilePreview && (
        <div className="fixed inset-0 z-[90] flex items-end justify-center bg-black/80 p-0 sm:items-center sm:p-4" role="presentation" onMouseDown={(event) => {
          if (event.target === event.currentTarget) setProfilePreview(null);
        }}>
          <section className="relative max-h-[90dvh] w-full max-w-xl overflow-y-auto rounded-t-2xl border border-[var(--border-strong)] bg-[var(--surface)] p-5 pb-8 text-[var(--text-primary)] shadow-[0_20px_80px_rgba(0,0,0,0.45)] sm:rounded-2xl" role="dialog" aria-modal="true" aria-labelledby="inbox-profile-title">
            <button type="button" onClick={() => setProfilePreview(null)} aria-label={t('close')} className="absolute right-3 top-3 z-10 rounded-full border border-[var(--border-strong)] bg-[var(--surface-alt)] p-2 text-[var(--text-secondary)] transition hover:border-[var(--accent)] hover:text-[var(--text-primary)]">
              <X className="h-4 w-4" />
            </button>
            {profilePreview.loading ? (
              <div className="flex min-h-48 items-center justify-center" role="status">
                <Loader2 className="h-6 w-6 animate-spin text-[rgb(var(--highlight-rgb))]" />
              </div>
            ) : profilePreview.error ? (
              <p className="pr-10 text-sm text-[var(--danger-strong)]" role="alert">{profilePreview.error}</p>
            ) : profilePreview.profile && (
              <div className="space-y-5">
                {profilePreview.profile.images?.length > 0 ? (
                  <div>
                    <button
                      type="button"
                      onClick={() => setImagePreviewUrl(normalizeMediaUrl(profilePreview.profile.images[profileImageIndex] || profilePreview.profile.images[0]))}
                      className="block w-full"
                      aria-label={t('attachment')}
                    >
                      <img
                        src={normalizeMediaUrl(profilePreview.profile.images[profileImageIndex] || profilePreview.profile.images[0])}
                        alt={t('profilePhotoAlt')}
                        className="max-h-[55dvh] w-full rounded-xl border border-[var(--border-strong)] object-cover"
                      />
                    </button>
                    {profilePreview.profile.images.length > 1 && (
                      <div className="mt-2 flex gap-2 overflow-x-auto pb-1">
                        {profilePreview.profile.images.map((image, index) => (
                          <button
                            key={`${image}-${index}`}
                            type="button"
                            onClick={() => setProfileImageIndex(index)}
                            aria-label={`${t('profilePhotoAlt')} ${index + 1}`}
                            aria-pressed={profileImageIndex === index}
                            className={`h-14 w-14 shrink-0 overflow-hidden rounded-lg border-2 transition ${profileImageIndex === index ? 'border-[rgb(var(--highlight-rgb))]' : 'border-zinc-800 opacity-70 hover:opacity-100'}`}
                          >
                            <img src={normalizeMediaUrl(image)} alt="" className="h-full w-full object-cover" />
                          </button>
                        ))}
                      </div>
                    )}
                  </div>
                ) : (
                  <div className="flex h-48 items-center justify-center rounded-xl border border-zinc-800 bg-black">
                    <img src={activeChat?.avatar} alt={t('profilePhotoAlt')} className="h-32 w-32 rounded-full border-2 border-zinc-700 object-cover" />
                  </div>
                )}
                <div className="space-y-3">
                  <div>
                    <h2 id="inbox-profile-title" className="text-2xl font-black uppercase tracking-wide text-[var(--text-primary)]">
                      {profilePreview.profile.display_name || activeChat?.name}
                      {profilePreview.profile.age > 0 && <span className="ml-2 font-medium text-zinc-400">{profilePreview.profile.age}</span>}
                    </h2>
                    {(profilePreview.profile.city || profilePreview.profile.country_code) && (
                      <p className="mt-1 flex items-center gap-1.5 text-sm text-zinc-400">
                        <MapPin className="h-4 w-4 shrink-0 text-[rgb(var(--highlight-rgb))]" />
                        {[profilePreview.profile.city, profilePreview.profile.country_code].filter(Boolean).join(', ')}
                      </p>
                    )}
                  </div>
                  <div className="flex flex-wrap gap-2">
                    {profilePreview.profile.is_premium && (
                      <span className="rounded-full border border-[var(--warning)] bg-[var(--warning-50)] px-3 py-1 text-xs font-bold text-[var(--warning-strong)]">
                        <Crown className="mr-1 inline h-3.5 w-3.5" />{t('tierPremium')}
                      </span>
                    )}
                    {profilePreview.profile.is_verified && (
                      <span className="rounded-full border border-[var(--info)] bg-[var(--info-50)] px-3 py-1 text-xs font-bold text-[var(--info-strong)]">
                        <CheckCircle2 className="mr-1 inline h-3.5 w-3.5" />{t('verified')}
                      </span>
                    )}
                    {Number.isFinite(Number(profilePreview.profile.match_pct)) && (
                      <span className="rounded-full border border-[rgba(var(--highlight-rgb),0.35)] bg-[rgba(var(--highlight-rgb),0.08)] px-3 py-1 text-xs font-bold text-[rgb(var(--highlight-rgb))]">
                        <Sparkles className="mr-1 inline h-3.5 w-3.5" />{profilePreview.profile.match_pct}% {t('match')}
                      </span>
                    )}
                    {profilePreview.profile.distance_km != null && Number.isFinite(Number(profilePreview.profile.distance_km)) && profilePreview.profile.distance_km < 9999 && (
                      <span className="rounded-full border border-zinc-700 bg-black/40 px-3 py-1 text-xs text-zinc-300">
                        {formatDistance(profilePreview.profile.distance_km)}
                      </span>
                    )}
                    {profilePreview.profile.intent && (
                      <span className="rounded-full border border-zinc-700 bg-black/40 px-3 py-1 text-xs text-zinc-300">
                        {profilePreview.profile.intent}
                      </span>
                    )}
                  </div>
                </div>
                {profilePreview.profile.bio && (
                  <div className="rounded-xl border border-zinc-800 bg-black/40 p-4">
                    <h3 className="mb-2 text-xs font-bold uppercase tracking-widest text-zinc-500">{t('about')}</h3>
                    <p className="whitespace-pre-wrap text-sm leading-relaxed text-[var(--text-secondary)]">{profilePreview.profile.bio}</p>
                  </div>
                )}
                {profilePreview.profile.tags?.length > 0 && (
                  <div className="rounded-xl border border-zinc-800 bg-black/40 p-4">
                    <h3 className="mb-2 text-xs font-bold uppercase tracking-widest text-zinc-500">{t('interests')}</h3>
                    <div className="flex flex-wrap gap-2">
                      {profilePreview.profile.tags.map((tag) => (
                        <span key={tag} className="rounded-full border border-zinc-700 bg-zinc-900 px-3 py-1 text-xs text-zinc-300">{tag}</span>
                      ))}
                    </div>
                  </div>
                )}
              </div>
            )}
          </section>
        </div>
      )}

    </div>
  );
}
