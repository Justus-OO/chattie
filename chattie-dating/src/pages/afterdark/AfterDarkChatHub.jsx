import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import {
  AlertTriangle, ArrowLeft, Ban, CheckCheck, Flag, ImagePlus, Lock, MessageCircle,
  Paperclip, Search, Send, Settings2, ShieldCheck, Smile, Video, X, Phone, PhoneOff,
  Pin, PinOff, Reply, Loader2
} from 'lucide-react';
import { LiveKitRoom, RoomAudioRenderer, TrackToggle, useLocalParticipant, useParticipants, useTracks, VideoTrack } from '@livekit/components-react';
import { Track } from 'livekit-client';
import { toast } from 'sonner';
import MpesaPaystackModal from '../../components/afterdark/MpesaPaystackModal';
import { useAppDialogs } from '../../components/modals/useAppDialogs';
import { useAppStore } from '../../store/useAppStore';
import { afterDarkService } from '../../api/afterdark.service';
import { useI18n } from '../../i18n';
import useSessionDraft from '../../hooks/useSessionDraft';
import { LIVEKIT_URL, WEBSOCKET_URL } from '../../config/backend';
import { LIVEKIT_CONNECT_OPTIONS, LIVEKIT_ROOM_OPTIONS } from '../../config/livekit';
import { playCallRingtone, stopCallRingtone } from '../../utils/sounds';

const CALL_REACTIONS = ['❤️', '👍', '😂', '🔥', '😮', '🙏'];
const getAfterDarkCallRoomId = (firstUserId, secondUserId) =>
  `ad_call_${[String(firstUserId), String(secondUserId)].sort().join('_')}`;

const normalizeConversation = conversation => {
  const participant = conversation.other_user || conversation.participant || conversation.creator || conversation.customer || {};
  const rawLastMessage = conversation.last_message;
  return {
    ...conversation,
    id: conversation.other_user_id || participant.user_id || participant.standardProfileId || participant.id || conversation.creator_id || conversation.customer_id,
    name: participant.display_name || participant.username || participant.name || 'After Dark member',
    avatar: participant.avatar_url || participant.avatar || '',
    online: Boolean(participant.is_online || participant.online),
    chatPrice: Number(conversation.chat_price ?? participant.chat_price ?? 0),
    conversationId: conversation.conversation_id || conversation.id,
    hasAccess: Boolean(conversation.has_access || conversation.is_unlocked || conversation.chat_access),
    dmControl: conversation.dm_control || participant.dm_control || 'all',
    chatPriceCents: Number(conversation.chat_price_cents || participant.chat_price_cents || 1000),
    lastMessage: rawLastMessage
      ? typeof rawLastMessage === 'string'
        ? { content: rawLastMessage, created_at: conversation.last_message_at }
        : rawLastMessage
      : null,
    blockedByMe: Boolean(conversation.blocked_by_me),
    blockedMe: Boolean(conversation.blocked_me),
    unreadCount: Number(conversation.unread_count || conversation.unreadCount || 0),
  };
};

const normalizeMessage = (message, currentUserId) => ({
  ...message,
  id: message.id || message.message_id,
  text: message.text || message.content || '',
  isMine: message.is_mine ?? (message.sender_id
    ? message.sender_id === currentUserId
    : Boolean(message.sender === 'mine')),
  isExplicit: Boolean(message.isExplicit ?? message.is_explicit),
  isRead: Boolean(message.isRead ?? message.is_read),
  messageKind: message.messageKind || message.message_kind || 'chat',
  callMode: message.callMode || message.call_mode || '',
  replyToMessageId: message.replyToMessageId || message.reply_to_message_id || '',
  isPinned: Boolean(message.isPinned ?? message.is_pinned),
  reactions: Array.isArray(message.reactions) ? message.reactions : [],
  createdAt: message.createdAt || message.created_at || new Date().toISOString(),
  media: message.media || (message.media_url ? {
    url: message.media_url,
    type: message.media_type,
    name: message.media_name,
  } : null),
});

const hasRenderableMessage = message => (message.message_kind || message.messageKind) === 'call_event' ||
  Boolean(String(message.content || message.text || '').trim() ||
    message.media?.url || message.media?.dataUrl || message.media_url);

const mergeMessages = (currentMessages, incomingMessages) => {
  const messagesById = new Map(currentMessages.map(message => [message.id, message]));
  incomingMessages.forEach(message => {
    if (!message.id) return;
    messagesById.set(message.id, { ...messagesById.get(message.id), ...message });
  });
  return [...messagesById.values()].sort(
    (first, second) => Date.parse(first.createdAt) - Date.parse(second.createdAt),
  );
};

function MessageBubble({ message, isMine, revealExplicitByDefault, fontSize, theme, replyPreview, onReply, onPin, onReact, onImageClick, pinning }) {
  const { t } = useI18n();
  const [revealed, setRevealed] = useState(!message.isExplicit || revealExplicitByDefault);
  const hasMedia = Boolean(message.media?.url || message.media?.dataUrl);
  const mediaUrl = message.media?.url || message.media?.dataUrl;
  const isAudio = message.messageKind === 'voice_note' || message.media?.type?.startsWith('audio/');

  return (
    <div className={`flex ${isMine ? 'justify-end' : 'justify-start'}`}>
      <article
        className={`chat-bubble ${isMine ? 'chat-bubble--mine border-zinc-600' : 'chat-bubble--other border-zinc-800'} group relative max-w-[min(82%,560px)] border-2 px-3 py-2`}
        style={{ backgroundColor: isMine ? theme.mine : theme.other, color: theme.text }}
      >
        {message.replyToMessageId && (
          <div className="mb-2 border-l-2 border-yellow-400 bg-black/30 px-2 py-1 text-[10px] text-zinc-400">
            <span className="block font-bold text-yellow-400">{replyPreview?.isMine ? t('afterDarkUiYou') : replyPreview?.senderName || t('afterDarkUiReply')}</span>
            <span className="block max-w-[clamp(10rem,45vw,18rem)] truncate">{replyPreview?.text || t('afterDarkUiRepliedToMessage')}</span>
          </div>
        )}
        {message.isExplicit && !revealed && (
          <button type="button" onClick={() => setRevealed(true)} className="mb-2 flex w-full items-center gap-2 border-2 border-zinc-700 bg-black p-3 text-left text-[10px] font-bold text-zinc-300">
            <AlertTriangle className="h-4 w-4 shrink-0" />
            {t('afterDarkUiExplicitMediaHiddenTapReveal')}
          </button>
        )}
        {hasMedia && (
          <div className="relative mb-2 overflow-hidden">
            {isAudio ? (
              <audio src={mediaUrl} controls={revealed} className="max-w-full" aria-label={t('afterDarkUiVoiceNote')} />
            ) : message.media.type === 'video' || message.media.type?.startsWith('video/') ? (
              <video src={mediaUrl} controls={revealed} className={`max-h-[65dvh] max-w-full ${!revealed ? 'blur-xl' : ''}`} />
            ) : (
              <button
                type="button"
                disabled={!revealed}
                onClick={() => onImageClick(mediaUrl)}
                aria-label={t('afterDarkUiViewImageFullSize')}
                className="block cursor-zoom-in disabled:cursor-default"
              >
                <img src={message.media.url || message.media.dataUrl} alt={message.media.name || t('afterDarkUiSharedMedia')} className={`max-h-[65dvh] max-w-full object-contain ${!revealed ? 'blur-xl' : ''}`} />
              </button>
            )}
            {!revealed && <button type="button" onClick={() => setRevealed(true)} className="absolute inset-0" aria-label={t('afterDarkUiRevealExplicitMedia')} />}
          </div>
        )}
        {message.text && <p className={`whitespace-pre-wrap break-words ${fontSize} ${message.isExplicit && !revealed ? 'select-none blur-sm' : ''}`}>{message.text}</p>}
        {message.isExplicit && revealed && <p className="mt-1 text-[8px] font-bold uppercase tracking-widest text-zinc-500">{t('afterDarkUi18PlusContent')}</p>}
        {message.messageKind === 'call_event' && (
          <p className="mt-1 text-[9px] font-bold uppercase tracking-widest text-yellow-400">
            {t(message.callMode === 'video' ? 'afterDarkUiVideoCall' : 'afterDarkUiVoiceCall')}
          </p>
        )}
        <div className="mt-1 flex items-center justify-end gap-1 text-[8px] text-zinc-500">
          <time>{new Date(message.createdAt).toLocaleString()}</time>
          {isMine && <CheckCheck className={`h-3 w-3 ${message.isRead ? 'text-green-400' : ''}`} />}
        </div>
        <div className="mt-2 flex flex-wrap items-center gap-1 border-t border-zinc-700/70 pt-1.5">
          {CALL_REACTIONS.map(emoji => {
            const reaction = message.reactions.find(item => item.emoji === emoji);
            return (
              <button key={emoji} type="button" onClick={() => onReact(message.id, emoji)} aria-label={t('afterDarkUiReactToEmoji', { emoji })} className={`px-1.5 py-0.5 text-[10px] transition-colors ${reaction?.reacted ? 'bg-zinc-700 text-white' : 'text-zinc-500 hover:bg-zinc-800 hover:text-white'}`}>
                {emoji}{reaction?.count > 0 ? ` ${reaction.count}` : ''}
              </button>
            );
          })}
          <span className="flex-1" />
          <button type="button" onClick={() => onReply(message)} title={t('afterDarkUiReply')} aria-label={t('afterDarkUiReply')} className="p-1 text-zinc-500 hover:text-white"><Reply className="h-3.5 w-3.5" /></button>
          <button type="button" disabled={pinning} onClick={() => onPin(message)} title={t(message.isPinned ? 'afterDarkUiUnpinMessage' : 'afterDarkUiPinMessage')} aria-label={t(message.isPinned ? 'afterDarkUiUnpinMessage' : 'afterDarkUiPinMessage')} className={`p-1 disabled:opacity-50 ${message.isPinned ? 'text-yellow-400' : 'text-zinc-500 hover:text-white'}`}>
            {pinning ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : message.isPinned ? <PinOff className="h-3.5 w-3.5" /> : <Pin className="h-3.5 w-3.5" />}
          </button>
        </div>
      </article>
    </div>
  );
}

function AfterDarkCallStage({ peerName, mode }) {
  const { t } = useI18n();
  const participants = useParticipants();
  const { localParticipant } = useLocalParticipant();
  const cameraTracks = useTracks([Track.Source.Camera], { onlySubscribed: false });
  const remote = participants.find(participant => participant.identity !== localParticipant?.identity);
  const localCamera = cameraTracks.find(track => track.participant.identity === localParticipant?.identity);
  const remoteCamera = cameraTracks.find(track => track.participant.identity !== localParticipant?.identity);

  const tile = (participant, track, name, local = false) => (
    <div className="relative flex min-h-[35dvh] items-center justify-center overflow-hidden border-2 border-zinc-700 bg-zinc-950">
      {mode === 'video' && track ? (
        <VideoTrack trackRef={track} className="absolute inset-0 h-full w-full object-cover" />
      ) : (
        <div className={`flex h-20 w-20 items-center justify-center border-2 ${local ? 'border-yellow-400' : 'border-green-400'} bg-black text-2xl font-black text-white`}>
          {(participant?.name || name || '?').charAt(0).toUpperCase()}
        </div>
      )}
      <span className="absolute bottom-3 left-3 bg-black/75 px-2 py-1 text-[10px] font-black uppercase tracking-widest text-white">
        {local ? t('afterDarkUiYou') : participant?.name || name}
      </span>
      {!local && !participant && <span className="absolute top-3 right-3 text-[9px] uppercase tracking-widest text-yellow-400">{t('afterDarkUiConnecting')}</span>}
    </div>
  );

  return (
    <div className={`grid w-full min-w-0 flex-1 gap-2 p-2 sm:gap-3 sm:p-3 ${mode === 'video' ? 'md:grid-cols-2' : 'md:grid-cols-2'}`}>
      {tile(localParticipant, localCamera, t('afterDarkUiYou'), true)}
      {tile(remote, remoteCamera, peerName)}
    </div>
  );
}

export default function AfterDarkChatHub() {
  const { t } = useI18n();
  const { confirm, prompt } = useAppDialogs();
  const [searchParams] = useSearchParams();
  const location = useLocation();
  const navigate = useNavigate();
  const isCreator = useAppStore(state => state.isCreator || state.user?.isCreator || false);
  const currentUserId = useAppStore(state => state.user?.id || '');
  const currentUserName = useAppStore(state => state.user?.display_name || state.user?.name || state.user?.username || '');
  const appToken = useAppStore(state => state.token || '');
  const [selectedId, setSelectedId] = useState(searchParams.get('creator') || '');
  const [contacts, setContacts] = useState([]);
  const [conversationId, setConversationId] = useState('');
  const [messages, setMessages] = useState([]);
  const [isLoadingContacts, setIsLoadingContacts] = useState(true);
  const [isLoadingMessages, setIsLoadingMessages] = useState(false);
  const [isSending, setIsSending] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [search, setSearch] = useState('');
  const [draft, setDraft] = useSessionDraft(
    currentUserId && selectedId ? `afterdark-chat-draft:${currentUserId}:${selectedId}` : ''
  );
  const [attachment, setAttachment] = useState(null);
  const [isExplicit, setIsExplicit] = useState(false);
  const [showPayment, setShowPayment] = useState(false);
  const [revealExplicitByDefault, setRevealExplicitByDefault] = useState(false);
  const [showChatSettings, setShowChatSettings] = useState(false);
  const [chatPreferences, setChatPreferences] = useState({ theme: 'midnight', fontSize: 'normal', enterToSend: true });
  const [chatIdentity, setChatIdentity] = useState({ alias: '', displayName: '', hideIdentity: false });
  const [isSavingIdentity, setIsSavingIdentity] = useState(false);
  const [previewImage, setPreviewImage] = useState('');
  const [replyingTo, setReplyingTo] = useState(null);
  const [pinningMessageId, setPinningMessageId] = useState('');
  const [isConnectingCall, setIsConnectingCall] = useState(false);
  const [incomingCall, setIncomingCall] = useState(null);
  const [outgoingCall, setOutgoingCall] = useState(null);
  const [callToken, setCallToken] = useState('');
  const [isLiveKitConnected, setIsLiveKitConnected] = useState(false);
  const [callMode, setCallMode] = useState('audio');
  const [callPeerId, setCallPeerId] = useState('');
  const [callPeerName, setCallPeerName] = useState('');
  const [activeCallConversationId, setActiveCallConversationId] = useState('');
  const fileInputRef = useRef(null);
  const historyRef = useRef(null);
  const socketRef = useRef(null);
  const callSocketRef = useRef(null);
  const callTimeoutRef = useRef(null);
  const conversationIdRef = useRef(conversationId);
  const selectedIdRef = useRef(selectedId);
  const currentUserIdRef = useRef(currentUserId);
  const contactsRef = useRef(contacts);
  const contactRefreshRef = useRef(null);
  const isRefreshingContactsRef = useRef(false);
  const incomingCallRef = useRef(incomingCall);
  const outgoingCallRef = useRef(outgoingCall);
  const callRoomIdRef = useRef('');
  const callTokenRef = useRef(callToken);
  const callConversationRef = useRef(activeCallConversationId);
  const callSignalHandlerRef = useRef(null);
  const pendingAnswerRef = useRef(null);
  const endingCallRef = useRef('');
  conversationIdRef.current = conversationId;
  selectedIdRef.current = selectedId;
  currentUserIdRef.current = currentUserId;
  contactsRef.current = contacts;
  incomingCallRef.current = incomingCall;
  outgoingCallRef.current = outgoingCall;
  callTokenRef.current = callToken;
  callConversationRef.current = activeCallConversationId;

  const selectedContact = contacts.find(contact => contact.id === selectedId);
  const routeCreator = useMemo(
    () => {
      if (!location.state?.creator) return null;
      const creator = location.state.creator;
      const access = location.state.chatAccess || {};
      return normalizeConversation({
        ...access,
        other_user_id: access.other_user_id || creator.standardProfileId || creator.user_id,
        other_user: creator,
      });
    },
    [location.state?.creator, location.state?.chatAccess],
  );
  const selectedCreator = isCreator ? null : selectedContact || (routeCreator?.id === selectedId ? routeCreator : null);
  const selectedName = selectedContact?.name;
  const selectedAvatar = selectedContact?.avatar;
  const callDisplayName = chatIdentity.hideIdentity
    ? chatIdentity.alias || 'After Dark member'
    : chatIdentity.displayName || currentUserName || 'After Dark member';
  const hasChatAccess = Boolean(selectedContact?.hasAccess);
  const isBlocked = Boolean(selectedContact?.blockedByMe || selectedContact?.blockedMe);
  const fontSizeClass = { small: 'text-xs', normal: 'text-sm', large: 'text-base' }[chatPreferences.fontSize] || 'text-sm';
  const themeStyle = {
    midnight: { page: 'var(--app-bg)', panel: 'var(--surface)', mine: 'var(--surface-muted)', other: 'var(--surface-strong)', text: 'var(--text-primary)' },
    plum: { page: 'var(--app-bg)', panel: 'var(--surface)', mine: 'var(--accent-soft)', other: 'var(--surface-alt)', text: 'var(--text-primary)' },
    light: { page: 'var(--app-bg)', panel: 'var(--surface-strong)', mine: 'var(--accent-soft)', other: 'var(--surface)', text: 'var(--text-primary)' },
  }[chatPreferences.theme] || { page: 'var(--app-bg)', panel: 'var(--surface)', mine: 'var(--accent-soft)', other: 'var(--surface-strong)', text: 'var(--text-primary)' };
  const filteredContacts = contacts.filter(contact => contact.name.toLowerCase().includes(search.trim().toLowerCase()));
  const latestMessage = contact => contact.lastMessage;

  const refreshConversationList = useCallback(async () => {
    if (isRefreshingContactsRef.current) return;
    isRefreshingContactsRef.current = true;
    try {
      const response = await afterDarkService.getConversations();
      const records = Array.isArray(response)
        ? response
        : response?.conversations || response?.items || [];
      if (!Array.isArray(records)) throw new Error(t('afterDarkUiConversationListInvalid'));
      const normalized = records.map(normalizeConversation);
      if (routeCreator && !normalized.some(contact => contact.id === routeCreator.id)) {
        normalized.unshift(routeCreator);
      }
      setContacts(current => {
        const previousById = new Map(current.map(contact => [contact.id, contact]));
        return normalized.map(contact => {
          const previous = previousById.get(contact.id);
          return {
            ...previous,
            ...contact,
            conversationId: contact.conversationId || previous?.conversationId,
            lastMessage: contact.lastMessage || previous?.lastMessage || null,
          };
        });
      });
    } finally {
      isRefreshingContactsRef.current = false;
    }
  }, [routeCreator, t]);
  contactRefreshRef.current = refreshConversationList;

  const openConversation = useCallback(async contact => {
    setIsLoadingMessages(true);
    setLoadError('');
    try {
      const thread = contact.conversationId
        ? { conversation_id: contact.conversationId }
        : await afterDarkService.initConversation(contact.id);
      const id = thread?.conversation_id || thread?.id;
      if (!id) throw new Error(t('afterDarkUiConversationIdMissing'));
      const response = await afterDarkService.getMessages(id);
      const records = Array.isArray(response) ? response : response?.messages || response?.items || [];
      if (!Array.isArray(records)) throw new Error(t('afterDarkUiInvalidMessagesResponse'));
      setConversationId(id);
      setMessages(records.filter(hasRenderableMessage).map(message => normalizeMessage(message, currentUserId)).reverse());
      setContacts(current => current.map(item => item.id === contact.id ? {
        ...item,
        conversationId: id,
        hasAccess: thread.has_access ?? item.hasAccess,
        dmControl: thread.dm_control || item.dmControl,
        chatPriceCents: Number(thread.chat_price_cents || item.chatPriceCents || 1000),
        unreadCount: 0,
      } : item));
      await afterDarkService.markConversationRead(id);
    } catch (error) {
      setLoadError(error?.response?.data?.error || (error instanceof Error ? error.message : t('afterDarkUiConversationLoadFailed')));
    } finally {
      setIsLoadingMessages(false);
    }
  }, [currentUserId, t]);

  useEffect(() => {
    let active = true;
    Promise.all([
      afterDarkService.getConversations(),
      afterDarkService.getMySettings(),
    ]).then(([conversationResponse, settingsResponse]) => {
      if (!active) return;
      const records = Array.isArray(conversationResponse)
        ? conversationResponse
        : conversationResponse?.conversations || conversationResponse?.items || [];
      if (!Array.isArray(records)) throw new Error(t('afterDarkUiConversationListInvalid'));
      const normalized = records.map(normalizeConversation);
      const routeId = searchParams.get('creator');
      if (routeId && routeCreator && !normalized.some(contact => contact.id === routeId)) {
        normalized.unshift(routeCreator);
      }
      setContacts(normalized);
      const settings = settingsResponse?.settings || settingsResponse || {};
      setRevealExplicitByDefault(Boolean(settings.show_explicit_content ?? settings.showExplicitContent));
      setChatIdentity({
        alias: settings.chat_alias || '',
        displayName: settings.chat_display_name || '',
        hideIdentity: Boolean(settings.hide_identity_in_chat),
      });
    }).catch(error => {
      if (active) setLoadError(error?.response?.data?.error || (error instanceof Error ? error.message : t('afterDarkUiConversationsLoadFailed')));
    }).finally(() => {
      if (active) setIsLoadingContacts(false);
    });
    return () => { active = false; };
  }, [routeCreator, searchParams, t]);

  useEffect(() => {
    const refresh = () => {
      if (document.visibilityState !== 'visible') return;
      void refreshConversationList().catch(error => {
        console.warn('Could not refresh the After Dark conversation list.', error);
      });
    };
    const timer = window.setInterval(refresh, 12000);
    document.addEventListener('visibilitychange', refresh);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', refresh);
    };
  }, [refreshConversationList]);

  useEffect(() => {
    if (incomingCall) playCallRingtone();
    else stopCallRingtone();
    return () => stopCallRingtone();
  }, [incomingCall]);

  useEffect(() => {
    const preferenceKey = `afterdark-chat-preferences:${currentUserId || 'guest'}`;
    try {
      const saved = localStorage.getItem(preferenceKey);
      if (saved) setChatPreferences(current => ({ ...current, ...JSON.parse(saved) }));
    } catch (error) {
      console.warn('Could not load After Dark chat preferences.', error);
    }
  }, [currentUserId]);

  useEffect(() => {
    if (!currentUserId) return;
    try {
      localStorage.setItem(`afterdark-chat-preferences:${currentUserId}`, JSON.stringify(chatPreferences));
    } catch (error) {
      console.warn('Could not save After Dark chat preferences.', error);
    }
  }, [chatPreferences, currentUserId]);

  useEffect(() => {
    if (!conversationId) return undefined;
    let active = true;
    let socket;
    let reconnectTimer;
    let pollTimer;
    let reconnectAttempts = 0;
    let manuallyClosed = false;
    const refreshMessages = async () => {
      try {
        const response = await afterDarkService.getMessages(conversationId);
        const records = Array.isArray(response) ? response : response?.messages || response?.items || [];
        if (active && Array.isArray(records)) {
          const normalized = records.filter(hasRenderableMessage).map(message => normalizeMessage(message, currentUserId)).reverse();
          setMessages(current => mergeMessages(current, normalized));
          await afterDarkService.markConversationRead(conversationId);
          setContacts(current => current.map(contact => contact.conversationId === conversationId
            ? { ...contact, unreadCount: 0 }
            : contact));
        }
      } catch (error) {
        if (active) setLoadError(error?.response?.data?.error || t('afterDarkUiConversationLoadFailed'));
      }
    };
    const connect = () => {
      if (!active || manuallyClosed) return;
      let token = appToken;
      if (!token) {
        try {
          token = JSON.parse(localStorage.getItem('chattie-session-storage') || '{}')?.state?.token || '';
        } catch (error) {
          console.warn('Could not read the chat session token.', error);
        }
      }
      if (!token) return;
      const cleanToken = token.startsWith('Bearer ') ? token.slice(7) : token;
      const query = `?token=${encodeURIComponent(cleanToken)}`;
      const wsUrl = `${WEBSOCKET_URL}${query}`;
      try {
        socket = new WebSocket(wsUrl);
        socketRef.current = socket;
        socket.onopen = () => { reconnectAttempts = 0; };
        socket.onmessage = event => {
          try {
            const incoming = JSON.parse(event.data);
            if (incoming.type === 'ad_message' && incoming.conversation_id === conversationId) {
              void refreshMessages();
            } else if (incoming.type === 'ad_message_pin' && incoming.conversation_id === conversationId) {
              setMessages(current => current.map(message => message.id === incoming.message_id
                ? { ...message, isPinned: Boolean(incoming.is_pinned) }
                : message));
            } else if (incoming.type === 'ad_message_reaction' && incoming.conversation_id === conversationId) {
              setMessages(current => current.map(message => message.id === incoming.message_id
                ? { ...message, reactions: incoming.reactions || [] }
                : message));
            }
          } catch (error) {
            console.warn('Received an invalid After Dark chat event.', error);
          }
        };
        socket.onclose = () => {
          if (!active || manuallyClosed) return;
          reconnectAttempts += 1;
          reconnectTimer = window.setTimeout(connect, Math.min(1000 * (2 ** reconnectAttempts), 30000));
        };
        socket.onerror = () => socket?.close();
      } catch (error) {
        console.warn('Could not connect to After Dark chat updates.', error);
      }
    };
    connect();
    pollTimer = window.setInterval(() => { void refreshMessages(); }, 12000);
    return () => {
      active = false;
      manuallyClosed = true;
      window.clearTimeout(reconnectTimer);
      window.clearInterval(pollTimer);
      socket?.close();
      if (socketRef.current === socket) socketRef.current = null;
    };
  }, [conversationId, appToken, currentUserId, t]);

  useEffect(() => {
    const creatorId = searchParams.get('creator');
    if (creatorId) setSelectedId(creatorId);
  }, [searchParams]);

  useEffect(() => {
    if (!selectedId) {
      setConversationId('');
      setMessages([]);
      return;
    }
    const contact = contacts.find(item => item.id === selectedId) ||
      (routeCreator?.id === selectedId ? routeCreator : null);
    if (contact && contact.conversationId !== conversationId) void openConversation(contact);
  }, [selectedId, contacts, conversationId, routeCreator, openConversation]);

  useEffect(() => {
    if (attachment?.previewUrl) return () => URL.revokeObjectURL(attachment.previewUrl);
    return undefined;
  }, [attachment?.previewUrl]);

  useEffect(() => {
    historyRef.current?.scrollTo({ top: historyRef.current.scrollHeight, behavior: 'smooth' });
  }, [messages.length]);

  useEffect(() => {
    if (selectedCreator && conversationId && selectedContact?.dmControl === 'subscribers' && !selectedContact.hasAccess) {
      setShowPayment(true);
    }
    else setShowPayment(false);
  }, [selectedCreator, conversationId, selectedContact?.dmControl, selectedContact?.hasAccess]);

  const handleSelectContact = contact => {
    setSelectedId(contact.id);
    setAttachment(null);
    setDraft('');
    setReplyingTo(null);
    setContacts(current => current.some(item => item.id === contact.id)
      ? current.map(item => item.id === contact.id ? { ...item, ...contact } : item)
      : [contact, ...current]);
    if (!isCreator) navigate(`/afterdark/chats?creator=${encodeURIComponent(contact.id)}`, { replace: true, state: { creator: contact } });
  };

  const handleIdentityPrivacyChange = async event => {
    const hideIdentity = event.target.checked;
    setIsSavingIdentity(true);
    try {
      await afterDarkService.updateSettings({ hide_identity_in_chat: hideIdentity });
      setChatIdentity(current => ({ ...current, hideIdentity }));
      toast.success(t('afterDarkUiIdentityPreferenceSaved'));
    } catch (error) {
      toast.error(error?.response?.data?.error || t('afterDarkUiIdentityPreferenceSaveFailed'));
    } finally {
      setIsSavingIdentity(false);
    }
  };

  const handleAttachment = async event => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    const fileType = file.type.toLowerCase();
    const isAudio = fileType.startsWith('audio/') || /\.(mp3|wav|ogg|m4a|aac|flac|webm)$/i.test(file.name);
    if (!fileType.startsWith('image/') && !fileType.startsWith('video/') && !isAudio) {
      toast.error(t('afterDarkUiChooseChatAttachment'));
      return;
    }
    if (file.size > 20 * 1024 * 1024) {
      toast.error(t('afterDarkUiAttachmentMax20Mb'));
      return;
    }
    setAttachment({
      file,
      previewUrl: URL.createObjectURL(file),
      name: file.name,
      type: fileType || (isAudio ? 'audio/mpeg' : 'image'),
    });
    if (!isAudio) setIsExplicit(true);
  };

  const handleSend = async event => {
    event.preventDefault();
    if (!selectedId || !conversationId || (!draft.trim() && !attachment) || !hasChatAccess) return;
    setIsSending(true);
    try {
      let mediaAssetId;
      if (attachment) {
        const upload = await afterDarkService.uploadMessageAttachment(conversationId, attachment.file);
        mediaAssetId = upload?.media_asset_id || upload?.asset_id || upload?.id;
        if (!mediaAssetId) throw new Error(t('afterDarkUiMediaAttachmentIdMissing'));
      }
      const message = await afterDarkService.sendMessage(conversationId, {
        content: draft.trim(),
        is_explicit: isExplicit,
        media_asset_id: mediaAssetId,
        reply_to_message_id: replyingTo?.id || '',
      });
      const sentMessage = normalizeMessage(message, currentUserId);
      setMessages(current => mergeMessages(current, [sentMessage]));
      setContacts(current => current.map(contact => contact.id === selectedId ? { ...contact, lastMessage: sentMessage, unreadCount: 0 } : contact));
      setDraft('');
      setAttachment(null);
      setIsExplicit(false);
      setReplyingTo(null);
    } catch (error) {
      setLoadError(error?.response?.data?.error || (error instanceof Error ? error.message : t('afterDarkUiSendMessageFailed')));
    } finally {
      setIsSending(false);
    }
  };

  const handlePaymentSuccess = () => {
    if (!selectedCreator) return;
    setContacts(current => current.map(contact => contact.id === selectedId ? { ...contact, hasAccess: true } : contact));
    setShowPayment(false);
  };

  const pinnedMessages = useMemo(() => messages.filter(message => message.isPinned), [messages]);
  const latestPinnedMessage = pinnedMessages[pinnedMessages.length - 1];

  const handlePinMessage = async message => {
    if (!conversationId || pinningMessageId) return;
    const pinned = !message.isPinned;
    setPinningMessageId(message.id);
    try {
      await afterDarkService.pinMessage(conversationId, message.id, pinned);
      setMessages(current => current.map(item => item.id === message.id ? { ...item, isPinned: pinned } : item));
    } catch (error) {
      setLoadError(error?.response?.data?.error || t('afterDarkUiPinnedMessageUpdateFailed'));
    } finally {
      setPinningMessageId('');
    }
  };

  const handleReaction = async (messageId, emoji) => {
    if (!conversationId) return;
    try {
      const result = await afterDarkService.toggleMessageReaction(conversationId, messageId, emoji);
      setMessages(current => current.map(message => message.id === messageId
        ? { ...message, reactions: result.reactions || [] }
        : message));
    } catch (error) {
      setLoadError(error?.response?.data?.error || t('afterDarkUiReactionUpdateFailed'));
    }
  };

  const appendCallEvent = message => {
    const normalized = normalizeMessage(message, currentUserIdRef.current);
    if (conversationIdRef.current === normalized.conversationId) {
      setMessages(current => current.some(item => item.id === normalized.id) ? current : [...current, normalized]);
    }
    setContacts(current => current.map(contact => contact.conversationId === normalized.conversationId
      ? { ...contact, lastMessage: normalized }
      : contact));
  };

  const recordCallEvent = async (targetConversationId, event, mode) => {
    const message = await afterDarkService.recordConversationCallEvent(targetConversationId, event, mode);
    appendCallEvent(message);
  };

  const waitForCallSocket = () => new Promise((resolve, reject) => {
    const socket = callSocketRef.current;
    if (socket?.readyState === WebSocket.OPEN) {
      resolve(socket);
      return;
    }
    const startedAt = Date.now();
    const timer = window.setInterval(() => {
      const currentSocket = callSocketRef.current;
      if (currentSocket?.readyState === WebSocket.OPEN) {
        window.clearInterval(timer);
        resolve(currentSocket);
      } else if (Date.now() - startedAt > 8000) {
        window.clearInterval(timer);
        reject(new Error(t('afterDarkUiCallSignalingUnavailable')));
      }
    }, 100);
  });

  const sendCallSignal = async (type, targetId, extra = {}) => {
    const socket = await waitForCallSocket();
    socket.send(JSON.stringify({ type, target_id: targetId, from: currentUserIdRef.current, ...extra }));
  };

  const clearCallTimeout = () => {
    if (callTimeoutRef.current) {
      window.clearTimeout(callTimeoutRef.current);
      callTimeoutRef.current = null;
    }
  };

  const resetCallState = () => {
    clearCallTimeout();
    incomingCallRef.current = null;
    outgoingCallRef.current = null;
    pendingAnswerRef.current = null;
    endingCallRef.current = '';
    callRoomIdRef.current = '';
    callTokenRef.current = '';
    callConversationRef.current = '';
    setIncomingCall(null);
    setOutgoingCall(null);
    setCallToken('');
    setIsLiveKitConnected(false);
    setCallPeerId('');
    setCallPeerName('');
    setActiveCallConversationId('');
  };

  const handleCallSignal = incoming => {
    if (incoming.type === 'incoming_call') {
      const callerId = incoming.from || incoming.sender_id;
      if (!callerId || callerId === currentUserIdRef.current || !incoming.conversation_id) return;
      if (incoming.room_id !== getAfterDarkCallRoomId(callerId, currentUserIdRef.current)) return;
      if (incomingCallRef.current?.roomId === incoming.room_id) return;
      if (callTokenRef.current || outgoingCallRef.current || incomingCallRef.current) {
        void sendCallSignal('call_rejected', callerId, { room_id: incoming.room_id, reason: 'busy' })
          .catch(error => console.warn('Could not decline a busy call:', error));
        return;
      }
      const knownContact = contactsRef.current.find(contact => contact.id === callerId);
      const callerName = knownContact?.name || 'After Dark member';
      const call = {
        fromId: callerId,
        fromName: callerName,
        roomId: incoming.room_id,
        conversationId: incoming.conversation_id,
        mode: incoming.mode === 'video' ? 'video' : 'audio',
      };
      incomingCallRef.current = call;
      callRoomIdRef.current = call.roomId;
      setContacts(current => current.some(contact => contact.id === callerId)
        ? current.map(contact => contact.id === callerId ? { ...contact, conversationId: call.conversationId } : contact)
        : [{ id: callerId, conversationId: call.conversationId, name: callerName, avatar: '', hasAccess: true }, ...current]);
      setSelectedId(callerId);
      void openConversation({
        ...(knownContact || {}),
        id: callerId,
        name: callerName,
        conversationId: call.conversationId,
      });
      setIncomingCall(call);
      return;
    }

    if (incoming.type === 'call_answered') {
      const pending = outgoingCallRef.current;
      const senderId = incoming.sender_id || incoming.from;
      if (!pending || pending.roomId !== incoming.room_id || senderId !== pending.targetId) return;
      clearCallTimeout();
      outgoingCallRef.current = null;
      setOutgoingCall(null);
      callRoomIdRef.current = pending.roomId;
      setCallToken(pending.token);
      callTokenRef.current = pending.token;
      setCallMode(pending.mode);
      setCallPeerId(pending.targetId);
      setCallPeerName(pending.targetName);
      setActiveCallConversationId(pending.conversationId);
      void recordCallEvent(pending.conversationId, 'connected', pending.mode)
        .catch(error => console.error('Could not save After Dark call history:', error));
      return;
    }

    if (incoming.type === 'call_rejected' || incoming.type === 'call_cancelled') {
      const senderId = incoming.sender_id || incoming.from;
      if (outgoingCallRef.current?.roomId === incoming.room_id &&
        senderId === outgoingCallRef.current.targetId) {
        resetCallState();
      }
      if (incomingCallRef.current?.roomId === incoming.room_id &&
        senderId === incomingCallRef.current.fromId) {
        resetCallState();
      }
      return;
    }

    if (incoming.type === 'call_ended' && callRoomIdRef.current === incoming.room_id &&
      (incoming.sender_id || incoming.from) === callPeerId) {
      resetCallState();
    }
  };

  callSignalHandlerRef.current = handleCallSignal;

  useEffect(() => {
    let active = true;
    let socket;
    let reconnectTimer;
    let attempts = 0;
    const connect = () => {
      if (!active) return;
      let token = appToken;
      if (!token) {
        try {
          token = JSON.parse(localStorage.getItem('chattie-session-storage') || '{}')?.state?.token || '';
        } catch (error) {
          console.warn('Could not read the call signaling token.', error);
        }
      }
      if (!token) return;
      const cleanToken = token.startsWith('Bearer ') ? token.slice(7) : token;
      const query = `?token=${encodeURIComponent(cleanToken)}`;
      const url = `${WEBSOCKET_URL}${query}`;
      socket = new WebSocket(url);
      callSocketRef.current = socket;
      socket.onopen = () => { attempts = 0; };
      socket.onmessage = event => {
        try {
          const incoming = JSON.parse(event.data);
          if (incoming.type === 'ad_message') {
            void contactRefreshRef.current?.().catch(error => {
              console.warn('Could not refresh After Dark conversations after a message.', error);
            });
          }
          if (['incoming_call', 'call_answered', 'call_rejected', 'call_ended', 'call_cancelled'].includes(incoming.type)) {
            callSignalHandlerRef.current?.(incoming);
          }
        } catch (error) {
          console.warn('Received an invalid private-call event.', error);
        }
      };
      socket.onclose = () => {
        if (!active) return;
        attempts += 1;
        reconnectTimer = window.setTimeout(connect, Math.min(1000 * (2 ** attempts), 30000));
      };
      socket.onerror = () => socket?.close();
    };
    connect();
    return () => {
      active = false;
      window.clearTimeout(reconnectTimer);
      socket?.close();
      if (callSocketRef.current === socket) callSocketRef.current = null;
    };
  }, [appToken]);

  const startCall = async mode => {
    if (!conversationId || !selectedContact || !hasChatAccess || isBlocked || callTokenRef.current || outgoingCallRef.current) return;
    setIsConnectingCall(true);
    setCallMode(mode);
    try {
      const response = await afterDarkService.getConversationCallToken(conversationId, callDisplayName);
      const targetId = response?.target_user_id || selectedContact.id;
      if (!response?.token || response.room_id !== getAfterDarkCallRoomId(currentUserId, targetId)) {
        throw new Error(t('afterDarkUiCallTokenMismatch'));
      }
      const pending = {
        roomId: response.room_id,
        mode,
        token: response.token,
        targetId,
        targetName: selectedContact.name,
        conversationId,
      };
      endingCallRef.current = '';
      setIsLiveKitConnected(false);
      pendingAnswerRef.current = null;
      outgoingCallRef.current = pending;
      callRoomIdRef.current = pending.roomId;
      setOutgoingCall(pending);
      await sendCallSignal('incoming_call', pending.targetId, {
        room_id: pending.roomId,
        conversation_id: conversationId,
        from_name: callDisplayName,
        mode,
      });
      void recordCallEvent(conversationId, 'started', mode)
        .catch(error => console.error('Could not save After Dark call history:', error));
      clearCallTimeout();
      if (outgoingCallRef.current?.roomId === pending.roomId) {
        callTimeoutRef.current = window.setTimeout(() => {
          if (outgoingCallRef.current?.roomId !== pending.roomId) return;
          void sendCallSignal('call_cancelled', pending.targetId, { room_id: pending.roomId })
            .catch(error => console.warn('Could not notify the recipient about the missed call:', error));
          void recordCallEvent(conversationId, 'missed', mode)
            .catch(error => console.error('Could not save missed-call history:', error));
          resetCallState();
        }, 45000);
      }
    } catch (error) {
      resetCallState();
      setLoadError(error?.response?.data?.error || error.message || t('afterDarkUiStartCallFailed'));
    } finally {
      setIsConnectingCall(false);
    }
  };

  const acceptCall = async () => {
    const call = incomingCallRef.current;
    if (!call || isConnectingCall) return;
    setIsConnectingCall(true);
    try {
      const response = await afterDarkService.getConversationCallToken(call.conversationId, callDisplayName);
      if (!response?.token || response.room_id !== call.roomId) {
        throw new Error(t('afterDarkUiIncomingCallTokenMismatch'));
      }
      pendingAnswerRef.current = call;
      endingCallRef.current = '';
      callRoomIdRef.current = call.roomId;
      setCallMode(call.mode);
      setCallToken(response.token);
      callTokenRef.current = response.token;
      setCallPeerId(call.fromId);
      setCallPeerName(call.fromName);
      setActiveCallConversationId(call.conversationId);
      incomingCallRef.current = null;
      setIncomingCall(null);
      setIsLiveKitConnected(false);
    } catch (error) {
      setLoadError(error?.response?.data?.error || error.message || t('afterDarkUiAnswerCallFailed'));
    } finally {
      setIsConnectingCall(false);
    }
  };

  const rejectCall = () => {
    const call = incomingCallRef.current;
    if (!call) return;
    void sendCallSignal('call_rejected', call.fromId, { room_id: call.roomId })
      .catch(error => console.warn('Could not decline this call:', error));
    void recordCallEvent(call.conversationId, 'declined', call.mode)
      .catch(error => console.error('Could not save declined-call history:', error));
    resetCallState();
  };

  const handleLiveKitConnected = async () => {
    setIsLiveKitConnected(true);
    const pending = pendingAnswerRef.current;
    if (!pending) return;
    try {
      await sendCallSignal('call_answered', pending.fromId, { room_id: pending.roomId });
      if (pendingAnswerRef.current === pending) pendingAnswerRef.current = null;
    } catch (error) {
      console.error('Could not confirm the connected After Dark call:', error);
      setLoadError(error?.message || t('afterDarkUiCallConnectionFailed'));
      try {
        await sendCallSignal('call_rejected', pending.fromId, {
          room_id: pending.roomId,
          reason: 'connection_failed',
        });
      } catch (signalError) {
        console.warn('Could not notify the caller about the failed After Dark call:', signalError);
      }
      resetCallState();
    }
  };

  const endCall = () => {
    const activeRoomId = callRoomIdRef.current;
    if (!activeRoomId || endingCallRef.current === activeRoomId) return;
    endingCallRef.current = activeRoomId;
    const peerId = callPeerId || incomingCallRef.current?.fromId || outgoingCallRef.current?.targetId;
    const targetConversationId = activeCallConversationId || incomingCallRef.current?.conversationId || outgoingCallRef.current?.conversationId;
    const pending = pendingAnswerRef.current;
    if (peerId) {
      const signalType = pending ? 'call_rejected' : 'call_ended';
      void sendCallSignal(signalType, peerId, {
        room_id: activeRoomId,
        ...(pending ? { reason: 'connection_failed' } : {}),
      }).catch(error => console.warn('Could not notify the other participant that the call ended:', error));
    }
    if (targetConversationId && !pending) {
      void recordCallEvent(targetConversationId, 'ended', callMode)
        .catch(error => console.error('Could not save ended-call history:', error));
    }
    resetCallState();
  };

  const handleBlock = async () => {
    if (!conversationId || !selectedContact || selectedContact.blockedMe) return;
    const shouldBlock = !selectedContact.blockedByMe;
    if (shouldBlock && !await confirm(t('afterDarkUiBlockPersonConfirm', { name: selectedContact.name }), {
      title: t('afterDarkUiBlockContactTitle'),
      confirmLabel: t('afterDarkUiBlock'),
      tone: 'danger',
    })) return;
    try {
      await afterDarkService.setConversationBlock(conversationId, shouldBlock);
      setContacts(current => current.map(contact => contact.id === selectedId
        ? { ...contact, blockedByMe: shouldBlock }
        : contact));
    } catch (error) {
      setLoadError(error?.response?.data?.error || t('afterDarkUiBlockSettingUpdateFailed'));
    }
  };

  const handleReport = async () => {
    if (!selectedContact) return;
    const reason = await prompt(t('afterDarkUiReportPersonPrompt', { name: selectedContact.name }), {
      title: t('afterDarkUiReportContactTitle'),
      inputLabel: t('afterDarkUiReason'),
      placeholder: t('afterDarkUiReportReasonPlaceholder'),
      defaultValue: t('afterDarkUiHarassment'),
    });
    if (!reason?.trim()) return;
    const details = (await prompt(t('afterDarkUiHelpfulDetailsOptional'), {
      title: t('afterDarkUiReportDetails'),
      inputLabel: t('afterDarkUiDetails'),
      placeholder: t('afterDarkUiOptional'),
    })) || '';
    try {
      await afterDarkService.submitReport({
        target_type: 'user',
        target_id: selectedContact.id,
        reason: reason.trim(),
        details: details.trim(),
      });
      toast.success(t('afterDarkUiReportSentTrustSafety'));
    } catch (error) {
      setLoadError(error?.response?.data?.error || 'Could not submit your report.');
    }
  };

  return (
    <div className="chat-theme-sharp flex h-full min-h-0 min-w-0 flex-1 flex-col overflow-hidden font-mono text-zinc-300" style={{ backgroundColor: themeStyle.page, color: themeStyle.text }}>
      <header className="flex shrink-0 flex-col justify-between gap-4 border-b-2 border-zinc-800 bg-zinc-950 px-4 py-4 sm:flex-row sm:items-center md:px-6">
        <div className="hidden min-w-0 items-center gap-3 md:flex">
          <div className="border-2 border-zinc-600 bg-black p-2.5"><MessageCircle className="h-5 w-5 text-white" /></div>
          <div>
            <h1 className="text-lg font-black uppercase tracking-widest text-white">{t(isCreator ? 'afterDarkUiCustomerMessages' : 'afterDarkUiAfterDarkChats')}</h1>
            <p className="mt-0.5 text-[10px] uppercase tracking-widest text-zinc-500">{t(isCreator ? 'afterDarkUiPrivateSubscriberConversations' : 'afterDarkUiConversationsWithCreators')}</p>
          </div>
        </div>
        <button type="button" onClick={() => navigate('/afterdark/feed')} className="flex shrink-0 items-center gap-2 border-2 border-zinc-800 px-3 py-2 text-xs font-bold uppercase tracking-widest text-zinc-400 transition-colors hover:border-white hover:text-white">
          <ArrowLeft className="h-4 w-4" /><span className="hidden sm:inline">{t('afterDarkUiBackToFeed')}</span>
        </button>
      </header>

      <div className="flex min-h-0 flex-1">
        <aside className={`${selectedId ? 'hidden md:flex' : 'flex'} min-h-0 w-full shrink-0 flex-col border-r-2 border-zinc-800 bg-black md:w-[clamp(16rem,24vw,22rem)]`}>
          <div className="p-4">
            <label className="relative block">
              <Search className="absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-zinc-500" />
              <input value={search} onChange={event => setSearch(event.target.value)} placeholder={t('afterDarkUiSearchConversations')} className="w-full border-2 border-zinc-800 bg-black py-3 pl-10 pr-3 text-xs text-white outline-none placeholder:text-zinc-600 focus:border-white" />
            </label>
          </div>
          <div className="flex gap-5 border-b-2 border-zinc-800 px-5 text-[10px] font-bold uppercase tracking-widest">
            <span className="border-b-2 border-white pb-3 text-white">{t('afterDarkUiAllChats')}</span>
            <span className="pb-3 text-zinc-500">{t(isCreator ? 'afterDarkUiCustomers' : 'afterDarkUiCreators')}</span>
          </div>
          <div className="flex-1 overflow-y-auto">
            {isLoadingContacts ? (
              <p role="status" className="p-6 text-center text-sm text-zinc-500">{t('afterDarkUiLoadingConversations')}</p>
            ) : filteredContacts.map(contact => {
              const last = latestMessage(contact);
              const isSelected = selectedId === contact.id;
              return (
                <button key={contact.id} type="button" onClick={() => handleSelectContact(contact)} className={`flex w-full items-center gap-3 border-b-2 border-zinc-900 px-4 py-3.5 text-left transition-colors hover:bg-zinc-950 ${isSelected ? 'bg-zinc-950' : 'bg-black'}`}>
                  <div className="relative flex h-12 w-12 shrink-0 items-center justify-center border-2 border-zinc-700 bg-zinc-950 text-sm font-black text-zinc-500">
                    <span aria-hidden="true">{contact.name?.charAt(0)?.toUpperCase() || '?'}</span>
                    {contact.avatar && <img src={contact.avatar} alt="" onError={event => event.currentTarget.remove()} className="absolute inset-0 h-full w-full object-cover" />}
                    {contact.online && <span className="absolute bottom-0 right-0 h-3 w-3 border-2 border-black bg-white" />}
                  </div>
                  <span className="min-w-0 flex-1">
                    <span className="flex items-center justify-between gap-2">
                      <span className="truncate text-sm font-semibold text-white">{contact.name}</span>
                      <span className="flex shrink-0 items-center gap-2">
                        {last?.created_at || last?.createdAt ? <span className="text-[10px] text-zinc-600">{new Date(last.created_at || last.createdAt).toLocaleDateString()}</span> : null}
                        {contact.unreadCount > 0 && <span title={t('afterDarkUiUnreadMessages', { count: contact.unreadCount })} className="flex h-5 min-w-5 items-center justify-center rounded-full bg-amber-400 px-1 text-[9px] font-black text-black">{contact.unreadCount > 99 ? '99+' : contact.unreadCount}</span>}
                      </span>
                    </span>
                    <span className="mt-1 block truncate text-xs text-zinc-500">{last ? `${last.isMine || last.is_mine ? `${t('afterDarkUiYou')}: ` : ''}${last.text || last.content || t('afterDarkUiSharedMedia')}` : t('afterDarkUiStartConversation')}</span>
                  </span>
                </button>
              );
            })}
            {!isLoadingContacts && filteredContacts.length === 0 && <p className="p-6 text-center text-sm text-zinc-500">{t('afterDarkUiNoConversationsFound')}</p>}
          </div>
          <div className="flex items-center gap-2 border-t-2 border-zinc-800 p-3 text-[10px] uppercase tracking-widest text-zinc-500"><ShieldCheck className="h-4 w-4 text-zinc-400" /> {t('afterDarkUiAdultChatSpace')}</div>
        </aside>

        <section className={`${selectedId ? 'flex' : 'hidden md:flex'} min-h-0 min-w-0 flex-1 flex-col bg-black`}>
          {selectedName ? (
            <>
              <header className="flex shrink-0 items-center gap-3 border-b-2 border-zinc-800 px-4 py-3 md:px-6" style={{ backgroundColor: themeStyle.panel }}>
                <button type="button" onClick={() => { setSelectedId(''); navigate('/afterdark/chats', { replace: true }); }} className="mr-1 border-2 border-zinc-800 p-2 text-zinc-400 transition-colors hover:border-white hover:text-white md:hidden" aria-label={t('afterDarkUiBackToConversations')}><ArrowLeft className="h-4 w-4" /></button>
                <div className="relative flex h-10 w-10 shrink-0 items-center justify-center border-2 border-zinc-700 bg-black text-xs font-black text-zinc-500">
                  <span aria-hidden="true">{selectedName?.charAt(0)?.toUpperCase() || '?'}</span>
                  {selectedAvatar && <img src={selectedAvatar} alt="" onError={event => event.currentTarget.remove()} className="absolute inset-0 h-full w-full object-cover" />}
                </div>
                <div className="min-w-0 flex-1">
                  <h2 className="truncate text-sm font-semibold text-white">{selectedName}</h2>
                  <p className="text-[10px] uppercase tracking-widest text-zinc-500">{t(isCreator ? 'afterDarkUiSubscriberConversation' : selectedCreator?.online ? 'afterDarkUiOnlineNow' : 'afterDarkUiCreator')}</p>
                </div>
                <button type="button" onClick={() => void startCall('audio')} disabled={!hasChatAccess || isBlocked || isConnectingCall || Boolean(outgoingCall)} aria-label={t('afterDarkUiStartVoiceCall')} title={t('afterDarkUiVoiceCall')} className="border-2 border-zinc-800 p-2 text-zinc-400 hover:border-green-500 hover:text-green-400 disabled:cursor-not-allowed disabled:opacity-40"><Phone className="h-4 w-4" /></button>
                <button type="button" onClick={() => void startCall('video')} disabled={!hasChatAccess || isBlocked || isConnectingCall || Boolean(outgoingCall)} aria-label={t('afterDarkUiStartVideoCall')} title={t('afterDarkUiVideoCall')} className="border-2 border-zinc-800 p-2 text-zinc-400 hover:border-green-500 hover:text-green-400 disabled:cursor-not-allowed disabled:opacity-40"><Video className="h-4 w-4" /></button>
                <button type="button" onClick={() => setShowChatSettings(value => !value)} aria-label={t('afterDarkUiChatPreferences')} title={t('afterDarkUiChatPreferences')} className="border-2 border-zinc-800 p-2 text-zinc-400 hover:border-white hover:text-white"><Settings2 className="h-4 w-4" /></button>
                <button type="button" onClick={handleReport} aria-label={t('afterDarkUiReportConversationPartner')} title={t('afterDarkUiReport')} className="border-2 border-zinc-800 p-2 text-zinc-400 hover:border-amber-500 hover:text-amber-400"><Flag className="h-4 w-4" /></button>
                <button type="button" onClick={handleBlock} disabled={!conversationId || selectedContact?.blockedMe} aria-label={t(selectedContact?.blockedByMe ? 'afterDarkUiUnblockConversationPartner' : 'afterDarkUiBlockConversationPartner')} title={t(selectedContact?.blockedByMe ? 'afterDarkUiUnblock' : 'afterDarkUiBlock')} className="border-2 border-zinc-800 p-2 text-zinc-400 hover:border-red-500 hover:text-red-400 disabled:cursor-not-allowed disabled:opacity-40"><Ban className="h-4 w-4" /></button>
                <span className="hidden shrink-0 border-2 border-zinc-700 bg-black px-2.5 py-1 text-[9px] font-bold uppercase tracking-widest text-zinc-300 sm:inline">{t('afterDarkUiAdultChatBadge')}</span>
              </header>

              {showChatSettings && (
                <div className="flex flex-wrap items-center gap-4 border-b border-zinc-800 px-4 py-3 text-xs" style={{ backgroundColor: themeStyle.panel }}>
                  <label className="flex items-start gap-2 text-zinc-400">
                    <input type="checkbox" checked={chatIdentity.hideIdentity} disabled={isSavingIdentity} onChange={handleIdentityPrivacyChange} />
                    <span>
                      <span className="block text-white">{t('afterDarkUiHideMyIdentity')}</span>
                      <span className="block max-w-sm text-[10px] text-zinc-500">{t('afterDarkUiHideMyIdentityDescription')}</span>
                    </span>
                  </label>
                  <label className="flex items-center gap-2 text-zinc-400">{t('afterDarkUiTheme')}
                    <select value={chatPreferences.theme} onChange={event => setChatPreferences(current => ({ ...current, theme: event.target.value }))} className="border border-zinc-700 bg-black px-2 py-1 text-white">
                      <option value="midnight">{t('afterDarkUiMidnight')}</option><option value="plum">{t('afterDarkUiPlum')}</option><option value="light">{t('afterDarkUiLight')}</option>
                    </select>
                  </label>
                  <label className="flex items-center gap-2 text-zinc-400">{t('afterDarkUiTextSize')}
                    <select value={chatPreferences.fontSize} onChange={event => setChatPreferences(current => ({ ...current, fontSize: event.target.value }))} className="border border-zinc-700 bg-black px-2 py-1 text-white">
                      <option value="small">{t('afterDarkUiSmall')}</option><option value="normal">{t('afterDarkUiNormal')}</option><option value="large">{t('afterDarkUiLarge')}</option>
                    </select>
                  </label>
                  <label className="flex items-center gap-2 text-zinc-400"><input type="checkbox" checked={chatPreferences.enterToSend} onChange={event => setChatPreferences(current => ({ ...current, enterToSend: event.target.checked }))} /> {t('afterDarkUiEnterToSend')}</label>
                </div>
              )}
              {selectedContact?.blockedByMe && <p role="status" className="border-b border-amber-900 bg-amber-950/30 p-3 text-xs text-amber-200">{t('afterDarkUiYouBlockedThisPerson')}</p>}
              {selectedContact?.blockedMe && <p role="status" className="border-b border-amber-900 bg-amber-950/30 p-3 text-xs text-amber-200">{t('afterDarkUiPersonBlockedYou')}</p>}
              {loadError && <p role="alert" className="border-b-2 border-red-900 bg-black p-3 text-xs text-red-500">{loadError}</p>}
              {latestPinnedMessage && (
                <button type="button" onClick={() => document.getElementById(`ad-message-${latestPinnedMessage.id}`)?.scrollIntoView({ behavior: 'smooth', block: 'center' })} className="flex shrink-0 items-center gap-2 border-b border-zinc-800 bg-zinc-950 px-4 py-2 text-left text-xs text-zinc-300 hover:bg-zinc-900">
                  <Pin className="h-3.5 w-3.5 text-yellow-400" />
                  <span className="font-bold uppercase tracking-widest text-yellow-400">{pinnedMessages.length > 1 ? t('afterDarkUiPinnedCount', { count: pinnedMessages.length }) : t('afterDarkUiPinned')}</span>
                  <span className="truncate">{latestPinnedMessage.text || t('afterDarkUiAttachment')}</span>
                </button>
              )}
              {outgoingCall && (
                <div className="flex shrink-0 items-center gap-2 border-b border-zinc-800 bg-zinc-950 px-4 py-2 text-xs text-yellow-400">
                  <Phone className="h-3.5 w-3.5 animate-pulse" /> Calling {outgoingCall.targetName} · waiting for answer
                  <button type="button" onClick={() => {
                    void sendCallSignal('call_cancelled', outgoingCall.targetId, { room_id: outgoingCall.roomId })
                      .catch(error => console.warn('Could not cancel the outgoing call:', error));
                    void recordCallEvent(outgoingCall.conversationId, 'missed', outgoingCall.mode)
                      .catch(error => console.error('Could not save cancelled-call history:', error));
                    resetCallState();
                  }} className="ml-auto border border-zinc-700 px-2 py-1 text-[9px] font-bold uppercase tracking-widest text-zinc-300 hover:border-red-500 hover:text-red-400">{t('afterDarkUiCancel')}</button>
                </div>
              )}
              <div ref={historyRef} className="flex-1 space-y-4 overflow-y-auto px-4 py-5 md:px-8" style={{ backgroundColor: themeStyle.page }}>
                {isLoadingMessages ? (
                  <p role="status" className="text-center text-xs text-zinc-500">{t('afterDarkUiLoadingMessages')}</p>
                ) : messages.length === 0 ? (
                  <div className="flex h-full flex-col items-center justify-center text-center">
                    <MessageCircle className="mb-3 h-9 w-9 text-zinc-700" />
                    <h3 className="text-sm font-semibold text-zinc-300">{t('afterDarkUiNoMessagesYet')}</h3>
                    <p className="mt-1 max-w-xs text-xs leading-relaxed text-zinc-500">{t(isCreator ? 'afterDarkUiSayHelloSubscriber' : 'afterDarkUiUnlockPrivateConversationToMessage')}</p>
                  </div>
                ) : messages.map(message => (
                  <div key={message.id} id={`ad-message-${message.id}`}>
                    <MessageBubble
                      message={message}
                      isMine={message.isMine}
                      revealExplicitByDefault={revealExplicitByDefault}
                      fontSize={fontSizeClass}
                      theme={themeStyle}
                      replyPreview={messages.find(item => item.id === message.replyToMessageId)}
                      onReply={setReplyingTo}
                      onPin={handlePinMessage}
                      onReact={handleReaction}
                      onImageClick={setPreviewImage}
                      pinning={pinningMessageId === message.id}
                    />
                  </div>
                ))}
              </div>

              {hasChatAccess && !isBlocked ? (
                <form onSubmit={handleSend} className="shrink-0 border-t border-zinc-800 bg-black/70 p-3 md:p-4">
                  {replyingTo && (
                    <div className="mb-2 flex items-center gap-2 border-l-2 border-yellow-400 bg-zinc-950 px-3 py-2">
                      <Reply className="h-4 w-4 text-yellow-400" />
                      <span className="min-w-0 flex-1 truncate text-xs text-zinc-300">{t('afterDarkUiReplyingTo', { name: replyingTo.isMine ? t('afterDarkUiYourMessage') : selectedName, text: replyingTo.text || t('afterDarkUiAttachment') })}</span>
                      <button type="button" onClick={() => setReplyingTo(null)} aria-label={t('afterDarkUiCancelReply')} className="p-1 text-zinc-500 hover:text-white"><X className="h-4 w-4" /></button>
                    </div>
                  )}
                  {attachment && (
                    <div className="mb-3 flex items-center gap-3 border-2 border-zinc-800 bg-zinc-950 p-2">
                      {attachment.type.startsWith('audio/') ? <audio controls src={attachment.previewUrl} className="max-w-48" aria-label={t('afterDarkUiVoiceNote')} /> : attachment.type.startsWith('video/') ? <Video className="h-8 w-8 text-zinc-500" /> : <img src={attachment.previewUrl} alt={t('afterDarkUiAttachmentPreview')} className="h-12 w-12 object-cover" />}
                      <div className="min-w-0 flex-1"><p className="truncate text-xs text-white">{attachment.name}</p><p className="text-[10px] text-zinc-500">{attachment.type.startsWith('audio/') ? t('afterDarkUiVoiceNote') : t('afterDarkUiExplicitAttachmentWarning')}</p></div>
                      <button type="button" onClick={() => setAttachment(null)} aria-label={t('afterDarkUiRemoveAttachment')} className="p-2 text-zinc-500 hover:text-white"><X className="h-4 w-4" /></button>
                    </div>
                  )}
                  <div className="flex items-end gap-2 border-2 border-zinc-800 bg-zinc-950 p-2">
                    <button type="button" onClick={() => fileInputRef.current?.click()} title={t('afterDarkUiAttachChatMedia')} className="border-2 border-transparent p-2 text-zinc-400 transition-colors hover:border-zinc-700 hover:text-white"><Paperclip className="h-5 w-5" /></button>
                    <input ref={fileInputRef} type="file" accept="image/*,video/*,audio/*" onChange={handleAttachment} className="hidden" />
                    <textarea value={draft} onChange={event => setDraft(event.target.value)} onKeyDown={event => { if (chatPreferences.enterToSend && event.key === 'Enter' && !event.shiftKey) { event.preventDefault(); event.currentTarget.form.requestSubmit(); } }} rows={1} placeholder={t('afterDarkUiWriteMessage')} className={`max-h-[35dvh] min-h-[clamp(2.5rem,7vh,4rem)] flex-1 resize-y bg-transparent px-2 py-2 ${fontSizeClass} text-white outline-none placeholder:text-zinc-600`} />
                    <button type="button" onClick={() => setIsExplicit(value => !value)} aria-pressed={isExplicit} title={t('afterDarkUiMarkMessageExplicit')} className={`border-2 border-transparent p-2.5 transition-colors ${isExplicit ? 'border-zinc-600 bg-zinc-900 text-white' : 'text-zinc-500 hover:border-zinc-700 hover:text-white'}`}><AlertTriangle className="h-5 w-5" /></button>
                    <button type="submit" disabled={isSending || (!draft.trim() && !attachment)} aria-label={t('afterDarkUiSendMessage')} className="border-2 border-white bg-white p-2.5 text-black transition-colors hover:bg-zinc-200 disabled:cursor-not-allowed disabled:border-zinc-800 disabled:bg-zinc-800 disabled:text-zinc-500">{isSending ? '…' : <Send className="h-5 w-5" />}</button>
                  </div>
                  <div className="mt-2 flex flex-wrap items-center justify-between gap-2 px-1 text-[10px] text-zinc-600">
                    <span>{t(isExplicit ? 'afterDarkUiExplicitWarningEnabled' : 'afterDarkUiTapWarningToMark18Plus')}</span>
                    <span>{t('afterDarkUiAttachmentLimit20Mb')}</span>
                  </div>
                </form>
              ) : isBlocked ? (
                <div className="border-t border-zinc-800 p-4 text-center text-xs text-zinc-400">{t('afterDarkUiMessagingBlockedNotice')}</div>
              ) : selectedContact?.dmControl === 'none' ? (
                <div className="border-t border-zinc-800 p-4 text-center text-xs text-zinc-400">{t('afterDarkUiCreatorNotAcceptingMessages')}</div>
              ) : (
                <div className="border-t border-zinc-800 bg-black/80 p-4 text-center">
                  <p className="mb-3 flex items-center justify-center gap-2 text-xs text-zinc-400"><Lock className="h-4 w-4 text-white" /> {t('afterDarkUiSubscribeOrUnlockChatForKes', { amount: (selectedContact?.chatPriceCents || 1000) / 100 })}</p>
                  <button type="button" onClick={() => setShowPayment(true)} className="border-2 border-white bg-white px-5 py-3 text-xs font-bold uppercase tracking-widest text-black transition-colors hover:bg-zinc-200">{t('afterDarkUiUnlockPrivateChat')}</button>
                </div>
              )}
            </>
          ) : (
            <div className="flex flex-1 flex-col items-center justify-center px-6 text-center">
              <div className="mb-4 border-2 border-zinc-800 bg-black p-4"><MessageCircle className="h-8 w-8 text-white" /></div>
              <h2 className="text-base font-black uppercase tracking-widest text-white">{t('afterDarkUiYourAfterDarkInbox')}</h2>
              <p className="mt-2 max-w-sm text-sm leading-relaxed text-zinc-500">{t(isCreator ? 'afterDarkUiChooseSubscriberPrompt' : 'afterDarkUiChooseCreatorPrompt')}</p>
              <div className="mt-5 flex items-center gap-2 text-[10px] text-zinc-600"><ImagePlus className="h-4 w-4" /><Smile className="h-4 w-4" /> {t('afterDarkUiTextImagesVideoVoiceNotesSupported')}</div>
            </div>
          )}
        </section>
      </div>

      {previewImage && (
        <div
          role="dialog"
          aria-modal="true"
          aria-label={t('afterDarkUiViewImageFullSize')}
          className="fixed inset-0 z-[100] flex items-center justify-center bg-black/95 p-4"
          onClick={() => setPreviewImage('')}
        >
          <button type="button" onClick={() => setPreviewImage('')} aria-label={t('afterDarkUiClose')} className="absolute right-4 top-4 border-2 border-zinc-700 bg-black p-2 text-white hover:border-white">
            <X className="h-5 w-5" />
          </button>
          <img src={previewImage} alt={t('afterDarkUiSharedMedia')} onClick={event => event.stopPropagation()} className="max-h-[90dvh] max-w-full object-contain" />
        </div>
      )}
      {incomingCall && !callToken && (
        <div className="fixed inset-0 z-[90] flex items-center justify-center bg-black/85 p-4">
          <div className="w-full max-w-sm border-2 border-zinc-600 bg-zinc-950 p-6 shadow-2xl">
            <p className="text-[9px] font-black uppercase tracking-widest text-yellow-400">{t('afterDarkUiIncomingCall', { mode: t(incomingCall.mode === 'video' ? 'afterDarkUiVideoCall' : 'afterDarkUiVoiceCall') })}</p>
            <h2 className="mt-2 text-lg font-black uppercase tracking-widest text-white">{incomingCall.fromName}</h2>
            <div className="mt-6 grid grid-cols-2 gap-3">
              <button type="button" onClick={rejectCall} className="flex items-center justify-center gap-2 border-2 border-red-500 px-3 py-3 text-[10px] font-black uppercase tracking-widest text-red-400 hover:bg-red-500 hover:text-black"><PhoneOff className="h-4 w-4" /> {t('afterDarkUiDecline')}</button>
              <button type="button" onClick={() => void acceptCall()} disabled={isConnectingCall} className="flex items-center justify-center gap-2 border-2 border-green-500 bg-green-500 px-3 py-3 text-[10px] font-black uppercase tracking-widest text-black hover:bg-green-400 disabled:opacity-50">{isConnectingCall ? <Loader2 className="h-4 w-4 animate-spin" /> : <Phone className="h-4 w-4" />} {t('coreUiAnswer')}</button>
            </div>
          </div>
        </div>
      )}
      {callToken && (
        <div className="fixed inset-0 z-[80] flex flex-col items-center justify-center bg-black">
          <div className="flex w-full shrink-0 items-center justify-between border-b-2 border-zinc-800 px-4 py-3">
            <div>
              <p className="text-[9px] font-black uppercase tracking-widest text-green-400">{isLiveKitConnected ? 'Connected' : t('connecting')} {callMode} call</p>
              <p className="text-sm font-bold text-white">{callPeerName}</p>
            </div>
            <button type="button" onClick={endCall} className="flex items-center gap-2 border-2 border-red-500 bg-red-500 px-4 py-2 text-[10px] font-black uppercase tracking-widest text-black hover:bg-red-400"><PhoneOff className="h-4 w-4" /> {t('afterDarkUiEndCall')}</button>
          </div>
          <LiveKitRoom
            serverUrl={LIVEKIT_URL}
            token={callToken}
            connect
            audio
            video={callMode === 'video'}
            options={LIVEKIT_ROOM_OPTIONS}
            connectOptions={LIVEKIT_CONNECT_OPTIONS}
            onConnected={handleLiveKitConnected}
            onError={error => {
              console.error('After Dark LiveKit call failed:', error);
              setLoadError(error.message || t('afterDarkUiCallConnectionFailed'));
              endCall();
            }}
            className="flex min-h-0 flex-1 flex-col items-center"
          >
            <RoomAudioRenderer />
            <AfterDarkCallStage peerName={callPeerName} mode={callMode} />
            <div className="flex shrink-0 items-center justify-center gap-3 border-t-2 border-zinc-800 bg-black px-4 py-4">
              <TrackToggle source={Track.Source.Microphone} aria-label={t('afterDarkUiToggleMicrophone')} className="border-2 border-zinc-700 bg-zinc-950 px-4 py-3 text-[10px] font-bold uppercase tracking-widest text-white hover:border-white" />
              {callMode === 'video' && <TrackToggle source={Track.Source.Camera} aria-label={t('afterDarkUiToggleCamera')} className="border-2 border-zinc-700 bg-zinc-950 px-4 py-3 text-[10px] font-bold uppercase tracking-widest text-white hover:border-white" />}
            </div>
          </LiveKitRoom>
        </div>
      )}

      <div className="flex shrink-0 items-center justify-center gap-2 border-t-2 border-zinc-800 bg-black px-3 py-2 text-[9px] uppercase tracking-widest text-zinc-600"><ShieldCheck className="h-3.5 w-3.5" /> {t('afterDarkUiAfterDarkMessagingPayments')}</div>
      {selectedCreator && (
        <MpesaPaystackModal
          isOpen={showPayment}
          onClose={() => setShowPayment(false)}
          postItem={{
            id: `chat-${conversationId}`,
            resourceId: conversationId,
            price: (selectedContact?.chatPriceCents || 1000) / 100,
            caption: `Private chat access with ${selectedCreator.name}`,
          }}
          onSuccess={handlePaymentSuccess}
        />
      )}
    </div>
  );
}
