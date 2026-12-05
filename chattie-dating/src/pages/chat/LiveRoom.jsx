import React, { lazy, Suspense, useState, useEffect, useRef } from 'react';
import { useParams, useNavigate, useLocation } from 'react-router-dom';
import { 
  Send, Image as ImageIcon, Smile, Paperclip, MoreVertical, Hand,
  Users, ChevronLeft, Info, Bell, BellOff, MapPin, Star,
  Heart, X, ShieldAlert, Circle, Activity, Mic, MicOff, Volume2,
  Headphones, Lock, Crown, Upload, Loader2, Search, Pin, MessageSquare,
  Reply, Phone, PhoneOff, Video, Share2, ShieldCheck, UserCheck, 
  Copy, Check, KeyRound, DoorOpen, CheckCheck, Settings, Edit3
} from 'lucide-react';
import { toast } from 'sonner';
import ChattieLoader from '../../components/ChattieLoader';

const absoluteRoomInviteLink = (inviteLink) => {
  if (!inviteLink) return '';
  try {
    return new URL(inviteLink, window.location.origin).toString();
  } catch {
    return '';
  }
};

// ============================================================================
// LIVEKIT WEBRTC IMPORTS
// ============================================================================
import { 
  LiveKitRoom, 
  RoomAudioRenderer, 
  useParticipants, 
  useLocalParticipant,
  TrackToggle,
  VideoTrack,
  useTracks
} from '@livekit/components-react';
import { Track } from 'livekit-client';
const EmojiPicker = lazy(() => import('emoji-picker-react'));

function PrivateCallStage({ mode, peerName }) {
  const participants = useParticipants();
  const { localParticipant } = useLocalParticipant();
  const cameraTracks = useTracks([Track.Source.Camera], { onlySubscribed: false });
  const remoteParticipant = participants.find(participant => participant.identity !== localParticipant?.identity);
  const localCamera = cameraTracks.find(track => track.participant.identity === localParticipant?.identity);
  const remoteCamera = cameraTracks.find(track => track.participant.identity !== localParticipant?.identity);

  return (
    <div className="grid min-h-0 flex-1 grid-cols-1 gap-3 p-3 md:grid-cols-2">
      <div className="relative flex min-h-0 items-center justify-center overflow-hidden border-2 border-zinc-800 bg-black">
        {mode === 'video' && localCamera
          ? <VideoTrack trackRef={localCamera} className="absolute inset-0 h-full w-full object-cover" />
          : <span className="text-sm font-bold text-zinc-400">{localParticipant?.name || 'You'}</span>}
        <span className="absolute bottom-3 left-3 bg-black/70 px-3 py-1 text-xs text-white">{localParticipant?.name || 'You'}</span>
      </div>
      <div className="relative flex min-h-0 items-center justify-center overflow-hidden border-2 border-zinc-800 bg-black">
        {mode === 'video' && remoteCamera
          ? <VideoTrack trackRef={remoteCamera} className="absolute inset-0 h-full w-full object-cover" />
          : <span className="text-sm font-bold text-zinc-400">{remoteParticipant?.name || peerName || 'Connecting…'}</span>}
        <span className="absolute bottom-3 left-3 bg-black/70 px-3 py-1 text-xs text-white">
          {remoteParticipant?.name || peerName || 'Connecting…'}
        </span>
      </div>
    </div>
  );
}

// Services & Hooks
import { useAppStore } from '../../store/useAppStore';
import { chatService } from '../../api/chat.service';
import { apiClient } from '../../api/client';
import { ChattieService } from '../../api/chattie.service';
import { useI18n } from '../../i18n';
import { LIVEKIT_URL, WEBSOCKET_URL } from '../../config/backend';
import { LIVEKIT_CONNECT_OPTIONS, LIVEKIT_ROOM_OPTIONS } from '../../config/livekit';
import { playCallRingtone as playRingtone, stopCallRingtone as stopRingtone } from '../../utils/sounds';
import { normalizeSubscriptionPlan } from '../../utils/subscription';

// --- Helper to Parse Quoted Replies ---
const parseMessageContent = (rawText) => {
  if (!rawText) return { quote: null, text: '' };
  const replyMatch = rawText.match(/\[REPLY\]([\s\S]*?)\[\/REPLY\]\n([\s\S]*)/);
  if (replyMatch) {
    return { quote: replyMatch[1], text: replyMatch[2] };
  }
  return { quote: null, text: rawText };
};

const formatChatTimestamp = (value) => {
  if (!value) return '';
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) return String(value);
  return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
};

const ActiveVoiceGrid = ({ members, canModerate, onSetMemberRole }) => {
  const { t } = useI18n();
  const participants = useParticipants();
  const listenerCount = participants.length;
  const speakerRequests = members.filter((member) => member.requested_to_speak);
  return (
    <div className="w-full">
      <div className="mb-6 flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="mb-1 text-[10px] font-black uppercase tracking-[0.3em] text-yellow-400">{t('coreUiLiveRoom')}</p>
          <h3 className="text-2xl font-black tracking-tight text-white sm:text-3xl">{t('coreUiInConversation')}</h3>
        </div>
        <div className="flex items-center gap-2 rounded-full border border-white/10 bg-white/5 px-3 py-2 text-xs font-semibold text-zinc-200">
          <span className="h-2 w-2 animate-pulse rounded-full bg-green-500" />
          {t('coreUiPeopleConnected', { count: listenerCount })}
        </div>
      </div>
      {canModerate && speakerRequests.length > 0 && (
        <section className="mb-6 rounded-2xl border border-yellow-500/30 bg-yellow-500/5 p-4">
          <div className="mb-3 flex items-center justify-between gap-3">
            <h4 className="flex items-center gap-2 text-xs font-black uppercase tracking-widest text-yellow-300">
              <Hand className="h-4 w-4" />
              {t('coreUiSpeakRequests')}
            </h4>
            <span className="rounded-full bg-yellow-500/10 px-2 py-1 text-[10px] font-bold text-yellow-200">{speakerRequests.length}</span>
          </div>
          <div className="grid gap-2 sm:grid-cols-2">
            {speakerRequests.map((member) => (
              <div key={member.id} className="flex min-w-0 items-center gap-3 rounded-xl border border-white/10 bg-black/40 p-3">
                {member.avatar ? (
                  <img src={member.avatar} alt="" className="h-10 w-10 shrink-0 rounded-full object-cover" />
                ) : (
                  <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-zinc-800 text-sm font-bold text-white">
                    {(member.name || '?').charAt(0).toUpperCase()}
                  </span>
                )}
                <span className="min-w-0 flex-1 truncate text-sm font-semibold text-white">{member.name}</span>
                <button
                  type="button"
                  onClick={() => onSetMemberRole(member, 'speaker', 'coreUiSpeakerApproved')}
                  className="shrink-0 rounded-lg bg-yellow-400 px-3 py-2 text-[10px] font-black uppercase tracking-wide text-black hover:bg-yellow-300"
                >
                  {t('coreUiApproveSpeakRequest')}
                </button>
                <button
                  type="button"
                  onClick={() => onSetMemberRole(member, 'member', 'coreUiSpeakRequestDismissed')}
                  className="shrink-0 rounded-lg border border-zinc-700 px-3 py-2 text-[10px] font-black uppercase tracking-wide text-zinc-300 hover:border-zinc-500"
                >
                  {t('coreUiDismiss')}
                </button>
              </div>
            ))}
          </div>
        </section>
      )}
      {listenerCount === 0 ? (
        <div className="rounded-3xl border border-white/10 bg-white/[0.03] px-6 py-16 text-center">
          <Volume2 className="mx-auto mb-4 h-8 w-8 text-zinc-500" />
          <p className="font-semibold text-white">{t('coreUiFirstInRoom')}</p>
          <p className="mt-1 text-sm text-zinc-400">{t('coreUiOthersAppear')}</p>
        </div>
      ) : (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
          {participants.map((participant) => {
            const member = members.find((entry) => entry.id === participant.identity);
            const avatar = member?.avatar || '';
            const role = member?.role;
            const isSpeaking = participant.isSpeaking;
            const isMuted = participant.isMicrophoneEnabled === false;
            return (
              <div
                key={participant.identity}
                className={`relative flex min-h-[clamp(9rem,28vh,12rem)] flex-col items-center justify-center overflow-hidden rounded-3xl border p-4 text-center transition-colors ${
                  isSpeaking ? 'border-green-500/70 bg-green-500/10 shadow-[0_0_30px_rgba(var(--success-rgb), 0.12)]' : 'border-zinc-800 bg-black/50'
                }`}
              >
                <div className={`mb-3 flex size-[clamp(4rem,9vw,5rem)] items-center justify-center overflow-hidden rounded-full border-2 bg-zinc-950 ${
                  isSpeaking ? 'border-green-500' : 'border-zinc-700'
                }`}>
                  {avatar ? (
                    <img src={avatar} alt="" className="h-full w-full object-cover" />
                  ) : (
                    <span className="text-2xl font-black text-white">
                      {(member?.name || participant.name || participant.identity || '?').charAt(0).toUpperCase()}
                    </span>
                  )}
                </div>
                <span className="max-w-full truncate text-sm font-bold text-white">
                  {member?.name || participant.name || participant.identity}
                </span>
                {role && role !== 'member' && (
                  <span className="mt-1 text-[9px] font-bold uppercase tracking-wider text-yellow-400">
                    {role === 'creator' ? t('coreUiOwner') : role === 'speaker' ? t('coreUiSpeaker') : role}
                  </span>
                )}
                <span className={`mt-2 inline-flex items-center gap-1 rounded-full px-2 py-1 text-[9px] font-bold uppercase tracking-wider ${
                  isMuted ? 'bg-zinc-900 text-zinc-400' : isSpeaking ? 'bg-green-500/10 text-green-300' : 'bg-zinc-900 text-zinc-300'
                }`}>
                  {isMuted ? <MicOff className="h-3 w-3" /> : <Mic className="h-3 w-3" />}
                  {isMuted ? t('coreUiMuted') : isSpeaking ? t('coreUiSpeaking') : t('coreUiInRoom')}
                </span>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};

const RoomVoiceControls = () => {
  const { t } = useI18n();
  const { isMicrophoneEnabled, localParticipant } = useLocalParticipant();
  const [isUpdating, setIsUpdating] = useState(false);
  const toggleMicrophone = async () => {
    setIsUpdating(true);
    try {
      await localParticipant.setMicrophoneEnabled(!isMicrophoneEnabled);
    } catch (error) {
      console.error('[ROOM VOICE] Microphone update failed:', error);
      toast.error(error.message || t('coreUiMicrophoneUpdateFailed'));
    } finally {
      setIsUpdating(false);
    }
  };
  return (
    <div className="flex flex-col items-center gap-2">
      <button
        type="button"
        onClick={toggleMicrophone}
        disabled={isUpdating}
        aria-pressed={isMicrophoneEnabled}
        aria-label={t(isMicrophoneEnabled ? 'coreUiMuteMicrophone' : 'coreUiUnmuteMicrophone')}
        className={`flex h-14 w-14 items-center justify-center rounded-full border transition-colors focus:outline-none disabled:cursor-wait disabled:opacity-60 ${
          isMicrophoneEnabled
            ? 'border-white bg-white text-black hover:bg-zinc-200'
            : 'border-red-500/40 bg-red-500/10 text-red-400 hover:bg-red-500/20'
        }`}
      >
        {isMicrophoneEnabled ? <Mic className="h-6 w-6" /> : <MicOff className="h-6 w-6" />}
      </button>
      <span className={`text-[9px] font-bold uppercase tracking-widest ${isMicrophoneEnabled ? 'text-zinc-300' : 'text-red-400'}`}>
        {t(isMicrophoneEnabled ? 'coreUiMicOn' : 'coreUiMicMuted')}
      </span>
    </div>
  );
};

export default function LiveRoom() {
  const navigate = useNavigate();
  const { t } = useI18n();
  const translateRef = useRef(t);
  translateRef.current = t;
  const { roomId } = useParams();
  const location = useLocation();
  const inviteCode = new URLSearchParams(location.search).get('invite')?.trim() || '';
  
  const [selectedRoom, setSelectedRoom] = useState(
    location.state?.selectedRoom || { name: t('coreUiConnecting'), active: 0, icon: '🐾' }
  );

  const authenticatedUser = useAppStore((state) => state.user);
  const currentUser = authenticatedUser || { id: 'me', name: t('coreUiYou') };
  const appToken = useAppStore((state) => state.token);
  const theme = useAppStore((state) => state.userPreferences?.theme || 'dark');
  const [userTier, setUserTier] = useState(null);

  useEffect(() => {
    let active = true;
    ChattieService.getSettings()
      .then((settings) => {
        if (active) setUserTier(normalizeSubscriptionPlan(settings?.plan));
      })
      .catch((error) => {
        if (active) {
          console.error('Could not load membership for group features.', error);
          setUserTier('UNKNOWN');
        }
      });
    return () => { active = false; };
  }, []);
  
  // --- ACCESS CONTROL & ADMIN STATE ---
  const [membershipStatus, setMembershipStatus] = useState('checking');
  const [roomAdminData, setRoomAdminData] = useState(null);
  const [showAdminModal, setShowAdminModal] = useState(false);
  const [showShareModal, setShowShareModal] = useState(false);
  const [copiedLink, setCopiedLink] = useState(false);
  
  // Admin Edit Room State
  const [isEditingRoom, setIsEditingRoom] = useState(false);
  const [editRoomForm, setEditRoomForm] = useState({ name: '', description: '', category: '' });

  // --- CORE STATE ---
  const [messages, setMessages] = useState([]);
  const [isLoadingMessages, setIsLoadingMessages] = useState(false);
  const [isMessageSearchOpen, setIsMessageSearchOpen] = useState(false);
  const [messageSearch, setMessageSearch] = useState('');
  const messageRefs = useRef(new Map());
  const messageRoomIdRef = useRef(roomId);
  const wsRef = useRef(null);
  const wsReconnectAttempts = useRef(0);
  const wsIntentionalClose = useRef(false);
  
  const [roomParticipants, setRoomParticipants] = useState([]);
  const [joinRequests, setJoinRequests] = useState([]);
  const [isLoadingParticipants, setIsLoadingParticipants] = useState(false);
  const [activeMode, setActiveMode] = useState('text');
  const [messageInput, setMessageInput] = useState('');
  const [replyingTo, setReplyingTo] = useState(null);
  const messagesEndRef = useRef(null);
  
  // --- GROUP TYPING STATE ---
  const [typingUsers, setTypingUsers] = useState({});
  const lastTypingTimeRef = useRef(0);
  
  // --- VOICE STATE (ROOM) ---
  const [voiceToken, setVoiceToken] = useState("");
  const [isConnectingVoice, setIsConnectingVoice] = useState(false);
  const [voiceSession, setVoiceSession] = useState({ active: false });
  const [isUpdatingVoiceSession, setIsUpdatingVoiceSession] = useState(false);
  const [isUpdatingSpeakRequest, setIsUpdatingSpeakRequest] = useState(false);
  const [voiceConnectionState, setVoiceConnectionState] = useState('disconnected');
  const previousCanPublishVoiceRef = useRef(false);

  // --- PRIVATE CALL STATE ---
  const [privateCallToken, setPrivateCallToken] = useState("");
  const [isInPrivateCall, setIsInPrivateCall] = useState(false);
  const isInPrivateCallRef = useRef(isInPrivateCall);
  isInPrivateCallRef.current = isInPrivateCall;
  const [privateCallMode, setPrivateCallMode] = useState('video');
  const [privateCallPeerName, setPrivateCallPeerName] = useState('');
  const [incomingCallData, setIncomingCallData] = useState(null); 
  const [isAcceptingPrivateCall, setIsAcceptingPrivateCall] = useState(false);
  const notificationSocketRef = useRef(null);
  const pendingPrivateCallRef = useRef(null);
  const activePrivateCallPeerRef = useRef('');
  const activePrivateCallRoomRef = useRef('');
  const incomingPrivateCallRef = useRef(incomingCallData);
  incomingPrivateCallRef.current = incomingCallData;

  // --- UI TOGGLES ---
  const [showSidebar, setShowSidebar] = useState(false);
  const [selectedProfile, setSelectedProfile] = useState(null);
  const [isNotificationsMuted, setIsNotificationsMuted] = useState(false);
  
  // --- TEXTING FEATURES STATE (REAL MEDIA VAULT) ---
  const [showMediaVault, setShowMediaVault] = useState(false);
  const [showEmojiPicker, setShowEmojiPicker] = useState(false);
  const [attachedMedia, setAttachedMedia] = useState(null);
  const [attachedMediaType, setAttachedMediaType] = useState('');
  const [isUploadingVoiceNote, setIsUploadingVoiceNote] = useState(false);
  const [vaultImages, setVaultImages] = useState([]);
  const [isLoadingVault, setIsLoadingVault] = useState(false);
  const fileInputRef = useRef(null);
  const voiceNoteInputRef = useRef(null);

  // --- CALL AUDIO ---

  const participantsForSidebar = roomParticipants;
  const onlineCount = participantsForSidebar.filter((p) => (p.status || '').toLowerCase() === 'online').length;
  const isUserAdmin = roomAdminData?.userRole === 'creator' || roomAdminData?.userRole === 'admin';
  const canModerateRoom = isUserAdmin || roomAdminData?.userRole === 'moderator';
  const currentRoomRole = roomParticipants.find((p) => p.id === currentUser?.id)?.role || roomAdminData?.userRole || 'member';
  const canPublishVoice = ['creator', 'admin', 'moderator', 'speaker'].includes(currentRoomRole);
  const currentRoomParticipant = roomParticipants.find((participant) => participant.id === currentUser?.id);
  const hasRequestedToSpeak = Boolean(currentRoomParticipant?.requested_to_speak);

  const canViewFullProfiles = userTier === 'PREMIUM' || userTier === 'ULTRA';
  const canUseVoiceChannel = userTier === 'PREMIUM' || userTier === 'ULTRA';
  const canSendMedia = userTier === 'PREMIUM' || userTier === 'ULTRA';
  
  const roomHasVoiceFeatures = Boolean(selectedRoom?.isVoiceRoom ?? selectedRoom?.is_voice_room ?? selectedRoom?.hasVoice ?? false);
  const getRoomRoleLabel = (role) => ({
    creator: 'OWNER',
    admin: 'ADMIN',
    moderator: 'MODERATOR',
    speaker: 'SPEAKER',
  }[role] || '');
  const pinnedMessages = messages.filter((message) => message.isPinned);
  const latestPinnedMessage = pinnedMessages[pinnedMessages.length - 1];
  const normalizedMessageSearch = messageSearch.trim().toLowerCase();
  const visibleMessages = normalizedMessageSearch
    ? messages.filter((message) => (
      `${message.sender} ${parseMessageContent(message.text).text}`.toLowerCase().includes(normalizedMessageSearch)
      || (message.media || '').toLowerCase().includes(normalizedMessageSearch)
    ))
    : messages;

  // ============================================================================
  // INITIALIZATION & MEMBERSHIP CHECK
  // ============================================================================
  useEffect(() => {
    let active = true;
    if (!roomId || !appToken || !authenticatedUser?.id) {
      setMembershipStatus('checking');
      return () => { active = false; };
    }
    const initializeRoomAccess = async () => {
      try {
        const res = await chatService.getRoomAdminDetails(roomId);
        if (!active) return;
        setRoomAdminData(res);
        setSelectedRoom(res);
        setEditRoomForm({
          name: res.name || '',
          description: res.description || res.desc || '',
          category: res.category || '',
          rules: res.rules || '',
          content_mode: res.content_mode || 'general',
          allow_media: res.allow_media !== false,
          allow_links: res.allow_links !== false,
          slow_mode_seconds: res.slow_mode_seconds || 0,
          is_read_only: Boolean(res.is_read_only),
        });

        if (res.isMember) {
          setMembershipStatus('member');
        } else if (inviteCode) {
          const joinedRoom = await chatService.joinRoomByCode(inviteCode);
          const joinedRoomId = joinedRoom?.id || joinedRoom?.room_id || joinedRoom?.roomId;
          if (!joinedRoomId || String(joinedRoomId) !== String(roomId)) {
            throw new Error('This invite link does not match the room.');
          }
          if (active) setMembershipStatus('member');
        } else if (res.hasPendingRequest) {
          setMembershipStatus('pending');
        } else if (res.isPrivate) {
          setMembershipStatus('locked');
        } else {
          await chatService.joinRoom(roomId);
          if (active) setMembershipStatus('member');
        }
      } catch (err) {
        if (active) {
          setMembershipStatus('locked');
          toast.error(err.response?.data?.error || translateRef.current('roomAccessFailed'));
        }
      }
    };
    initializeRoomAccess();
    return () => { active = false; };
  }, [roomId, appToken, authenticatedUser?.id, inviteCode]);

  useEffect(() => {
    if (membershipStatus !== 'member') return undefined;
    let active = true;
    const fetchParticipants = async () => {
      try {
        const participants = await chatService.getRoomParticipants(roomId);
        if (active) setRoomParticipants(Array.isArray(participants) ? participants : []);
      } catch (error) {
        if (active) toast.error(error.response?.data || t('coreUiRoomMembersLoadFailed'));
      } finally {
        if (active) setIsLoadingParticipants(false);
      }
    };
    setIsLoadingParticipants(true);
    fetchParticipants();
    const refresh = window.setInterval(fetchParticipants, voiceSession.active ? 5000 : 30000);
    return () => {
      active = false;
      window.clearInterval(refresh);
    };
  }, [roomId, membershipStatus, voiceSession.active, t]);

  // ============================================================================
  // EFFECTS: LOAD HISTORY & CONNECT TEXT WEBSOCKET (WITH RECONNECTION BACKOFF)
  // ============================================================================
  useEffect(() => {
    if (membershipStatus !== 'member') return;
    wsIntentionalClose.current = false;
    if (messageRoomIdRef.current !== roomId) {
      messageRoomIdRef.current = roomId;
      setMessages([]);
      setMessageSearch('');
      setIsMessageSearchOpen(false);
    }
    let disposed = false;
    let reconnectTimer = null;

    const loadHistory = async () => {
      setIsLoadingMessages(true);
      try {
        const history = await chatService.getChatHistory(roomId, 'room');
        if (disposed) return;
        const historyArray = Array.isArray(history) ? history : [];
        const formatted = historyArray.map(msg => ({
          id: msg.id,
          sender: msg.sender_id === currentUser?.id ? t('coreUiYou') : (msg.sender_name || t('coreUiUser')),
          sender_id: msg.sender_id,
          role: msg.role || 'member',
          text: msg.content || msg.text,
          media: msg.media || null,
          messageKind: msg.message_kind || msg.messageKind || 'chat',
          time: new Date(msg.created_at || Date.now()).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }),
          isMe: msg.sender_id === currentUser?.id,
          status: 'sent', // History is naturally sent
          avatar: msg.avatar_url || 'https://images.unsplash.com/photo-1534528741775-53994a69daeb?auto=format&fit=crop&w=150&q=80',
          isPinned: msg.is_pinned,
          reactions: msg.reactions || [],
        }));
        setMessages((current) => {
          const historyIDs = new Set(formatted.map((message) => message.id));
          return [...formatted, ...current.filter((message) => !historyIDs.has(message.id))];
        });
      } catch (error) {
        if (!disposed) toast.error(error.response?.data?.error || t('coreUiRoomMessagesLoadFailed'));
      } finally {
        if (!disposed) setIsLoadingMessages(false);
      }
    };
    
    loadHistory();

    const connectWebSocket = () => {
      if (disposed) return;
      let token = appToken || '';
      if (!token) {
        try {
          const storedData = localStorage.getItem('chattie-session-storage');
          if (storedData) token = JSON.parse(storedData)?.state?.token || '';
        } catch (err) {}
      }

      const cleanToken = token.startsWith('Bearer ') ? token.slice(7) : token;
      const wsUrl = `${WEBSOCKET_URL}?room_id=${encodeURIComponent(roomId)}&token=${encodeURIComponent(cleanToken)}`;
      
      const ws = new WebSocket(wsUrl);
      wsRef.current = ws;

      ws.onopen = () => {
        wsReconnectAttempts.current = 0; // Reset backoff on success
      };

      ws.onmessage = (event) => {
        try {
          const incomingMsg = JSON.parse(event.data);
          
          // Disconnect event dispatched from admin eviction/termination
          if (
            incomingMsg.type === 'room_terminated' ||
            incomingMsg.type === 'user_kicked' ||
            ((incomingMsg.type === 'ROOM_KICKED' || incomingMsg.type === 'ROOM_BANNED') && incomingMsg.data?.room_id === roomId)
          ) {
             toast.error(incomingMsg.reason || translateRef.current('disconnectedRoom'));
             wsIntentionalClose.current = true;
             navigate('/rooms');
             return;
          }

          if (incomingMsg.type === 'error') {
            setMessages((current) => current.map((message) => (
              message.id === incomingMsg.client_message_id
                ? { ...message, status: 'failed' }
                : message
            )));
            toast.error(incomingMsg.reason || t('coreUiMessageNotSent'));
            return;
          }

          if (incomingMsg.sender_id === currentUser?.id) {
            if (incomingMsg.client_message_id) {
              setMessages((current) => current.map((message) => (
                message.id === incomingMsg.client_message_id
                  ? { ...message, id: incomingMsg.id, status: 'sent' }
                  : message
              )));
            }
            return;
          }

          if (incomingMsg.type === 'typing') {
            const senderId = incomingMsg.sender_id;
            const senderName = incomingMsg.sender_name || t('coreUiSomeone');
            
            setTypingUsers(prev => {
              const current = { ...prev };
              if (current[senderId]?.timeout) clearTimeout(current[senderId].timeout);
              current[senderId] = {
                name: senderName,
                timeout: setTimeout(() => {
                  setTypingUsers(p => {
                    const next = { ...p };
                    delete next[senderId];
                    return next;
                  });
                }, 3000)
              };
              return current;
            });
            return;
          }

          if (incomingMsg.type && incomingMsg.type !== 'chat') return;

          const msgId = incomingMsg.id || `msg-${Date.now()}-${Math.random()}`;
          setMessages(prev => {
            if (prev.some(m => m.id === msgId)) return prev;
            
            if (incomingMsg.sender_id) {
              setTypingUsers(p => {
                const next = { ...p };
                if (next[incomingMsg.sender_id]?.timeout) clearTimeout(next[incomingMsg.sender_id].timeout);
                delete next[incomingMsg.sender_id];
                return next;
              });
            }

            return [
              ...prev,
              {
                id: msgId,
                sender: incomingMsg.sender_name || t('coreUiUser'),
                sender_id: incomingMsg.sender_id,
                role: incomingMsg.role || 'member',
                text: incomingMsg.content || incomingMsg.text,
                media: incomingMsg.media || null,
                messageKind: incomingMsg.message_kind || incomingMsg.messageKind || 'chat',
                time: formatChatTimestamp(incomingMsg.created_at || Date.now()),
                isMe: false,
                status: 'sent',
                avatar: incomingMsg.avatar_url || 'https://images.unsplash.com/photo-1534528741775-53994a69daeb?auto=format&fit=crop&w=150&q=80',
                isPinned: incomingMsg.is_pinned,
                reactions: incomingMsg.reactions || [],
              }
            ];
          });
        } catch (err) { }
      };

      ws.onclose = () => {
        if (!disposed && !wsIntentionalClose.current) {
          const timeout = Math.min(1000 * (2 ** wsReconnectAttempts.current), 10000);
          wsReconnectAttempts.current += 1;
          console.warn(`WebSocket disconnected. Reconnecting in ${timeout}ms...`);
          reconnectTimer = setTimeout(connectWebSocket, timeout);
        }
      };
    };

    connectWebSocket();

    return () => {
      disposed = true;
      if (reconnectTimer) clearTimeout(reconnectTimer);
      wsIntentionalClose.current = true;
      if (wsRef.current && (wsRef.current.readyState === WebSocket.OPEN || wsRef.current.readyState === WebSocket.CONNECTING)) {
        wsRef.current.close();
      }
    };
  }, [roomId, membershipStatus, currentUser?.id, appToken, navigate, t]);

  useEffect(() => {
    if (membershipStatus !== 'member' || !roomId || !roomHasVoiceFeatures) return undefined;
    let active = true;
    let hasLoaded = false;
    const refreshVoiceSession = async () => {
      try {
        const session = await chatService.getRoomVoiceSession(roomId);
        if (!active) return;
        const wasActive = voiceSession.active;
        setVoiceSession(session || { active: false });
        hasLoaded = true;
        if (wasActive && !session?.active && voiceToken) {
          setVoiceToken('');
          setActiveMode('text');
          setVoiceConnectionState('disconnected');
          toast(t('coreUiHostEndedVoice'));
        }
      } catch (error) {
        if (active && !hasLoaded) {
          toast.error(error.response?.data?.error || t('coreUiVoiceStatusLoadFailed'));
        }
      }
    };
    refreshVoiceSession();
    const refreshInterval = window.setInterval(refreshVoiceSession, 5000);
    return () => {
      active = false;
      window.clearInterval(refreshInterval);
    };
  }, [roomId, membershipStatus, roomHasVoiceFeatures, voiceSession.active, voiceToken, t]);

  useEffect(() => {
    const wasAllowedToSpeak = previousCanPublishVoiceRef.current;
    previousCanPublishVoiceRef.current = canPublishVoice;
    if (wasAllowedToSpeak || !canPublishVoice || activeMode !== 'voice' || !voiceSession.active || !voiceToken) return;

    setVoiceToken('');
    setVoiceConnectionState('connecting');
    setIsConnectingVoice(true);
    chatService.getVoiceToken(roomId, currentUser.name || t('coreUiYou'))
      .then((voice) => setVoiceToken(voice.token))
      .catch((error) => {
        console.error('[ROOM VOICE] Failed to refresh a promoted speaker token:', error);
        setVoiceConnectionState('failed');
        setActiveMode('text');
        toast.error(error.response?.data?.error || t('coreUiVoiceConnectFailed'));
      })
      .finally(() => setIsConnectingVoice(false));
  }, [canPublishVoice, activeMode, voiceSession.active, voiceToken, roomId, currentUser.name, t]);

  // ============================================================================
  // GLOBAL NOTIFICATION SOCKET (For 1-on-1 Calls)
  // ============================================================================
  // ... (Kept identical to original to preserve your LiveKit Call logic) ...
  useEffect(() => {
    let token = appToken || '';
    if (!token) {
      try {
        const stored = localStorage.getItem('chattie-session-storage');
        if (stored) token = JSON.parse(stored)?.state?.token || '';
      } catch (e) {}
    }

    if (!token) return;

    const cleanToken = token.startsWith('Bearer ') ? token.slice(7) : token;
    const notifyUrl = `${WEBSOCKET_URL}?token=${encodeURIComponent(cleanToken)}`;

    try {
      const nws = new WebSocket(notifyUrl);
      notificationSocketRef.current = nws;

      nws.onmessage = (ev) => {
        try {
          const incoming = JSON.parse(ev.data);
          if (String(incoming.room_id || '').startsWith('ad_call_') &&
            ['incoming_call', 'call_answered', 'call_rejected', 'call_cancelled', 'call_ended'].includes(incoming.type)) {
            return;
          }
          if (incoming.type === 'ROOM_ACCESS_APPROVED' && incoming.data?.room_id === roomId) {
            setMembershipStatus('member');
            chatService.getRoomAdminDetails(roomId).then((details) => {
              setRoomAdminData(details);
              setSelectedRoom(details);
            }).catch(() => {
              toast.error(translateRef.current('coreUiApprovedRoomRefreshFailed'));
            });
            toast.success(translateRef.current('coreUiJoinRequestApproved'));
            return;
          }
          if ((incoming.type === 'ROOM_KICKED' || incoming.type === 'ROOM_BANNED') && incoming.data?.room_id === roomId) {
            wsIntentionalClose.current = true;
            toast.error(translateRef.current('coreUiRoomAccessRemoved'));
            navigate('/rooms');
            return;
          }
          if (incoming.type === 'incoming_call') {
            if (isInPrivateCallRef.current) { stopRingtone(); return; }
            const callerId = incoming.from || incoming.sender_id;
            if (!callerId || callerId === currentUser?.id || !incoming.room_id) return;
            setIncomingCallData({
              fromId: callerId,
              fromName: incoming.from_name || incoming.sender_name || translateRef.current('coreUiCaller'),
              roomId: incoming.room_id,
              mode: incoming.mode || 'video'
            });
            return;
          }
          if (incoming.type === 'call_answered') {
            stopRingtone();
            return;
          }
          if (incoming.type === 'call_rejected' || incoming.type === 'call_cancelled') {
            const senderId = incoming.sender_id || incoming.from;
            const matchesIncoming = incoming.room_id === incomingPrivateCallRef.current?.roomId &&
              senderId === incomingPrivateCallRef.current.fromId;
            const matchesPending = incoming.room_id === pendingPrivateCallRef.current?.roomId &&
              senderId === pendingPrivateCallRef.current.fromId;
            const matchesActive = incoming.room_id === activePrivateCallRoomRef.current &&
              senderId === activePrivateCallPeerRef.current;
            if (!matchesIncoming && !matchesPending && !matchesActive) return;
            stopRingtone();
            setIncomingCallData(null);
            if (incoming.type === 'call_rejected') toast.error(translateRef.current('callRejected'));
            if (matchesPending || matchesActive) {
              setIsInPrivateCall(false);
              setPrivateCallToken('');
              setPrivateCallPeerName('');
              pendingPrivateCallRef.current = null;
              activePrivateCallPeerRef.current = '';
              activePrivateCallRoomRef.current = '';
            }
            return;
          }
          if (incoming.type === 'call_ended' &&
            incoming.room_id === activePrivateCallRoomRef.current &&
            (incoming.sender_id || incoming.from) === activePrivateCallPeerRef.current) {
            setIsInPrivateCall(false);
            setPrivateCallToken('');
            setPrivateCallPeerName('');
            pendingPrivateCallRef.current = null;
            activePrivateCallPeerRef.current = '';
            activePrivateCallRoomRef.current = '';
            return;
          }
        } catch (e) {}
      };
    } catch (e) {}

    return () => {
      if (notificationSocketRef.current) {
        try { notificationSocketRef.current.close(); } catch (e) {}
        notificationSocketRef.current = null;
      }
    };
  }, [appToken, roomId, navigate, currentUser?.id]);

  useEffect(() => {
    if (incomingCallData) playRingtone();
    else stopRingtone();
    return () => stopRingtone();
  }, [incomingCallData]);

  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages, activeMode, attachedMedia, typingUsers, replyingTo]);

  // ============================================================================
  // ADMIN & MODERATION HANDLERS
  // ============================================================================
  const handleKnockToJoin = async () => {
    try {
      await chatService.requestRoomAccessByID(roomId);
      setMembershipStatus('pending');
      toast.success(t('accessRequestSent'));
    } catch (err) {
      toast.error(err.response?.data?.error || t('roomAccessFailed'));
    }
  };

  const copyInviteLink = async () => {
    const inviteLink = absoluteRoomInviteLink(roomAdminData?.inviteLink);
    if (!inviteLink) {
      toast.error(t('roomAccessFailed'));
      return;
    }
    try {
      await navigator.clipboard.writeText(inviteLink);
      setCopiedLink(true);
      toast.success(t('inviteCopied'));
      setTimeout(() => setCopiedLink(false), 2000);
    } catch (error) {
      console.error('Could not copy the room invite link.', error);
      toast.error(t('roomAccessFailed'));
    }
  };

  const handleUpdateRoomDetails = async () => {
    try {
      await chatService.updateRoom(roomId, {
        name: editRoomForm.name,
        description: editRoomForm.description,
        category: editRoomForm.category,
        rules: editRoomForm.rules,
        content_mode: editRoomForm.content_mode,
        allow_media: editRoomForm.allow_media,
        allow_links: editRoomForm.allow_links,
        slow_mode_seconds: Number(editRoomForm.slow_mode_seconds),
        is_read_only: editRoomForm.is_read_only,
      });
      setSelectedRoom(prev => ({ ...prev, ...editRoomForm }));
      setRoomAdminData(prev => ({ ...prev, ...editRoomForm }));
      toast.success(t('roomUpdated'));
      setIsEditingRoom(false);
    } catch (err) {
      toast.error(t('roomUpdateFailed'));
    }
  };

  const openAdminPanel = async () => {
    setShowAdminModal(true);
    try {
      setJoinRequests(await chatService.getRoomJoinRequests(roomId));
    } catch (error) {
      toast.error(error.response?.data || t('coreUiJoinRequestsLoadFailed'));
    }
  };

  const handleJoinRequest = async (targetId, approve) => {
    try {
      await chatService.manageJoinRequest(roomId, targetId, approve);
      setJoinRequests((requests) => requests.filter((request) => request.user_id !== targetId));
      setRoomAdminData((room) => ({ ...room, pendingCount: Math.max(0, (room.pendingCount || 0) - 1) }));
      toast.success(t(approve ? 'coreUiMemberApproved' : 'coreUiRequestDeclined'));
    } catch (error) {
      toast.error(error.response?.data?.error || t('coreUiJoinRequestFailed'));
    }
  };

  const handleToggleReaction = async (message, emoji) => {
    try {
      const { added } = await chatService.toggleRoomMessageReaction(roomId, message.id, emoji);
      setMessages((current) => current.map((item) => {
        if (item.id !== message.id) return item;
        const reactions = [...(item.reactions || [])];
        const index = reactions.findIndex((reaction) => reaction.emoji === emoji);
        if (added && index < 0) reactions.push({ emoji, count: 1, reacted: true });
        else if (added) reactions[index] = { ...reactions[index], count: reactions[index].count + 1, reacted: true };
        else if (index >= 0 && reactions[index].count <= 1) reactions.splice(index, 1);
        else if (index >= 0) reactions[index] = { ...reactions[index], count: reactions[index].count - 1, reacted: false };
        return { ...item, reactions };
      }));
    } catch (error) {
      toast.error(error.response?.data || t('coreUiReactionUpdateFailed'));
    }
  };

  const handleTogglePin = async (message) => {
    try {
      await chatService.pinRoomMessage(roomId, message.id, !message.isPinned);
      setMessages((current) => current.map((item) => (
        item.id === message.id ? { ...item, isPinned: !item.isPinned } : item
      )));
    } catch (error) {
      toast.error(error.response?.data || t('coreUiPinnedMessageUpdateFailed'));
    }
  };

  const jumpToMessage = (messageId) => {
    setMessageSearch('');
    setIsMessageSearchOpen(false);
    window.requestAnimationFrame(() => {
      messageRefs.current.get(messageId)?.scrollIntoView({ behavior: 'smooth', block: 'center' });
    });
  };

  const handleModerateUser = async (targetId, ban = false) => {
    try {
      await apiClient.post(`/rooms/${roomId}/moderate`, { target_id: targetId, ban });
      toast.success(t('userModerated', { action: ban ? t('banned') : t('kicked') }));
      setSelectedProfile(null);
    } catch (err) {
      toast.error(err.response?.data?.error || t('moderateUserFailed'));
    }
  };

  const handleMuteMember = async (target, muted) => {
    try {
      await chatService.setRoomMemberMuted(roomId, target.id, muted);
      setRoomParticipants((participants) => participants.map((participant) => (
        participant.id === target.id ? { ...participant, is_muted: muted } : participant
      )));
      setSelectedProfile((profile) => ({ ...profile, is_muted: muted }));
      toast.success(t(muted ? 'coreUiMemberMuted' : 'coreUiMemberUnmuted'));
    } catch (error) {
      toast.error(error.response?.data || t('coreUiMemberRestrictionsUpdateFailed'));
    }
  };

  const handleSetMemberRole = async (target, role, successKey) => {
    try {
      await chatService.setRoomMemberRole(roomId, target.id, role);
      setRoomParticipants((participants) => participants.map((participant) => (
        participant.id === target.id
          ? { ...participant, role, requested_to_speak: false }
          : participant
      )));
      setSelectedProfile((profile) => profile ? { ...profile, role, requested_to_speak: false } : profile);
      toast.success(t(successKey || (role === 'admin' ? 'coreUiAdminRoleGranted' : 'coreUiAdminRoleRemoved')));
    } catch (error) {
      toast.error(error.response?.data || t('coreUiMemberRoleUpdateFailed'));
    }
  };

  const handleSpeakRequest = async () => {
    const requested = !hasRequestedToSpeak;
    setIsUpdatingSpeakRequest(true);
    try {
      await chatService.setRoomSpeakRequest(roomId, requested);
      setRoomParticipants((participants) => participants.map((participant) => (
        participant.id === currentUser.id
          ? { ...participant, requested_to_speak: requested }
          : participant
      )));
      toast.success(t(requested ? 'coreUiSpeakRequestSent' : 'coreUiSpeakRequestWithdrawn'));
    } catch (error) {
      toast.error(error.response?.data || t('coreUiSpeakRequestFailed'));
    } finally {
      setIsUpdatingSpeakRequest(false);
    }
  };

  const handleLeaveRoom = async () => {
    try {
      await chatService.leaveRoom(roomId);
      toast.success(t('leftRoom', { name: selectedRoom.name }));
      wsIntentionalClose.current = true;
      navigate('/rooms');
    } catch (err) {
      toast.error(err.response?.data || t('leaveRoomFailed'));
    }
  };

  // ============================================================================
  // REAL MEDIA VAULT LOGIC
  // ============================================================================
  const fetchVaultImages = async () => {
    setIsLoadingVault(true);
    try {
      const media = await ChattieService.getMediaVault();
      if (Array.isArray(media)) setVaultImages(media);
      else setVaultImages([]);
    } catch (err) {
      toast.error(t('mediaVaultFailed'));
    } finally {
      setIsLoadingVault(false);
    }
  };

  useEffect(() => {
    if (showMediaVault) fetchVaultImages();
  }, [showMediaVault]);

  const handleUploadMedia = async (e) => {
    const file = e.target.files?.[0];
    if (!file) return;

    setIsLoadingVault(true);
    try {
      await ChattieService.uploadVaultMedia(file);
      await fetchVaultImages();
      toast.success(t('vaultPhotoSaved'));
    } catch (err) {
      toast.error(t('uploadBackendFailed'));
    } finally {
      setIsLoadingVault(false);
      if (fileInputRef.current) fileInputRef.current.value = '';
    }
  };

  const handleMediaClick = () => {
    if (!canSendMedia) {
      toast.error(t('premiumMediaRequired'));
      return;
    }
    setShowMediaVault(true);
  };

  const handleVoiceNoteClick = () => {
    if (!canSendMedia) {
      toast.error(t('premiumMediaRequired'));
      return;
    }
    voiceNoteInputRef.current?.click();
  };

  const handleVoiceNotePicked = async (event) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    const isAudio = String(file.type || '').toLowerCase().startsWith('audio/')
      || /\.(mp3|wav|ogg|m4a|aac|flac|webm)$/i.test(file.name);
    if (!isAudio) {
      toast.error(t('afterDarkUiChooseAudioFile'));
      return;
    }

    setIsUploadingVoiceNote(true);
    try {
      const uploaded = await chatService.uploadChatMedia(file);
      const mediaUrl = uploaded?.url || uploaded?.media_url;
      if (!mediaUrl) throw new Error('The voice note upload returned no media URL.');
      setAttachedMedia(mediaUrl);
      setAttachedMediaType(file.type || uploaded?.type || uploaded?.mime_type || 'audio/mpeg');
    } catch (error) {
      console.error('Failed to upload room voice note:', error);
      toast.error(t('fileUploadFailed'));
    } finally {
      setIsUploadingVoiceNote(false);
    }
  };

  // ============================================================================
  // CHAT HANDLERS
  // ============================================================================
  const connectToVoice = async () => {
    if (!voiceSession.active) {
      toast.error(t('coreUiVoiceSpaceNotStarted'));
      return;
    }
    if (!LIVEKIT_URL) {
      setVoiceConnectionState('failed');
      toast.error(t('coreUiVoiceServiceNotConfigured'));
      return;
    }
    setIsConnectingVoice(true);
    setVoiceConnectionState('connecting');
    try {
      const res = await apiClient.post('/rooms/voice-token', {
        room_id: roomId,
        participant_name: currentUser.name
      });
      setVoiceToken(res.data.token);
    } catch (err) {
      setVoiceConnectionState('failed');
      const responseMessage = err.response?.data?.error || err.response?.data;
      toast.error(typeof responseMessage === 'string' ? responseMessage : t('voiceTokenFailed'));
    } finally {
      setIsConnectingVoice(false);
    }
  };

  const handleJoinVoice = () => {
    setActiveMode('voice');
    connectToVoice();
  };

  const disconnectVoice = () => {
    setVoiceToken("");
    setActiveMode('text');
    setVoiceConnectionState('disconnected');
  };

  const handleStartVoiceSession = async () => {
    if (!LIVEKIT_URL) {
      toast.error(t('coreUiVoiceServiceNotConfigured'));
      return;
    }
    setIsUpdatingVoiceSession(true);
    try {
      const session = await chatService.startRoomVoiceSession(roomId);
      setVoiceSession(session);
      setActiveMode('voice');
      setVoiceConnectionState('connecting');
      setIsConnectingVoice(true);
      try {
        const voice = await chatService.getVoiceToken(roomId, currentUser.name || t('coreUiHost'));
        setVoiceToken(voice.token);
        toast.success(t('coreUiVoiceSpaceLive'));
      } catch (error) {
        toast.error(error.response?.data?.error || t('coreUiVoiceMicrophoneConnectFailed'));
      } finally {
        setIsConnectingVoice(false);
      }
    } catch (error) {
      toast.error(error.response?.data?.error || t('coreUiVoiceStartFailed'));
    } finally {
      setIsUpdatingVoiceSession(false);
    }
  };

  const handleEndVoiceSession = async () => {
    setIsUpdatingVoiceSession(true);
    try {
      const session = await chatService.endRoomVoiceSession(roomId);
      setVoiceSession(session);
      setVoiceToken('');
      setActiveMode('text');
      setVoiceConnectionState('disconnected');
      toast.success(t('coreUiVoiceSpaceEnded'));
    } catch (error) {
      toast.error(error.response?.data?.error || t('coreUiVoiceEndFailed'));
    } finally {
      setIsUpdatingVoiceSession(false);
    }
  };

  const handleTyping = (e) => {
    setMessageInput(e.target.value);
    const now = Date.now();
    if (now - lastTypingTimeRef.current > 2000) {
      if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
        wsRef.current.send(JSON.stringify({ type: 'typing', room_id: roomId }));
        lastTypingTimeRef.current = now;
      }
    }
  };

  const handleSendMessage = (e) => {
    if (e) e.preventDefault();
    if (isUploadingVoiceNote) return;
    if (!messageInput.trim() && !attachedMedia) return;

    if (!wsRef.current || wsRef.current.readyState !== WebSocket.OPEN) {
      toast.error(t('roomOffline'));
      return;
    }

    let finalContent = messageInput;
    if (replyingTo) {
      finalContent = `[REPLY]${replyingTo.text || 'Media'}[/REPLY]\n${messageInput}`;
    }

    const uniqueMsgId = `local-${Date.now()}-${Math.random()}`;
    const messageKind = attachedMediaType.toLowerCase().startsWith('audio/') ? 'voice_note' : 'chat';
    const messagePayload = {
      client_message_id: uniqueMsgId,
      room_id: roomId,
      content: finalContent,
      text: finalContent,
      media: attachedMedia,
      message_kind: messageKind,
    };

    wsRef.current.send(JSON.stringify(messagePayload));

    // Optimistic UI Update
    setMessages(prev => [...prev, {
      id: uniqueMsgId,
      sender: 'You',
      text: finalContent,
      media: attachedMedia,
      messageKind,
      time: new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }),
      isMe: true,
      status: 'sending', // Will update to sent visually
      isPinned: false,
      reactions: [],
      avatar: currentUser?.avatar || 'https://images.unsplash.com/photo-1570295999919-56ceb5ecca61?auto=format&fit=crop&w=150&q=80'
    }]);
    
    setMessageInput('');
    setAttachedMedia(null);
    setAttachedMediaType('');
    setReplyingTo(null);
    setShowEmojiPicker(false);
  };

  const handleEmojiSelect = (emojiData) => {
    setMessageInput(prev => prev + emojiData.emoji);
    setShowEmojiPicker(false);
  };

  const maskName = (name) => {
    if (canViewFullProfiles) return name;
    return `${name.charAt(0)}${'*'.repeat(name.length - 1)}`;
  };

  const activeTypingNames = Object.values(typingUsers).map(u => u.name);
  let typingString = '';
  if (activeTypingNames.length === 1) typingString = `${activeTypingNames[0]} is typing...`;
  else if (activeTypingNames.length === 2) typingString = `${activeTypingNames[0]} and ${activeTypingNames[1]} are typing...`;
  else if (activeTypingNames.length > 2) typingString = `Several people are typing...`;

  // ============================================================================
  // PRIVATE CALL & RINGTONE HANDLERS
  // ============================================================================
  const sendPrivateCallSignal = (payload) => {
    const socket = [wsRef.current, notificationSocketRef.current]
      .find(candidate => candidate?.readyState === WebSocket.OPEN);
    if (!socket) throw new Error('Call signaling is not connected');
    socket.send(JSON.stringify(payload));
  };

  const acceptPrivateCall = async () => {
    if (!incomingCallData || isAcceptingPrivateCall) return;
    const call = incomingCallData;
    setIsAcceptingPrivateCall(true);
    if (voiceToken) disconnectVoice();
    setPrivateCallMode(call.mode || 'video');
    stopRingtone();
    try {
      const res = await apiClient.post('/rooms/voice-token', {
        room_id: call.roomId,
        participant_name: currentUser?.name || t('coreUiGuest')
      });
      if (!res?.data?.token) throw new Error('No private call token was returned');
      setPrivateCallPeerName(call.fromName || t('coreUiCaller'));
      pendingPrivateCallRef.current = call;
      activePrivateCallPeerRef.current = call.fromId;
      activePrivateCallRoomRef.current = call.roomId;
      setPrivateCallToken(res.data.token);
      setIsInPrivateCall(true);
      setIncomingCallData(null);
    } catch (err) {
      console.error('Failed to join private room call:', err);
      toast.error(err.response?.data?.error || err.message || t('privateCallJoinFailed'));
      setIncomingCallData(call);
    } finally {
      setIsAcceptingPrivateCall(false);
    }
  };

  const rejectPrivateCall = (reason = 'rejected') => {
    const call = incomingCallData;
    if (!call) return;
    try {
      sendPrivateCallSignal({
        type: 'call_rejected',
        room_id: call.roomId,
        from: currentUser?.id,
        target_id: call.fromId,
        reason
      });
    } catch (error) {
      console.error('Could not decline the private call:', error);
      toast.error(t('declineNoticeFailed'));
    }
    setIncomingCallData(null);
    stopRingtone();
  };

  const endPrivateCall = () => {
    const pending = pendingPrivateCallRef.current;
    const peerId = activePrivateCallPeerRef.current || pending?.fromId;
    const roomId = activePrivateCallRoomRef.current || pending?.roomId;
    if (peerId && roomId) {
      try {
        sendPrivateCallSignal({
          type: pending ? 'call_rejected' : 'call_ended',
          room_id: roomId,
          from: currentUser?.id,
          target_id: peerId,
          ...(pending ? { reason: 'connection_failed' } : {})
        });
      } catch (error) {
        console.warn('Could not notify the other participant that the private call ended:', error);
      }
    }
    pendingPrivateCallRef.current = null;
    activePrivateCallPeerRef.current = '';
    activePrivateCallRoomRef.current = '';
    setIsInPrivateCall(false);
    setPrivateCallToken("");
    setPrivateCallPeerName('');
  };

  const handlePrivateCallConnected = () => {
    const call = pendingPrivateCallRef.current;
    if (!call) return;
    try {
      sendPrivateCallSignal({
        type: 'call_answered',
        room_id: call.roomId,
        from: currentUser?.id,
        target_id: call.fromId
      });
      pendingPrivateCallRef.current = null;
    } catch (error) {
      console.error('Could not confirm the connected private call:', error);
      toast.error(error.message || t('privateCallJoinFailed'));
      endPrivateCall();
    }
  };

  // ============================================================================
  // RENDERING
  // ============================================================================
  if (membershipStatus === 'checking') {
    return (
      <div className="flex h-full min-h-0 min-w-0 w-full flex-1 flex-col items-center justify-center bg-black p-2 text-center font-mono text-zinc-300 sm:p-3 lg:p-4">
        <ChattieLoader size={76} label={t('verifyingGroupAccess')} />
      </div>
    );
  }

  if (membershipStatus === 'locked' || membershipStatus === 'pending') {
    return (
      <div className="flex h-full min-h-0 min-w-0 w-full flex-1 flex-col items-center justify-center bg-black p-2 text-center font-mono text-zinc-300 sm:p-3 lg:p-4">
        <div className="w-20 h-20 bg-zinc-950 border-2 border-zinc-800 flex items-center justify-center text-4xl mb-6 shadow-[8px_8px_0px_rgba(var(--highlight-rgb), 0.05)]">
          {selectedRoom.icon || '🔒'}
        </div>
        <h2 className="text-xl font-black text-white uppercase tracking-widest mb-2">{selectedRoom.name}</h2>
        <p className="text-xs font-bold text-zinc-500 uppercase tracking-widest max-w-sm leading-relaxed mb-8">
          {t('privateGroupNotice')}
        </p>

        {membershipStatus === 'pending' ? (
          <div className="px-6 py-4 bg-zinc-900 border-2 border-yellow-500/50 text-yellow-400 font-black text-xs uppercase tracking-widest flex items-center gap-2">
            <Loader2 className="w-4 h-4 animate-spin" /> WAITING FOR ADMIN APPROVAL...
          </div>
        ) : (
          <div className="flex flex-col gap-3 w-full max-w-xs">
            <button
              onClick={handleKnockToJoin}
              className="py-4 bg-white text-black border-2 border-white font-black uppercase tracking-widest text-xs hover:bg-zinc-200 transition-colors shadow-[4px_4px_0px_rgba(var(--highlight-rgb), 0.2)] flex items-center justify-center gap-2"
            >
              <KeyRound className="w-4 h-4" /> KNOCK TO ENTER
            </button>
            <button 
              onClick={() => navigate('/rooms')}
              className="py-3 bg-black text-zinc-400 border-2 border-zinc-800 font-bold uppercase tracking-widest text-xs hover:text-white hover:border-zinc-600 transition-colors"
            >
              Return to Directory
            </button>
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-0 min-w-0 w-full bg-black text-zinc-300 font-mono overflow-hidden relative rounded-none" style={{ fontFamily: 'Plus Jakarta Sans, sans-serif' }}>
      
      <div className="flex-1 flex flex-col min-w-0 h-full relative z-10">
        
        <header className="flex flex-col border-b-2 border-zinc-800 bg-black shrink-0 shadow-[0_4px_20px_rgba(var(--shadow-rgb), 0.5)] z-20">
          <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 md:px-6">
            <div className="flex items-center gap-4">
              <button 
                onClick={() => navigate('/rooms')}
                aria-label={t('groupDirectoryTitle')}
                className="max-md:min-h-11 max-md:min-w-11 md:hidden p-2 border-2 border-zinc-800 hover:border-white hover:text-white transition-colors bg-zinc-950"
              >
                <ChevronLeft className="w-5 h-5" />
              </button>
              <div className="flex items-center gap-3">
                <div className="w-10 h-10 border-2 border-zinc-500 bg-zinc-900 flex items-center justify-center font-bold text-white text-xl">
                  {selectedRoom.icon}
                </div>
                <div>
                  <h2 className="text-lg font-black text-white uppercase tracking-widest flex items-center gap-2">
                    {selectedRoom.name}
                  </h2>
                  <span className="text-[9px] font-bold text-green-400 uppercase tracking-widest flex items-center gap-1">
                    <span className="w-1.5 h-1.5 bg-green-500 animate-pulse rounded-full" /> {onlineCount} online
                  </span>
                </div>
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-end gap-1.5 shrink-0">
              {isUserAdmin && (
                <button
                  onClick={() => setShowShareModal(true)}
                  className="hidden sm:flex items-center gap-1.5 px-3 py-2 border-2 border-zinc-800 bg-zinc-950 text-zinc-300 hover:border-white hover:text-white transition-colors text-[10px] font-black uppercase tracking-widest"
                >
                  <Share2 className="w-3.5 h-3.5" /> Invite
                </button>
              )}

              {isUserAdmin && (
                <button 
                  onClick={openAdminPanel}
                  className="max-md:min-h-11 max-md:px-2 flex items-center gap-1.5 px-3 py-2 border-2 border-yellow-500/50 bg-yellow-500/10 text-yellow-400 hover:bg-yellow-500 hover:text-black transition-colors text-[10px] font-black uppercase tracking-widest"
                >
                  <ShieldCheck className="w-3.5 h-3.5" /> Admin Panel {roomAdminData?.pendingCount > 0 && `(${roomAdminData.pendingCount})`}
                </button>
              )}

              <button 
                onClick={() => {
                  setIsNotificationsMuted(!isNotificationsMuted);
                  toast(t(isNotificationsMuted ? 'coreUiAlertsEnabled' : 'coreUiAlertsMuted'));
                }}
                className={`hidden sm:flex p-2 border-2 transition-colors ${isNotificationsMuted ? 'text-zinc-600 border-zinc-800 bg-zinc-950' : 'text-zinc-400 border-transparent hover:border-zinc-700 hover:bg-zinc-900 hover:text-white'}`}
              >
                {isNotificationsMuted ? <BellOff className="w-5 h-5" /> : <Bell className="w-5 h-5" />}
              </button>

              <button
                onClick={() => setIsMessageSearchOpen((open) => !open)}
                aria-label={t(isMessageSearchOpen ? 'coreUiCloseMessageSearch' : 'coreUiSearchMessages')}
                className={`max-md:min-h-11 max-md:min-w-11 p-2 border-2 transition-colors ${isMessageSearchOpen ? 'border-white bg-white text-black' : 'border-transparent text-zinc-400 hover:border-zinc-700 hover:bg-zinc-900 hover:text-white'}`}
              >
                <Search className="w-5 h-5" />
              </button>
              
              <button 
                onClick={handleLeaveRoom}
                className="max-md:min-h-11 max-md:min-w-11 flex items-center gap-1.5 p-2 border-2 border-transparent text-red-500 hover:border-red-900 hover:bg-zinc-950 transition-colors text-[10px] font-black uppercase tracking-widest"
                title={t('coreUiLeaveRoom')}
                aria-label={t('coreUiLeaveRoom')}
              >
                <DoorOpen className="w-5 h-5" />
              </button>

              <button 
                onClick={() => setShowSidebar(!showSidebar)}
                aria-label="Show participants"
                aria-expanded={showSidebar}
                className={`max-md:min-h-11 max-md:min-w-11 p-2 border-2 transition-colors flex items-center gap-2 ${showSidebar ? 'bg-white text-black border-white' : 'text-zinc-400 border-transparent hover:border-zinc-700 hover:bg-zinc-900 hover:text-white'} lg:border-white lg:bg-white lg:text-black`}
              >
                <Users className="w-5 h-5" />
                <span className="hidden lg:inline text-[10px] font-black uppercase tracking-widest">PARTICIPANTS ({onlineCount})</span>
              </button>
            </div>
          </div>

          {roomHasVoiceFeatures && (
            <div className="flex flex-wrap items-center justify-between gap-3 border-t border-zinc-800 bg-black px-4 py-3 md:px-6">
              <div className="flex items-center gap-3">
                <span className={`h-2.5 w-2.5 rounded-full ${voiceSession.active ? 'bg-red-500 animate-pulse' : 'bg-zinc-600'}`} />
                <div>
                  <p className="text-[11px] font-bold tracking-wide text-white">
                    {t(voiceSession.active ? 'coreUiLiveVoiceSpace' : 'coreUiVoiceSpaceNotLive')}
                  </p>
                  <p className="text-[10px] text-zinc-400">
                    {t(voiceSession.active ? 'coreUiJoinToListen' : 'coreUiTextChatAlwaysAvailable')}
                  </p>
                </div>
              </div>
              <div className="flex items-center gap-2">
                {voiceSession.active && canUseVoiceChannel && activeMode !== 'voice' && (
                  <button
                    onClick={handleJoinVoice}
                    className="max-md:min-h-11 flex items-center gap-2 border-2 border-white bg-white px-4 py-2 text-[10px] font-black uppercase tracking-widest text-black transition-colors hover:bg-zinc-200"
                  >
                    <Headphones className="h-4 w-4" /> {t('coreUiJoinVoice')}
                  </button>
                )}
                {activeMode === 'voice' && (
                  <button onClick={disconnectVoice} className="max-md:min-h-11 border-2 border-zinc-700 px-3 py-2 text-[9px] font-black uppercase tracking-widest text-zinc-300 hover:border-white hover:text-white">
                    {t('coreUiBackToChat')}
                  </button>
                )}
                {isUserAdmin && (voiceSession.active ? (
                  <button
                    onClick={handleEndVoiceSession}
                    disabled={isUpdatingVoiceSession}
                    className="max-md:min-h-11 border-2 border-red-500/60 px-3 py-2 text-[9px] font-black uppercase tracking-widest text-red-400 hover:bg-red-500 hover:text-black disabled:opacity-50"
                  >
                    {isUpdatingVoiceSession ? t('coreUiPleaseWait') : t('coreUiEndVoice')}
                  </button>
                ) : (
                  <button
                    onClick={handleStartVoiceSession}
                    disabled={isUpdatingVoiceSession}
                    className="max-md:min-h-11 border-2 border-zinc-700 px-3 py-2 text-[9px] font-black uppercase tracking-widest text-zinc-300 hover:border-yellow-400 hover:text-yellow-400 disabled:opacity-50"
                  >
                    {isUpdatingVoiceSession ? t('coreUiPleaseWait') : t('coreUiStartVoice')}
                  </button>
                ))}
              </div>
            </div>
          )}
        </header>

        {activeMode === 'text' && (isMessageSearchOpen || latestPinnedMessage) && (
          <div className="shrink-0 border-b border-zinc-800 bg-zinc-950 px-4 py-2 md:px-6">
            {isMessageSearchOpen && (
              <div className="flex items-center gap-3">
                <Search className="h-4 w-4 shrink-0 text-zinc-500" />
                <input
                  type="search"
                  value={messageSearch}
                  onChange={(event) => setMessageSearch(event.target.value)}
                  placeholder={t('coreUiSearchRecentMessages')}
                  aria-label={t('coreUiSearchRecentMessages')}
                  className="max-md:min-h-11 min-w-0 flex-1 bg-transparent py-2 text-base md:text-sm text-white outline-none placeholder:text-zinc-600"
                  autoFocus
                />
                <span className="shrink-0 text-[9px] font-bold uppercase tracking-widest text-zinc-500">
                  {normalizedMessageSearch ? `${visibleMessages.length} found` : `${messages.length} loaded`}
                </span>
                <button
                  onClick={() => {
                    setMessageSearch('');
                    setIsMessageSearchOpen(false);
                  }}
                  aria-label={t('coreUiCloseMessageSearch')}
                  className="p-1 text-zinc-500 hover:text-white"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
            )}
            {!normalizedMessageSearch && latestPinnedMessage && (
              <button
                onClick={() => jumpToMessage(latestPinnedMessage.id)}
                className="flex w-full items-center gap-3 border-l-2 border-yellow-500 px-2 py-2 text-left hover:bg-zinc-900"
              >
                <Pin className="h-4 w-4 shrink-0 text-yellow-400" />
                <span className="shrink-0 text-[9px] font-black uppercase tracking-widest text-yellow-400">
                  {pinnedMessages.length > 1 ? t('coreUiPinnedCount', { count: pinnedMessages.length }) : t('coreUiPinned')}
                </span>
                <span className="min-w-0 flex-1 truncate text-xs text-zinc-300">
                  {latestPinnedMessage.sender}: {parseMessageContent(latestPinnedMessage.text).text || t('coreUiMediaAttachment')}
                </span>
                <span className="shrink-0 text-[8px] font-black uppercase tracking-widest text-zinc-600">{t('coreUiJump')}</span>
              </button>
            )}
          </div>
        )}

        {activeMode === 'text' && (
          <>
            <div className="min-h-0 flex-1 overflow-y-auto custom-scrollbar p-2 sm:p-3 lg:p-4 space-y-4 bg-black relative">
              <section className="w-full border border-zinc-800 bg-zinc-950 p-3 sm:p-4">
                <div className="flex flex-col gap-4 md:flex-row md:items-start md:justify-between">
                  <div className="min-w-0">
                    <p className="mb-1 text-[9px] font-black uppercase tracking-[0.2em] text-zinc-500">{t('coreUiAboutThisRoom')}</p>
                    <p className="max-w-3xl text-sm leading-relaxed text-zinc-300">
                      {selectedRoom.description || selectedRoom.desc || t('coreUiRoomRespectRules')}
                    </p>
                  </div>
                  <div className="flex shrink-0 flex-wrap gap-2 text-[9px] font-black uppercase tracking-widest">
                    <span className="border border-zinc-700 px-2 py-1 text-zinc-300">
                    {selectedRoom.content_mode === 'mature' ? t('coreUiAdultRoom') : t('coreUiGeneralRoom')}
                    </span>
                    {selectedRoom.slow_mode_seconds > 0 && (
                      <span className="border border-zinc-700 px-2 py-1 text-zinc-300">{selectedRoom.slow_mode_seconds}s slow mode</span>
                    )}
                    {selectedRoom.is_read_only && <span className="border border-zinc-700 px-2 py-1 text-zinc-300">{t('coreUiModeratorOnlyPosting')}</span>}
                    {selectedRoom.tags?.map((tag, idx) => (
                      <span key={idx} className="border border-zinc-700 px-2 py-1 text-zinc-400">#{tag}</span>
                    ))}
                  </div>
                </div>
                {selectedRoom.rules && (
                  <details className="mt-3 border-t border-zinc-800 pt-3">
                    <summary className="cursor-pointer text-[9px] font-black uppercase tracking-widest text-yellow-400">{t('coreUiRoomRules')}</summary>
                    <p className="mt-2 whitespace-pre-wrap text-[10px] leading-relaxed text-zinc-400">{selectedRoom.rules}</p>
                  </details>
                )}
              </section>

              {isLoadingMessages && messages.length === 0 ? (
                <div className="flex items-center justify-center gap-2 py-12 text-zinc-500">
                  <Loader2 className="h-4 w-4 animate-spin" />
                  <span className="text-[9px] font-black uppercase tracking-widest">{t('coreUiLoadingConversation')}</span>
                </div>
              ) : visibleMessages.length === 0 ? (
                <div className="mx-auto max-w-md py-12 text-center">
                  <MessageSquare className="mx-auto mb-3 h-6 w-6 text-zinc-700" />
                  <p className="text-xs font-black uppercase tracking-widest text-zinc-400">
                    {t(normalizedMessageSearch ? 'coreUiNoMatchingMessages' : 'coreUiStartConversation')}
                  </p>
                  <p className="mt-2 text-[10px] leading-relaxed text-zinc-600">
                    {normalizedMessageSearch
                      ? t('coreUiTryAnotherPhrase')
                      : t('coreUiSayHello')}
                  </p>
                </div>
              ) : visibleMessages.map((msg, idx) => {
                const { quote, text } = parseMessageContent(msg.text);
                const showAvatar = !msg.isMe && (idx === 0 || visibleMessages[idx - 1]?.sender !== msg.sender);
                const messageRole = msg.role || roomParticipants.find((p) => p.id === msg.sender_id)?.role;
                const roleLabel = getRoomRoleLabel(messageRole);

                return (
                  <div
                    key={msg.id}
                    ref={(element) => {
                      if (element) messageRefs.current.set(msg.id, element);
                      else messageRefs.current.delete(msg.id);
                    }}
                    className={`flex gap-3 md:gap-4 w-full group ${msg.isMe ? 'flex-row-reverse' : 'flex-row'}`}
                  >
                    
                    {!msg.isMe && (
                      <div className="shrink-0 flex flex-col justify-end pb-1 w-10">
                        {showAvatar && (
                          <div className="relative">
                            <img 
                              src={msg.avatar} alt={t('coreUiAvatar')}
                              onClick={() => setSelectedProfile({ name: msg.sender, avatar: msg.avatar, role: messageRole || 'member', id: msg.sender_id })}
                              className={`w-10 h-10 object-cover grayscale border-2 cursor-pointer transition-colors ${canViewFullProfiles ? 'border-zinc-700 hover:border-white' : 'blur-[2px] border-zinc-800'}`}
                            />
                            {!canViewFullProfiles && <Lock className="absolute inset-0 m-auto w-4 h-4 text-zinc-400 drop-shadow-md pointer-events-none" />}
                          </div>
                        )}
                      </div>
                    )}

                    <button onClick={() => setReplyingTo(msg)} className={`opacity-0 group-hover:opacity-100 transition-opacity p-2 text-zinc-500 hover:text-white ${msg.isMe ? 'mr-auto' : ''}`}>
                      <Reply className="w-4 h-4" />
                    </button>

                    <div className={`flex flex-col max-w-[85%] md:max-w-[70%] ${msg.isMe ? 'items-end' : 'items-start'}`}>
                      {(showAvatar || msg.isMe) && (
                        <div className="flex items-center gap-2 mb-1.5">
                          <span className="text-[9px] font-black uppercase tracking-widest text-zinc-500">
                            {msg.sender}
                          </span>
                          {roleLabel && (
                            <span className={`border px-1.5 py-0.5 text-[8px] font-black tracking-widest ${
                              messageRole === 'creator' ? 'border-yellow-500/50 text-yellow-400' : 'border-sky-500/40 text-sky-300'
                            }`}>
                              {roleLabel}
                            </span>
                          )}
                        </div>
                      )}
                      
                      <div className={`chat-bubble ${msg.isMe ? 'chat-bubble--mine' : 'chat-bubble--other'} flex max-w-full flex-col gap-2 border p-3.5 text-sm font-medium leading-relaxed tracking-wide
                          ${msg.isMe ? 'border-white/80 bg-gradient-to-br from-white to-zinc-100 text-black shadow-white/10'
                                   : 'border-zinc-600 bg-gradient-to-br from-zinc-900 to-black text-white shadow-black/30'}
                      `}>
                        {quote && (
                          <div className={`pl-3 border-l-2 mb-2 italic text-xs ${msg.isMe ? 'border-black/20 text-black/70' : 'border-white/20 text-white/70'}`}>
                            {quote}
                          </div>
                        )}
                        {msg.media && msg.messageKind === 'voice_note' ? (
                          <audio src={msg.media} controls className="max-w-[min(70vw,16rem)]" aria-label={t('afterDarkUiVoiceNote')} />
                        ) : msg.media ? (
                          <img src={msg.media} alt={t('coreUiAttachedFile')} className="max-w-[min(70vw,16rem)] border-2 border-black/20 overflow-hidden object-cover" />
                        ) : null}
                        {text && <div>{text}</div>}
                      </div>
                      <div className="flex flex-wrap items-center gap-1 mt-1">
                        {msg.isPinned && <span className="text-[9px] uppercase font-black tracking-widest text-yellow-400">{t('coreUiPinned')}</span>}
                        {(msg.reactions || []).map((reaction) => (
                          <button
                            key={reaction.emoji}
                            onClick={() => handleToggleReaction(msg, reaction.emoji)}
                            className={`px-2 py-1 border text-[10px] ${reaction.reacted ? 'border-yellow-500 text-yellow-300' : 'border-zinc-700 text-zinc-400'}`}
                            aria-label={t('coreUiToggleReaction', { emoji: reaction.emoji })}
                          >
                            {reaction.emoji} {reaction.count}
                          </button>
                        ))}
                        <button onClick={() => handleToggleReaction(msg, '👍')} className="px-2 py-1 border border-zinc-800 text-[10px] text-zinc-500 hover:text-white" aria-label={t('coreUiReactThumbsUp')}>+ 👍</button>
                        {canModerateRoom && (
                          <button onClick={() => handleTogglePin(msg)} className="px-2 py-1 border border-zinc-800 text-[9px] font-black uppercase tracking-widest text-zinc-500 hover:text-yellow-400">
                            {t(msg.isPinned ? 'coreUiUnpin' : 'coreUiPin')}
                          </button>
                        )}
                      </div>
                      
                      <div className="flex items-center gap-1 mt-1">
                        <span className="text-[9px] font-black tracking-widest text-zinc-500">{msg.time}</span>
                        {msg.isMe && (
                          <span className="text-zinc-500 ml-1">
                            {msg.status === 'sending' ? <Loader2 className="w-3 h-3 animate-spin" /> : <CheckCheck className="w-3 h-3" />}
                          </span>
                        )}
                      </div>
                    </div>
                  </div>
                );
              })}

              <div className={`transition-opacity duration-300 ${activeTypingNames.length > 0 ? 'opacity-100' : 'opacity-0'} pointer-events-none mb-2`}>
                <div className="flex items-center gap-3">
                  <div className="px-4 py-3 shadow-sm rounded-[20px] rounded-bl-sm flex items-center gap-2 bg-zinc-900 border-2 border-zinc-800">
                    <div className="flex gap-1">
                      <span className="w-1.5 h-1.5 rounded-full bg-zinc-500 animate-bounce"></span>
                      <span className="w-1.5 h-1.5 rounded-full bg-zinc-500 animate-bounce" style={{ animationDelay: '0.2s' }}></span>
                      <span className="w-1.5 h-1.5 rounded-full bg-zinc-500 animate-bounce" style={{ animationDelay: '0.4s' }}></span>
                    </div>
                    <span className="text-[9px] font-black uppercase text-zinc-500 ml-1">{typingString}</span>
                  </div>
                </div>
              </div>

              <div ref={messagesEndRef} className="h-4" />
            </div>

            <div className="p-4 max-md:pb-[calc(1rem+env(safe-area-inset-bottom))] bg-zinc-950 border-t border-zinc-800 shrink-0 relative z-30">
              
              {showEmojiPicker && (
                <div className="absolute bottom-[calc(100%+10px)] left-16 bg-black border-2 border-zinc-700 p-2 shadow-[8px_8px_0px_rgba(var(--highlight-rgb), 0.1)] z-50">
                  <Suspense fallback={<div className="p-4 text-xs text-zinc-400">{t('coreUiLoadingEmoji')}</div>}>
                    <EmojiPicker theme={theme} onEmojiClick={handleEmojiSelect} searchDisabled={true} skinTonesDisabled={true} height={350} width={300} />
                  </Suspense>
                </div>
              )}

              <div className="flex flex-col gap-2">
                
                {replyingTo && (
                  <div className="flex items-center justify-between bg-zinc-900 border-l-2 border-white p-2 w-max max-w-full">
                    <div className="flex flex-col overflow-hidden text-xs px-2">
                      <span className="text-white font-black uppercase tracking-widest">{replyingTo.sender}</span>
                      <span className="text-zinc-400 truncate">{parseMessageContent(replyingTo.text).text || t('coreUiMedia')}</span>
                    </div>
                    <button onClick={() => setReplyingTo(null)} className="p-1 text-zinc-500 hover:text-white"><X className="w-3 h-3" /></button>
                  </div>
                )}

                {attachedMedia && (
                  <div className="flex items-center gap-4 bg-black border-2 border-zinc-700 p-2 w-max">
                    {attachedMediaType.toLowerCase().startsWith('audio/') ? (
                      <audio src={attachedMedia} controls className="max-w-48" aria-label={t('afterDarkUiVoiceNote')} />
                    ) : (
                      <img src={attachedMedia} alt={t('coreUiPreview')} className="w-12 h-12 object-cover border-2 border-zinc-800" />
                    )}
                    <div className="flex flex-col pr-2">
                      <span className="text-[9px] font-black uppercase text-zinc-400">{attachedMediaType.toLowerCase().startsWith('audio/') ? t('afterDarkUiVoiceNote') : t('coreUiAttachedFile')}</span>
                      <span className="text-[10px] font-bold text-white uppercase">{t('coreUiReadyToSend')}</span>
                    </div>
                    <button onClick={() => { setAttachedMedia(null); setAttachedMediaType(''); }} className="p-1 bg-red-500 text-black hover:bg-red-600 transition-colors border-2 border-black">
                      <X className="w-3 h-3" />
                    </button>
                  </div>
                )}

                <div className="flex gap-3">
                  <input ref={voiceNoteInputRef} type="file" accept="audio/*" onChange={handleVoiceNotePicked} className="hidden" />
                  <div className="flex items-center gap-0.5 md:gap-1 shrink-0 rounded-2xl bg-white/[0.04] border border-white/10 p-0.5 md:p-1">
                    <button onClick={handleMediaClick} aria-label={t('coreUiAttachMedia')} className={`max-md:min-h-11 max-md:min-w-11 p-1.5 md:p-2 transition-colors border-2 relative ${canSendMedia ? 'text-zinc-500 hover:text-white border-transparent hover:border-zinc-700 hover:bg-zinc-900' : 'text-zinc-800 border-transparent cursor-not-allowed'}`}>
                      <ImageIcon className="w-4 h-4" />
                      {!canSendMedia && <Lock className="w-2.5 h-2.5 absolute top-1 right-1 text-zinc-600" />}
                    </button>
                    <button type="button" onClick={handleVoiceNoteClick} disabled={isUploadingVoiceNote} aria-label={t('afterDarkUiVoiceNote')} title={t('afterDarkUiVoiceNote')} className="max-md:min-h-11 max-md:min-w-11 p-1.5 md:p-2 text-zinc-500 transition-colors border-2 border-transparent hover:border-zinc-700 hover:bg-zinc-900 hover:text-white disabled:opacity-50">
                      {isUploadingVoiceNote ? <Loader2 className="h-4 w-4 animate-spin" /> : <Mic className="h-4 w-4" />}
                    </button>
                    <button onClick={() => setShowEmojiPicker(!showEmojiPicker)} aria-label={t('coreUiChooseEmoji')} className="max-md:min-h-11 max-md:min-w-11 p-1.5 md:p-2 text-zinc-500 hover:text-white border-2 border-transparent hover:border-zinc-700 hover:bg-zinc-900 transition-colors">
                      <Smile className="w-4 h-4" />
                    </button>
                  </div>

                  <textarea
                    value={messageInput}
                    onChange={handleTyping}
                    onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); handleSendMessage(); } }}
                    placeholder={t('coreUiTypeMessage')}
                    className="flex-1 rounded-2xl bg-zinc-950 border border-zinc-800 p-3 text-white text-base md:text-sm resize-none outline-none focus:border-zinc-500 transition-colors custom-scrollbar"
                    rows="2"
                  />

                  <button 
                    onClick={handleSendMessage}
                    disabled={(!messageInput.trim() && !attachedMedia) || isUploadingVoiceNote}
                    className="max-md:min-h-11 w-11 shrink-0 md:w-24 rounded-2xl bg-white border border-white text-black flex flex-col items-center justify-center gap-1 font-black uppercase tracking-widest hover:bg-zinc-200 disabled:opacity-50 transition-colors"
                  >
                    <Send className="w-5 h-5" />
                    <span className="hidden text-[10px] md:inline">{t('send')}</span>
                  </button>
                </div>
              </div>
            </div>
          </>
        )}

        {activeMode === 'voice' && (
          <div className="flex-1 bg-black flex flex-col relative">
            {!canUseVoiceChannel ? (
              <div className="flex-1 flex flex-col items-center justify-center p-6 text-center">
                <Crown className="w-16 h-16 text-yellow-500 mb-6 drop-shadow-[0_0_15px_rgba(var(--warning-rgb), 0.5)]" />
                <h3 className="text-2xl font-black text-white uppercase tracking-widest mb-4">{t('coreUiPremiumRequired')}</h3>
                <p className="text-zinc-400 text-xs font-bold uppercase tracking-widest max-w-md leading-relaxed mb-8">
                  {t('coreUiVoicePremiumDescription')}
                </p>
              </div>
            ) : !voiceToken ? (
              <div className="flex-1 flex flex-col items-center justify-center p-6 text-center">
                <Headphones className="w-16 h-16 text-zinc-600 mb-6" />
                <button 
                  onClick={connectToVoice}
                  disabled={isConnectingVoice}
                  className="px-10 py-4 bg-white text-black border-2 border-white font-black uppercase tracking-widest text-[10px] hover:bg-zinc-200 transition-colors shadow-[4px_4px_0px_rgba(var(--highlight-rgb), 0.2)] disabled:opacity-50"
                >
                  {isConnectingVoice ? t('coreUiConnecting') : t('coreUiConnectToAudio')}
                </button>
              </div>
            ) : (
              <LiveKitRoom
                serverUrl={LIVEKIT_URL}
                token={voiceToken}
                connect={true}
                audio={false}
                options={LIVEKIT_ROOM_OPTIONS}
                connectOptions={LIVEKIT_CONNECT_OPTIONS}
                onConnected={() => {
                  setVoiceConnectionState('connected');
                  toast.success(t('coreUiVoiceConnected'));
                }}
                onDisconnected={() => setVoiceConnectionState('disconnected')}
                onError={(error) => {
                  console.error('[ROOM VOICE] LiveKit connection failed:', error);
                  setVoiceConnectionState('failed');
                  toast.error(error.message || t('coreUiVoiceConnectFailed'));
                  setVoiceToken('');
                  setActiveMode('text');
                }}
                className="flex-1 flex flex-col"
              >
                <RoomAudioRenderer />
                <div className="flex-1 p-5 md:p-10 overflow-y-auto custom-scrollbar">
                  <div className="mb-4 flex items-center justify-between gap-3 rounded-xl border border-white/10 bg-white/[0.03] px-4 py-3">
                    <span className="flex items-center gap-2 text-xs font-semibold text-zinc-300">
                      <span className={`h-2 w-2 rounded-full ${
                        voiceConnectionState === 'connected' ? 'bg-green-400' :
                          voiceConnectionState === 'connecting' ? 'animate-pulse bg-yellow-400' : 'bg-zinc-600'
                      }`} />
                      {t(voiceConnectionState === 'connected'
                        ? 'coreUiVoiceConnectionConnected'
                        : voiceConnectionState === 'connecting'
                          ? 'coreUiVoiceConnectionConnecting'
                          : 'coreUiVoiceConnectionDisconnected')}
                    </span>
                    {!canPublishVoice && currentRoomRole === 'member' && (
                      <button
                        type="button"
                        onClick={handleSpeakRequest}
                        disabled={isUpdatingSpeakRequest || voiceConnectionState !== 'connected'}
                        className={`flex min-h-10 items-center gap-2 rounded-lg border px-3 py-2 text-[10px] font-black uppercase tracking-wide transition-colors disabled:cursor-not-allowed disabled:opacity-50 ${
                          hasRequestedToSpeak
                            ? 'border-yellow-500/60 bg-yellow-500/10 text-yellow-200 hover:bg-yellow-500/20'
                            : 'border-zinc-700 text-zinc-200 hover:border-yellow-400 hover:text-yellow-200'
                        }`}
                      >
                        {isUpdatingSpeakRequest
                          ? <Loader2 className="h-4 w-4 animate-spin" />
                          : <Hand className="h-4 w-4" />}
                        {t(hasRequestedToSpeak ? 'coreUiWithdrawSpeakRequest' : 'coreUiRequestSpeak')}
                      </button>
                    )}
                  </div>
                  <ActiveVoiceGrid
                    members={roomParticipants}
                    canModerate={canModerateRoom}
                    onSetMemberRole={handleSetMemberRole}
                  />
                </div>

                <div className="p-4 md:p-6 bg-zinc-950 border-t border-zinc-800 flex items-center justify-center gap-4 z-20">
                  {canPublishVoice ? (
                    <RoomVoiceControls />
                  ) : (
                    <span className="flex items-center gap-2 border border-zinc-800 px-4 py-3 text-[9px] font-black uppercase tracking-widest text-zinc-400">
                      <Headphones className="h-4 w-4" /> {t('coreUiListeningOnly')}
                    </span>
                  )}

                  <button onClick={disconnectVoice} className="border-2 border-zinc-700 px-6 py-3 text-zinc-300 font-black uppercase tracking-widest text-[10px] hover:border-white hover:text-white transition-colors">
                    Disconnect
                  </button>
                </div>
              </LiveKitRoom>
            )}
          </div>
        )}
      </div>

      {showAdminModal && roomAdminData && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div className="absolute inset-0 bg-black/80 backdrop-blur-sm" onClick={() => setShowAdminModal(false)} />
          <div className="relative w-full max-w-lg bg-black border-2 border-yellow-500/50 shadow-[8px_8px_0px_rgba(var(--warning-rgb), 0.2)] flex flex-col z-10">
            <div className="flex items-center justify-between border-b-2 border-zinc-800 bg-zinc-950 p-4">
               <div className="flex items-center gap-4">
                  <button onClick={() => setIsEditingRoom(false)} className={`text-[10px] font-black uppercase tracking-widest pb-1 border-b-2 ${!isEditingRoom ? 'text-yellow-400 border-yellow-400' : 'text-zinc-500 border-transparent hover:text-white'}`}>
                    <ShieldCheck className="w-4 h-4 inline mr-1" /> Access List
                  </button>
                  <button onClick={() => setIsEditingRoom(true)} className={`text-[10px] font-black uppercase tracking-widest pb-1 border-b-2 ${isEditingRoom ? 'text-yellow-400 border-yellow-400' : 'text-zinc-500 border-transparent hover:text-white'}`}>
                    <Settings className="w-4 h-4 inline mr-1" /> Room Settings
                  </button>
               </div>
              <button onClick={() => setShowAdminModal(false)} className="p-1 text-zinc-500 hover:text-white"><X className="w-5 h-5" /></button>
            </div>

            <div className="max-h-[70dvh] overflow-y-auto p-6 space-y-6 custom-scrollbar">
               {isEditingRoom ? (
                  <div className="space-y-4">
                     <div>
                        <label className="text-[10px] font-black text-zinc-500 uppercase tracking-widest block mb-2">{t('coreUiRoomName')}</label>
                        <input type="text" value={editRoomForm.name} onChange={e => setEditRoomForm(p => ({...p, name: e.target.value}))} className="w-full bg-zinc-950 border-2 border-zinc-800 text-white p-3 text-xs outline-none focus:border-yellow-500" />
                     </div>
                     <div>
                        <label className="text-[10px] font-black text-zinc-500 uppercase tracking-widest block mb-2">{t('coreUiDescription')}</label>
                        <textarea value={editRoomForm.description} onChange={e => setEditRoomForm(p => ({...p, description: e.target.value}))} className="w-full bg-zinc-950 border-2 border-zinc-800 text-white p-3 text-xs outline-none focus:border-yellow-500 resize-none h-24" />
                     </div>
                     <div>
                        <label className="text-[10px] font-black text-zinc-500 uppercase tracking-widest block mb-2">{t('coreUiRoomRules')}</label>
                        <textarea value={editRoomForm.rules} onChange={e => setEditRoomForm(p => ({...p, rules: e.target.value}))} className="w-full bg-zinc-950 border-2 border-zinc-800 text-white p-3 text-xs outline-none focus:border-yellow-500 resize-none h-20" />
                     </div>
                     <div className="grid grid-cols-2 gap-3">
                        <label className="text-[10px] font-black text-zinc-500 uppercase tracking-widest">
                           Content mode
                           <select value={editRoomForm.content_mode} onChange={e => setEditRoomForm(p => ({...p, content_mode: e.target.value}))} className="mt-2 w-full bg-zinc-950 border-2 border-zinc-800 text-white p-3 text-xs">
                              <option value="general">{t('coreUiGeneral')}</option>
                              <option value="mature">{t('coreUiMature18Plus')}</option>
                           </select>
                        </label>
                        <label className="text-[10px] font-black text-zinc-500 uppercase tracking-widest">
                           Slow mode (seconds)
                           <input type="number" min="0" max="300" value={editRoomForm.slow_mode_seconds} onChange={e => setEditRoomForm(p => ({...p, slow_mode_seconds: e.target.value}))} className="mt-2 w-full bg-zinc-950 border-2 border-zinc-800 text-white p-3 text-xs" />
                        </label>
                     </div>
                     <div className="grid grid-cols-2 gap-3 text-[10px] font-black uppercase tracking-widest text-zinc-400">
                        {[
                          ['allow_media', t('coreUiAllowMedia')],
                          ['allow_links', t('coreUiAllowLinks')],
                          ['is_read_only', 'Moderator-only posting'],
                        ].map(([key, label]) => (
                          <label key={key} className="flex items-center gap-2 border-2 border-zinc-800 bg-zinc-950 p-3">
                            <input type="checkbox" checked={Boolean(editRoomForm[key])} onChange={e => setEditRoomForm(p => ({...p, [key]: e.target.checked}))} />
                            {label}
                          </label>
                        ))}
                     </div>
                     <button onClick={handleUpdateRoomDetails} className="w-full py-3 bg-yellow-500 text-black font-black uppercase tracking-widest text-[10px] border-2 border-yellow-500 hover:bg-yellow-400 mt-2">
                        <Edit3 className="w-4 h-4 inline mr-2" /> Save Changes
                     </button>
                  </div>
               ) : (
                  <>
                     <div className="bg-zinc-950 p-4 border-2 border-zinc-800">
                        <h3 className="text-[9px] font-black text-zinc-500 uppercase tracking-widest mb-2">{t('coreUiShareableInviteLink')}</h3>
                        <div className="flex items-center gap-2">
                           <input type="text" readOnly value={absoluteRoomInviteLink(roomAdminData.inviteLink) || 'Generating link...'} className="flex-1 bg-black border-2 border-zinc-800 px-3 py-2 text-xs text-white font-bold outline-none" />
                           <button onClick={copyInviteLink} className="px-4 py-2 bg-white text-black font-black uppercase text-[10px] border-2 border-white hover:bg-zinc-200">
                           {copiedLink ? <Check className="w-4 h-4" /> : <Copy className="w-4 h-4" />}
                           </button>
                        </div>
                     </div>

                     <div>
                        <h3 className="text-[10px] font-black text-white uppercase tracking-widest mb-3 flex items-center gap-2">
                           <UserCheck className="w-4 h-4 text-blue-400" /> Pending Join Requests ({roomAdminData.pendingCount || 0})
                        </h3>
                        {!joinRequests.length ? (
                           <p className="text-[10px] text-zinc-500 uppercase tracking-widest p-4 border-2 border-dashed border-zinc-800 text-center">{t('coreUiNoPendingRequests')}</p>
                        ) : (
                           <div className="space-y-2">
                              {joinRequests.map((request) => (
                                <div key={request.id} className="flex items-center justify-between gap-3 border-2 border-zinc-800 bg-zinc-950 p-3">
                                  <div className="flex items-center gap-3 min-w-0">
                                    {request.avatar && <img src={request.avatar} alt="" className="w-9 h-9 object-cover border border-zinc-700" />}
                                    <span className="truncate text-[10px] font-black uppercase tracking-widest text-white">{request.user_name}</span>
                                  </div>
                                  <div className="flex gap-2 shrink-0">
                                    <button onClick={() => handleJoinRequest(request.user_id, true)} className="px-3 py-2 bg-yellow-500 text-black text-[9px] font-black uppercase">{t('coreUiApprove')}</button>
                                    <button onClick={() => handleJoinRequest(request.user_id, false)} className="px-3 py-2 border border-zinc-700 text-zinc-300 text-[9px] font-black uppercase">{t('coreUiDecline')}</button>
                                  </div>
                                </div>
                              ))}
                           </div>
                        )}
                     </div>
                  </>
               )}
            </div>
          </div>
        </div>
      )}

      {showShareModal && roomAdminData && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div className="absolute inset-0 bg-black/80 backdrop-blur-sm" onClick={() => setShowShareModal(false)} />
          <div className="relative w-full max-w-sm bg-black border-2 border-zinc-600 shadow-[8px_8px_0px_rgba(var(--highlight-rgb), 0.1)] flex flex-col z-10 p-6 text-center">
            <h3 className="text-sm font-black text-white uppercase tracking-widest mb-2">{t('coreUiInviteFriends')}</h3>
            <p className="text-[10px] text-zinc-500 uppercase tracking-widest mb-6">{t('coreUiShareRoomInvite')}</p>
            
            <div className="bg-zinc-950 p-4 border-2 border-zinc-800 mb-6">
              <span className="text-2xl font-black text-white tracking-widest">{roomAdminData.roomCode || selectedRoom.roomCode || 'ROOM-CODE'}</span>
            </div>

            <button onClick={copyInviteLink} className="w-full py-3 bg-white text-black font-black uppercase tracking-widest text-[10px] border-2 border-white hover:bg-zinc-200 flex items-center justify-center gap-2">
              <Copy className="w-4 h-4" /> Copy Invite Link
            </button>
          </div>
        </div>
      )}

      {incomingCallData && !isInPrivateCall && (
        <div className="absolute inset-0 z-[100] flex items-center justify-center p-6 bg-black/80 backdrop-blur-sm">
          <div className="w-full max-w-md p-6 bg-black border-2 border-white shadow-[8px_8px_0px_rgba(var(--highlight-rgb), 1)]">
            <div className="flex items-center gap-4">
              <div className="w-14 h-14 border-2 border-white flex items-center justify-center text-xl font-black text-white bg-zinc-900">
                {(incomingCallData.fromName || 'C').charAt(0).toUpperCase()}
              </div>
              <div className="flex-1">
                <div className="text-sm font-black uppercase tracking-widest text-white">{t('coreUiIncomingCall', { type: t(incomingCallData.mode === 'video' ? 'video' : 'audio') })}</div>
                <div className="text-xs font-bold text-zinc-400 uppercase tracking-widest">{incomingCallData.fromName}</div>
              </div>
              <div className="flex items-center gap-2">
                <button onClick={() => rejectPrivateCall()} className="px-4 py-2 border-2 border-red-500 text-red-500 font-black text-[10px] uppercase hover:bg-red-500 hover:text-black">{t('coreUiDecline')}</button>
                <button onClick={() => acceptPrivateCall()} disabled={isAcceptingPrivateCall} className="px-4 py-2 border-2 border-green-500 bg-green-500 text-black font-black text-[10px] uppercase hover:bg-black hover:text-green-500 disabled:cursor-not-allowed disabled:opacity-50">{isAcceptingPrivateCall ? t('connecting') : t('coreUiAnswer')}</button>
              </div>
            </div>
          </div>
        </div>
      )}

      {isInPrivateCall && privateCallToken && (
        <div className="absolute inset-0 z-[90] flex flex-col bg-zinc-950">
          <LiveKitRoom
            serverUrl={LIVEKIT_URL}
            token={privateCallToken}
            connect={true}
            audio={true}
            video={privateCallMode === 'video'}
            options={LIVEKIT_ROOM_OPTIONS}
            connectOptions={LIVEKIT_CONNECT_OPTIONS}
            onConnected={handlePrivateCallConnected}
            onError={(error) => {
              console.error('LiveKit private room call failed:', error);
              toast.error(error.message || t('privateCallJoinFailed'));
              endPrivateCall();
            }}
            className="flex-1 flex flex-col"
          >
            <RoomAudioRenderer />
            <PrivateCallStage mode={privateCallMode} peerName={privateCallPeerName} />
            <div className="p-8 pb-12 flex items-center justify-center gap-6 bg-black border-t-2 border-zinc-800">
              <TrackToggle source={Track.Source.Microphone} className="w-14 h-14 rounded-full flex items-center justify-center border-2 border-white text-white" />
              {privateCallMode === 'video' && <TrackToggle source={Track.Source.Camera} className="w-14 h-14 rounded-full flex items-center justify-center border-2 border-white text-white" />}
              <button onClick={endPrivateCall} className="px-6 py-4 border-2 border-red-500 bg-red-500 text-black font-black uppercase text-[10px] flex items-center gap-2">
                <PhoneOff className="w-5 h-5" /> End Call
              </button>
            </div>
          </LiveKitRoom>
        </div>
      )}

      {showSidebar && (
        <div className="fixed inset-0 bg-black/80 backdrop-blur-sm z-30 lg:hidden" onClick={() => setShowSidebar(false)} />
      )}

      <aside className={`fixed inset-y-0 right-0 z-40 flex w-[min(85vw,22rem)] flex-col border-l-2 border-zinc-800 bg-black transform transition-transform duration-300 ease-in-out lg:relative lg:inset-auto lg:translate-x-0 lg:z-10 lg:w-[clamp(14rem,22vw,20rem)] lg:shrink-0 ${showSidebar ? 'translate-x-0' : 'translate-x-full'}`}>
        <div className="p-4 border-b-2 border-zinc-800 flex items-center justify-between shrink-0 bg-zinc-950">
          <div>
            <h3 className="text-[10px] font-black text-white uppercase tracking-widest flex items-center gap-2">
              <Users className="w-4 h-4 text-zinc-400" /> People
            </h3>
            <p className="mt-1 pl-6 text-[9px] font-bold uppercase tracking-widest text-zinc-500">{onlineCount} online in this room</p>
          </div>
          <button onClick={() => setShowSidebar(false)} aria-label={t('close')} className="max-md:min-h-11 max-md:min-w-11 lg:hidden text-zinc-500 hover:text-white p-1">
            <X className="w-5 h-5" />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto custom-scrollbar p-4 space-y-6">
          {!canViewFullProfiles && (
            <div className="p-3 border-2 border-yellow-500/30 bg-yellow-500/5 mb-4 flex items-start gap-3">
              <Lock className="w-4 h-4 text-yellow-500 shrink-0 mt-0.5" />
              <p className="text-[9px] font-bold uppercase tracking-widest text-zinc-400 leading-relaxed">
                Profile details are hidden. Upgrade to Premium to see full participant info.
              </p>
            </div>
          )}

          <div>
            <h4 className="text-[9px] font-black text-zinc-600 uppercase tracking-widest mb-3">{t('coreUiOnlineNow')}</h4>
            {isLoadingParticipants && (
              <div className="mb-3 flex items-center gap-2 text-zinc-600">
                <Loader2 className="w-3.5 h-3.5 animate-spin" />
                <span className="text-[9px] font-bold uppercase tracking-widest">{t('coreUiSyncingParticipants')}</span>
              </div>
            )}
            <div className="space-y-2">
              {participantsForSidebar.filter(p => (p.status || '').toLowerCase() === 'online').map(user => (
                <button 
                  key={user.id}
                  onClick={() => setSelectedProfile(user)}
                  className="w-full flex items-center gap-3 p-2 bg-black border-2 border-transparent hover:border-zinc-800 hover:bg-zinc-950 transition-colors text-left group relative overflow-hidden"
                >
                  <div className="relative shrink-0">
                    <img src={user.avatar} alt={t('coreUiAvatar')} className={`w-10 h-10 object-cover border-2 transition-colors ${canViewFullProfiles ? 'grayscale border-zinc-800 group-hover:border-zinc-600' : 'blur-[3px] border-zinc-900 opacity-50'}`} />
                    <span className="absolute -bottom-1 -right-1 w-2.5 h-2.5 bg-green-500 border border-black"></span>
                  </div>
                  <div className="flex-1 min-w-0">
                    <h5 className="text-[10px] font-black text-zinc-400 group-hover:text-white uppercase tracking-widest truncate transition-colors">
                      {maskName(user.name)}
                    </h5>
                    {getRoomRoleLabel(user.role) && (
                      <span className={`mt-1 inline-block border px-1.5 py-0.5 text-[7px] font-black tracking-widest ${
                        user.role === 'creator' ? 'border-yellow-500/50 text-yellow-400' : 'border-sky-500/40 text-sky-300'
                      }`}>
                        {getRoomRoleLabel(user.role)}
                      </span>
                    )}
                  </div>
                  {!canViewFullProfiles && (
                    <div className="absolute right-3 top-1/2 -translate-y-1/2 opacity-0 group-hover:opacity-100 transition-opacity">
                      <Lock className="w-3 h-3 text-zinc-600" />
                    </div>
                  )}
                </button>
              ))}
            </div>
          </div>
        </div>
      </aside>

      {selectedProfile && (
        <div className="fixed inset-0 z-50 flex items-end md:items-center justify-end">
          <div className="absolute inset-0 bg-black/80 backdrop-blur-sm" onClick={() => setSelectedProfile(null)} />
          
          <div className="relative flex h-[85dvh] w-full flex-col border-t-2 border-zinc-800 bg-black shadow-[8px_8px_0px_rgba(var(--highlight-rgb), 0.1)] animate-in slide-in-from-bottom-full duration-300 md:h-full md:w-[clamp(22rem,36vw,30rem)] md:border-l-2 md:border-t-0 md:slide-in-from-right-full">
            
            <div className="relative aspect-[2/1] max-h-[35dvh] shrink-0 overflow-hidden border-b-2 border-zinc-800 bg-zinc-950">
              <img src={selectedProfile.avatar} alt={t('coreUiCoverPhoto')} className={`w-full h-full object-cover opacity-60 transition-all ${canViewFullProfiles ? 'grayscale' : 'blur-xl scale-110'}`} />
              
              <button onClick={() => setSelectedProfile(null)} className="absolute top-4 right-4 p-2 bg-black border-2 border-zinc-800 hover:bg-zinc-900 text-white transition-colors z-10">
                <X className="w-4 h-4" />
              </button>
              
              <div className="absolute bottom-4 left-6 bg-black/80 p-2 border-2 border-zinc-800">
                <h2 className="text-lg font-black text-white uppercase tracking-widest">{maskName(selectedProfile.name)}, {canViewFullProfiles ? selectedProfile.age || '24' : '??'}</h2>
                <div className="flex items-center gap-1.5 text-[9px] font-black text-zinc-400 uppercase tracking-widest mt-1">
                  <MapPin className="w-3 h-3 text-zinc-500" /> {canViewFullProfiles ? selectedProfile.location || t('coreUiUnknown') : t('coreUiLocationHidden')}
                </div>
              </div>
            </div>

            <div className="flex-1 overflow-y-auto custom-scrollbar p-6 space-y-6">
              {!canViewFullProfiles ? (
                <div className="flex flex-col items-center justify-center p-8 bg-zinc-950 border-2 border-dashed border-zinc-800 text-center h-full">
                  <Lock className="w-12 h-12 text-zinc-700 mb-4" />
                  <h3 className="text-[10px] font-black text-white uppercase tracking-widest mb-2">{t('coreUiPremiumContent')}</h3>
                  <p className="text-[9px] font-bold text-zinc-500 uppercase tracking-widest leading-relaxed mb-6">
                    Detailed profiles, bios, and match percentages are hidden for basic users.
                  </p>
                  <button className="px-6 py-3 bg-white text-black border-2 border-white text-[10px] font-black uppercase tracking-widest hover:bg-zinc-200 transition-colors w-full">
                    Upgrade to Unlock
                  </button>
                </div>
              ) : (
                <>
                  <div className="flex items-center gap-3 p-3 bg-black border-2 border-green-500 text-green-500">
                    <Star className="w-4 h-4" />
                    <p className="text-[10px] font-black uppercase tracking-widest">YOU ARE A {selectedProfile.matchPct || 85}% MATCH.</p>
                  </div>
                  <div className="bg-zinc-950 p-4 border-2 border-zinc-800">
                    <h3 className="text-[9px] font-black text-zinc-600 uppercase tracking-widest mb-3">{t('coreUiAbout')}</h3>
                    <p className="text-[10px] font-bold text-zinc-300 uppercase tracking-widest leading-relaxed">{selectedProfile.bio || 'No bio provided.'}</p>
                  </div>
                  <div className="pt-4 space-y-3">
                    <button onClick={() => { toast.success(t('inviteSent', { name: selectedProfile.name })); setSelectedProfile(null); }} className="w-full py-3 bg-white hover:bg-zinc-200 text-black text-[10px] font-black uppercase tracking-widest border-2 border-white transition-colors flex items-center justify-center gap-2">
                      <Heart className="w-4 h-4" /> INVITE TO PRIVATE CHAT
                    </button>
                    
                    {/* MODERATION TOOLS FOR ROOM ADMINS ONLY */}
                    {canModerateRoom && selectedProfile.id !== currentUser.id && (
                       <div className="flex gap-2 w-full pt-4 border-t-2 border-zinc-800">
                        {!['creator', 'admin', 'moderator'].includes(selectedProfile.role) && (
                          <button onClick={() => handleMuteMember(selectedProfile, !selectedProfile.is_muted)} className="flex-1 py-3 bg-black text-blue-400 hover:bg-zinc-900 border-2 border-transparent hover:border-blue-900 text-[10px] font-black uppercase tracking-widest transition-colors">
                            {t(selectedProfile.is_muted ? 'coreUiUnmute' : 'coreUiMute')}
                          </button>
                        )}
                        {roomAdminData?.userRole === 'creator' && !['creator', 'admin'].includes(selectedProfile.role) && (
                          <button onClick={() => handleSetMemberRole(selectedProfile, selectedProfile.role === 'moderator' ? 'member' : 'moderator')} className="flex-1 py-3 bg-black text-sky-300 hover:bg-zinc-900 border-2 border-transparent hover:border-sky-900 text-[10px] font-black uppercase tracking-widest transition-colors">
                            {t(selectedProfile.role === 'moderator' ? 'coreUiRemoveModerator' : 'coreUiMakeModerator')}
                          </button>
                        )}
                        {roomAdminData?.userRole === 'creator' && selectedProfile.role !== 'creator' && (
                          <button onClick={() => handleSetMemberRole(selectedProfile, selectedProfile.role === 'admin' ? 'member' : 'admin')} className="flex-1 py-3 bg-black text-white hover:bg-zinc-900 border-2 border-transparent hover:border-zinc-600 text-[10px] font-black uppercase tracking-widest transition-colors">
                            {t(selectedProfile.role === 'admin' ? 'coreUiRemoveAdmin' : 'coreUiMakeAdmin')}
                          </button>
                        )}
                        <button onClick={() => handleModerateUser(selectedProfile.id, false)} className="flex-1 py-3 bg-black text-yellow-500 hover:bg-zinc-900 border-2 border-transparent hover:border-yellow-900 text-[10px] font-black uppercase tracking-widest transition-colors flex items-center justify-center">
                            Kick User
                         </button>
                         <button onClick={() => handleModerateUser(selectedProfile.id, true)} className="flex-1 py-3 bg-black text-red-500 hover:bg-zinc-900 border-2 border-transparent hover:border-red-900 text-[10px] font-black uppercase tracking-widest transition-colors flex items-center justify-center">
                            Ban User
                         </button>
                       </div>
                    )}
                    
                    {!canModerateRoom && (
                       <button onClick={() => { toast(t('coreUiRecordReported')); setSelectedProfile(null); }} className="w-full py-3 bg-black text-red-500 hover:bg-zinc-900 border-2 border-transparent hover:border-red-900 text-[10px] font-black uppercase tracking-widest transition-colors flex items-center justify-center gap-2">
                         <ShieldAlert className="w-4 h-4" /> REPORT USER
                       </button>
                    )}
                  </div>
                </>
              )}
            </div>
          </div>
        </div>
      )}

      {/* REAL MEDIA VAULT MODAL */}
      {showMediaVault && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div className="absolute inset-0 bg-black/80 backdrop-blur-sm" onClick={() => setShowMediaVault(false)} />
          
          <div className="relative flex h-[80dvh] min-h-0 w-full max-w-2xl flex-col border-2 border-zinc-600 bg-black shadow-[8px_8px_0px_rgba(var(--highlight-rgb), 0.1)] animate-in zoom-in-95 duration-200">
            <div className="p-4 border-b-2 border-zinc-800 bg-zinc-950 flex justify-between items-center shrink-0">
              <h2 className="text-sm font-black text-white uppercase tracking-widest flex items-center gap-2">
                <ImageIcon className="w-4 h-4 text-zinc-400" /> YOUR MEDIA VAULT
              </h2>
              <button onClick={() => setShowMediaVault(false)} className="p-1 text-zinc-500 hover:text-white border-2 border-transparent hover:border-zinc-700 hover:bg-zinc-900 transition-colors">
                <X className="w-5 h-5" />
              </button>
            </div>

            <div className="flex-1 overflow-y-auto custom-scrollbar p-6">
              <p className="text-[10px] font-bold text-zinc-500 uppercase tracking-widest mb-6">{t('coreUiSelectImageToAttach')}</p>
              
              <div className="grid grid-cols-2 md:grid-cols-3 gap-4">
                <input 
                  type="file" 
                  accept="image/*" 
                  ref={fileInputRef} 
                  className="hidden" 
                  onChange={handleUploadMedia} 
                />
                <button 
                  onClick={() => fileInputRef.current?.click()}
                  className="aspect-square bg-zinc-950 border-2 border-dashed border-zinc-700 flex flex-col items-center justify-center gap-2 hover:bg-zinc-900 hover:border-zinc-500 transition-colors text-zinc-500 hover:text-white group"
                >
                  <Upload className="w-8 h-8 group-hover:scale-110 transition-transform" />
                  <span className="text-[9px] font-black uppercase tracking-widest">{t('coreUiUploadNew')}</span>
                </button>

                {isLoadingVault ? (
                  <div className="col-span-full flex items-center justify-center py-10">
                    <Loader2 className="w-6 h-6 animate-spin text-zinc-500" />
                  </div>
                ) : vaultImages.map((mediaObj) => (
                  <button 
                    key={mediaObj.id}
                    onClick={() => { setAttachedMedia(mediaObj.url); setAttachedMediaType(mediaObj.type || 'image/jpeg'); setShowMediaVault(false); }}
                    className="aspect-square bg-zinc-950 border-2 border-zinc-800 hover:border-white transition-all overflow-hidden group relative"
                  >
                    <img src={mediaObj.url} alt={t('coreUiMediaVaultItem')} className="w-full h-full object-cover group-hover:scale-105 transition-transform" />
                    <div className="absolute inset-0 bg-black/50 opacity-0 group-hover:opacity-100 transition-opacity flex items-center justify-center">
                      <span className="text-[10px] font-black text-white uppercase tracking-widest border-2 border-white px-3 py-1">{t('coreUiSelect')}</span>
                    </div>
                  </button>
                ))}
              </div>
            </div>
          </div>
        </div>
      )}

    </div>
  );
}