import React, { useState, useRef, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { 
  Lock, Heart, MessageSquare, Share2, MoreVertical,
  Play, Pause, Volume2, VolumeX, Maximize, ShieldAlert,
  Coins, Crown, Eye, AlertTriangle, CheckCircle2, DollarSign,
  Flag, UserPlus, Loader2, Send
} from 'lucide-react';
import { toast } from 'sonner';
import { useAppStore } from '../../store/useAppStore';
import { afterDarkService } from '../../api/afterdark.service';
import { useAppDialogs } from '../modals/useAppDialogs';
import { useI18n } from '../../i18n';
import AfterDarkAvatar from './AfterDarkAvatar';

// ============================================================================
// INLINE COMPONENT: CUSTOM VIDEO PLAYER
// ============================================================================
const CustomVideoPlayer = ({ src, poster, isUnlocked, watermark, creatorName }) => {
  const { t } = useI18n();
  const videoRef = useRef(null);
  const [isPlaying, setIsPlaying] = useState(false);
  const [isMuted, setIsMuted] = useState(true);
  const [progress, setProgress] = useState(0);

  useEffect(() => {
    const video = videoRef.current;
    if (!video) return undefined;
    if (!isUnlocked || !src) {
      video.pause();
      setIsPlaying(false);
      return undefined;
    }

    video.muted = true;
    video.play()
      .then(() => setIsPlaying(true))
      .catch(() => setIsPlaying(false));
    return () => video.pause();
  }, [isUnlocked, src]);

  const togglePlay = (e) => {
    e.stopPropagation();
    if (!isUnlocked || !videoRef.current) return;
    
    if (videoRef.current.paused) {
      videoRef.current.play();
      setIsPlaying(true);
    } else {
      videoRef.current.pause();
      setIsPlaying(false);
    }
  };

  const handleTimeUpdate = () => {
    if (!videoRef.current) return;
    const p = (videoRef.current.currentTime / videoRef.current.duration) * 100;
    setProgress(p || 0);
  };

  const handleSeek = (e) => {
    e.stopPropagation();
    if (!isUnlocked || !videoRef.current) return;
    const rect = e.currentTarget.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const clickedValue = (x / rect.width) * 100;
    videoRef.current.currentTime = (clickedValue / 100) * videoRef.current.duration;
  };

  return (
    <div className="relative h-full w-full bg-black group overflow-hidden border-b-2 border-zinc-900">
      <video
        ref={videoRef}
        src={src}
        poster={poster}
        draggable={false}
        onContextMenu={event => event.preventDefault()}
        onDragStart={event => event.preventDefault()}
        onTimeUpdate={handleTimeUpdate}
        onEnded={() => setIsPlaying(false)}
        preload="metadata"
        className={`h-full w-full object-contain transition-all duration-700 ease-out ${
          !isUnlocked ? 'filter blur-[40px] scale-125 pointer-events-none brightness-50' : ''
        }`}
        loop
        playsInline
        muted={isMuted}
      />

      {isUnlocked && watermark && (
        <div className="absolute top-4 left-4 opacity-30 pointer-events-none select-none flex items-center gap-2">
          <ShieldAlert className="w-4 h-4 text-white" />
          <span className="text-[10px] font-black text-white uppercase tracking-widest drop-shadow-md">
            @{creatorName} PROTECTED
          </span>
        </div>
      )}

      {isUnlocked && (
        <div className="absolute inset-0 bg-gradient-to-t from-black/90 via-transparent to-transparent opacity-0 group-hover:opacity-100 transition-opacity duration-200 flex flex-col justify-end p-4">
          <div className="flex items-center justify-between mb-3">
            <button 
              onClick={togglePlay} 
              aria-label={t(isPlaying ? 'afterDarkUiPause' : 'afterDarkUiPlay')}
              className="text-white hover:text-yellow-400 transition-colors"
            >
              {isPlaying ? <Pause className="w-6 h-6 fill-current" /> : <Play className="w-6 h-6 fill-current" />}
            </button>
            <div className="flex items-center gap-4">
              <button 
                onClick={(e) => { e.stopPropagation(); setIsMuted(!isMuted); }} 
                aria-label={t(isMuted ? 'afterDarkUiUnmute' : 'afterDarkUiMute')}
                className="text-white hover:text-yellow-400 transition-colors"
              >
                {isMuted ? <VolumeX className="w-5 h-5" /> : <Volume2 className="w-5 h-5" />}
              </button>
              <button 
                onClick={(e) => { e.stopPropagation(); videoRef.current?.requestFullscreen(); }} 
                aria-label={t('afterDarkUiFullscreen')}
                className="text-white hover:text-yellow-400 transition-colors"
              >
                <Maximize className="w-5 h-5" />
              </button>
            </div>
          </div>
          {/* Progress Bar */}
          <div onClick={handleSeek} className="w-full h-2 bg-zinc-800 cursor-pointer relative border border-zinc-700">
            <div 
              className="absolute inset-y-0 left-0 bg-yellow-500 transition-all duration-75 ease-linear" 
              style={{ width: `${progress}%` }} 
            />
          </div>
        </div>
      )}
    </div>
  );
};


// ============================================================================
// MAIN COMPONENT: LOCKED POST CARD
// ============================================================================
const COMMENTS_PAGE_SIZE = 20;

export default function LockedPostCard({ post, onTriggerMpesa, onRequireSubscribe, onMessageCreator, onOpenCreator, onOpenPost }) {
  const { t } = useI18n();
  const navigate = useNavigate();
  const { confirm } = useAppDialogs();
  const currentUser = useAppStore(state => state.user);
  
  // Destructure with robust defaults (replaces the old `const p = {}` object)
  const {
    id,
    creator = { name: t('afterDarkUiAfterDarkMember'), avatar: '', isVerified: false },
    mediaUrl = '',
    mediaType = 'image',
    caption = 'Exclusive content.',
    pricingStrategy = 'ppv', // 'ppv', 'subscriber', 'free'
    price = 150,
    timestamp = 'Just now',
    watermark = true,
    isExplicit = true,
    tags = []
  } = post;
  const currentUserId = String(currentUser?.id || currentUser?.userId || currentUser?.user_id || '');
  const creatorUserId = String(
    post.creator_id || post.creatorId || creator.standardProfileId || creator.user_id || creator.userId || creator.id || ''
  );
  const isOwner = Boolean(currentUserId && creatorUserId === currentUserId);

  // Post States
  const [isUnlocked, setIsUnlocked] = useState(post.isUnlocked || isOwner || pricingStrategy === 'free');
  const [isLiked, setIsLiked] = useState(post.isLiked || false);
  const [likesCount, setLikesCount] = useState(post.likesCount || 0);
  const [isLikePending, setIsLikePending] = useState(false);
  const [commentsCount, setCommentsCount] = useState(post.commentsCount ?? post.comment_count ?? post.comments?.length ?? 0);
  
  // Interactive UI States
  const [showComments, setShowComments] = useState(false);
  const [showMenu, setShowMenu] = useState(false);
  const [explicitAcknowledged, setExplicitAcknowledged] = useState(false);
  const [isFollowing, setIsFollowing] = useState(Boolean(post.isFollowing ?? post.is_following));
  const [isFollowPending, setIsFollowPending] = useState(false);

  // Comments State
  const [comments, setComments] = useState(Array.isArray(post.comments) ? post.comments : []);
  const [commentInput, setCommentInput] = useState('');
  const [isSubmittingComment, setIsSubmittingComment] = useState(false);
  const [commentsOffset, setCommentsOffset] = useState(0);
  const [hasMoreComments, setHasMoreComments] = useState(false);
  const [isLoadingComments, setIsLoadingComments] = useState(false);

  useEffect(() => {
    setIsUnlocked(post.isUnlocked || isOwner || pricingStrategy === 'free');
  }, [post.isUnlocked, isOwner, pricingStrategy]);

  useEffect(() => {
    setIsLiked(Boolean(post.isLiked ?? post.is_liked));
    setLikesCount(Number(post.likesCount ?? post.like_count ?? 0));
    setCommentsCount(Number(post.commentsCount ?? post.comment_count ?? post.comments_count ?? post.comments?.length ?? 0));
    setIsFollowing(Boolean(post.isFollowing ?? post.is_following));
  }, [post.id, post.isLiked, post.is_liked, post.likesCount, post.like_count, post.commentsCount, post.comment_count, post.comments_count, post.comments, post.isFollowing, post.is_following]);

  const authorizedMediaUrl = isUnlocked ? mediaUrl : '';

  // ==========================================
  // HANDLERS
  // ==========================================
  const handleLike = async () => {
    if (isOwner || isLikePending) return;
    setIsLikePending(true);
    try {
      const result = await afterDarkService.toggleLike(id);
      const liked = Boolean(result?.liked);
      setIsLiked(liked);
      const currentLikeCount = Number(result?.like_count);
      if (Number.isFinite(currentLikeCount)) {
        setLikesCount(currentLikeCount);
      } else {
        setLikesCount(count => Math.max(0, count + (liked === isLiked ? 0 : liked ? 1 : -1)));
      }
    } catch (error) {
      toast.error(error?.response?.data?.error || (error instanceof Error ? error.message : t('afterDarkUiLikeUpdateFailed')));
    } finally {
      setIsLikePending(false);
    }
  };

  const handleUnlockClick = () => {
    if (isOwner) return;
    if (pricingStrategy === 'subscriber') {
      if (onRequireSubscribe) {
        onRequireSubscribe();
      } else {
        navigate(`/afterdark/cprofile/${encodeURIComponent(creator.id)}`, { state: { creator } });
      }
      return;
    }
    
    if (pricingStrategy === 'ppv') {
      if (onTriggerMpesa) onTriggerMpesa(post); // Pass full post obj
    }
  };

  const handleAddComment = async (e) => {
    e.preventDefault();
    if (isOwner || !commentInput.trim()) return;

    if (!isUnlocked && pricingStrategy !== 'free') {
      toast.error(t('afterDarkUiUnlockToComment'));
      return;
    }

    setIsSubmittingComment(true);
    try {
      const newComment = await afterDarkService.addComment(id, commentInput.trim());
      setComments(current => [newComment, ...current.filter(comment => comment?.id !== newComment?.id)]);
      setCommentsOffset(offset => offset + 1);
      setCommentsCount(count => count + 1);
      setCommentInput('');
    } catch (error) {
      toast.error(error?.response?.data?.error || (error instanceof Error ? error.message : t('afterDarkUiCommentPostFailed')));
    } finally {
      setIsSubmittingComment(false);
    }
  };

  const handleReport = async () => {
    if (isOwner) return;
    setShowMenu(false);
    if (!await confirm(t('afterDarkUiReportPostConfirm'), {
      title: t('afterDarkUiReportPost'),
      confirmLabel: t('afterDarkUiSubmitReport'),
      tone: 'danger',
    })) return;
    afterDarkService.submitReport({ target_type: 'post', target_id: id, reason: 'User report' })
      .then(() => toast.success(t('afterDarkUiReportSubmitted')))
      .catch(error => toast.error(error?.response?.data?.error || (error instanceof Error ? error.message : t('afterDarkUiReportSubmitFailed'))));
  };

  const loadComments = async (offset = 0, append = false) => {
    if (isLoadingComments) return;
    setIsLoadingComments(true);
    try {
      const result = await afterDarkService.getComments(id, { limit: COMMENTS_PAGE_SIZE, offset });
      const records = Array.isArray(result) ? result : result?.comments || result?.items || [];
      if (!Array.isArray(records)) throw new Error(t('afterDarkUiCommentsResponseInvalid'));
      setComments(current => {
        if (!append) return records;
        const existingIds = new Set(current.map(comment => comment?.id).filter(Boolean));
        return [...current, ...records.filter(comment => !comment?.id || !existingIds.has(comment.id))];
      });
      setCommentsOffset(offset + records.length);
      setHasMoreComments(records.length === COMMENTS_PAGE_SIZE);
      if (result?.total_count !== undefined || result?.total !== undefined) {
        setCommentsCount(Number(result.total_count ?? result.total));
      }
    } catch (error) {
      toast.error(error?.response?.data?.error || (error instanceof Error ? error.message : t('afterDarkUiCommentsLoadFailed')));
    } finally {
      setIsLoadingComments(false);
    }
  };

  const toggleComments = () => {
    const shouldOpen = !showComments;
    setShowComments(shouldOpen);
    if (!shouldOpen) return;
    setComments([]);
    setCommentsOffset(0);
    setHasMoreComments(false);
    loadComments(0);
  };

  const handleFollow = async () => {
    if (isOwner || isFollowPending) return;
    setIsFollowPending(true);
    try {
      const result = await afterDarkService.toggleFollow(creator.id);
      setIsFollowing(Boolean(result?.following ?? result?.is_following));
    } catch (error) {
      toast.error(error?.response?.data?.error || (error instanceof Error ? error.message : t('afterDarkUiFollowUpdateFailed')));
    } finally {
      setIsFollowPending(false);
    }
  };

  const copyPostLink = async () => {
    try {
      await navigator.clipboard.writeText(`${window.location.origin}/afterdark/cprofile/${encodeURIComponent(creator.id)}?post=${encodeURIComponent(id)}`);
      toast.success(t('afterDarkUiLinkCopied'));
      setShowMenu(false);
    } catch {
      toast.error(t('afterDarkUiCopyPostLinkFailed'));
    }
  };

  const openPost = () => {
    if (!isUnlocked) {
      handleUnlockClick();
      return;
    }
    if (onOpenPost) {
      onOpenPost(post);
      return;
    }
    navigate(`/afterdark/cprofile/${encodeURIComponent(creator.id)}?post=${encodeURIComponent(id)}`, {
      state: { creator },
    });
  };

  // ==========================================
  // RENDER HELPERS
  // ==========================================
  const NeedsExplicitAck = isExplicit
    && !explicitAcknowledged
    && !(isUnlocked && pricingStrategy !== 'free');
  const isBlurred = !isUnlocked || NeedsExplicitAck;

  return (
    <div id={id ? `afterdark-post-${id}` : undefined} className="relative flex w-full flex-col overflow-hidden border border-zinc-800 bg-black font-mono transition-colors duration-200 hover:border-zinc-600">
      
      {/* HEADER */}
      <div className="relative z-20 flex items-center justify-between border-b border-zinc-800 bg-zinc-950 p-4">
        <button type="button" onClick={() => onOpenCreator ? onOpenCreator(creator) : navigate(`/afterdark/cprofile/${encodeURIComponent(creator.id)}`, { state: { creator } })} className="flex items-center gap-3 cursor-pointer text-left group">
          <div className="relative">
            <AfterDarkAvatar
              src={creator.avatar || creator.avatar_url}
              name={creator.name}
              className="h-10 w-10 border-2 border-zinc-700 grayscale group-hover:grayscale-0 transition-all"
            />
            <div className="absolute -bottom-1 -right-1 w-3 h-3 bg-green-500 border-2 border-black rounded-full" />
          </div>
          <div>
            <h3 className="text-xs font-black text-white uppercase tracking-widest flex items-center gap-1.5 group-hover:text-yellow-500 transition-colors">
              {creator.name}
              {creator.isVerified && <CheckCircle2 className="w-3.5 h-3.5 text-yellow-500" />}
            </h3>
            <span className="text-[9px] font-bold text-zinc-500 uppercase tracking-widest">{timestamp}</span>
          </div>
        </button>

        <div className="flex items-center gap-2">
          {!isOwner && !isUnlocked && pricingStrategy === 'subscriber' && (
            <button onClick={handleFollow} disabled={isFollowPending} className="flex items-center gap-1.5 px-3 py-1.5 bg-zinc-900 border-2 border-zinc-700 text-[9px] font-black text-white uppercase tracking-widest hover:border-white transition-colors disabled:opacity-50">
              <UserPlus className="w-3 h-3" /> {t(isFollowing ? 'afterDarkUiFollowing' : 'afterDarkUiFollow')}
            </button>
          )}
          
          <div className="relative">
            <button onClick={() => setShowMenu(!showMenu)} aria-label={t('afterDarkUiMoreOptions')} className="p-2 text-zinc-500 hover:text-white transition-colors">
              <MoreVertical className="w-5 h-5" />
            </button>
            
            {showMenu && (
              <>
                {/* Click-away backdrop */}
                <div className="fixed inset-0 z-10" onClick={() => setShowMenu(false)} />
                {/* Menu Dropdown */}
                <div className="absolute right-0 top-full z-20 mt-2 flex w-[clamp(12rem,24vw,16rem)] flex-col border-2 border-zinc-700 bg-black shadow-[4px_4px_0px_rgba(var(--highlight-rgb), 0.1)] animate-in fade-in zoom-in-95 duration-100">
                  {!isOwner && !isUnlocked && (
                    <button onClick={handleUnlockClick} className="px-4 py-3 text-left text-[10px] font-black text-white uppercase tracking-widest hover:bg-zinc-900 flex items-center gap-2 transition-colors">
                      <UserPlus className="w-4 h-4" /> Subscribe
                    </button>
                  )}
                  <button onClick={copyPostLink} className="px-4 py-3 text-left text-[10px] font-black text-white uppercase tracking-widest hover:bg-zinc-900 flex items-center gap-2 transition-colors">
                    <Share2 className="w-4 h-4" /> Copy Link
                  </button>
                  {!isOwner && (
                    <button onClick={handleReport} className="px-4 py-3 text-left text-[10px] font-black text-red-500 uppercase tracking-widest hover:bg-zinc-900 border-t-2 border-zinc-800 flex items-center gap-2 transition-colors">
                      <Flag className="w-4 h-4" /> Report
                    </button>
                  )}
                </div>
              </>
            )}
          </div>
        </div>
      </div>

      {/* MEDIA CONTAINER */}
      <div className={`relative w-full ${mediaType === 'video' ? 'aspect-video' : 'aspect-[4/5] md:aspect-square xl:aspect-[4/3]'} bg-black overflow-hidden flex items-center justify-center`}>
        
        {/* Render Actual Media */}
        {mediaType === 'video' ? (
          authorizedMediaUrl ? (
            <CustomVideoPlayer
              src={authorizedMediaUrl}
              isUnlocked={!isBlurred}
              watermark={watermark}
              creatorName={creator.name}
            />
          ) : (
            <div className="flex aspect-video w-full items-center justify-center border-b-2 border-zinc-900 bg-zinc-950 text-[10px] font-bold uppercase tracking-widest text-zinc-600">
              Media preview unavailable
            </div>
          )
        ) : (
          <div className="w-full h-full relative group border-b-2 border-zinc-900">
            {authorizedMediaUrl ? (
              <img
                src={authorizedMediaUrl}
                alt={caption}
                loading="lazy"
                decoding="async"
                draggable={false}
                onContextMenu={event => event.preventDefault()}
                onDragStart={event => event.preventDefault()}
                className={`w-full h-full object-contain transition-all duration-700 ease-out ${
                  isBlurred ? 'filter blur-[40px] scale-125 brightness-50 pointer-events-none' : ''
                }`}
              />
            ) : (
              <div className="flex h-full w-full items-center justify-center bg-zinc-950 text-[10px] font-bold uppercase tracking-widest text-zinc-600">
                Media preview unavailable
              </div>
            )}
            {!isBlurred && watermark && (
              <div className="absolute bottom-4 right-4 opacity-40 pointer-events-none select-none">
                <span className="text-[10px] font-black text-white uppercase tracking-widest drop-shadow-[0_2px_2px_rgba(var(--shadow-rgb), 0.8)] bg-black/30 px-2 py-1 border border-white/20">
                  @{creator.name} PROTECTED
                </span>
              </div>
            )}
          </div>
        )}

        {/* OVERLAYS (Locks & Warnings) */}
        {isBlurred && (
          <div className="absolute inset-0 flex flex-col items-center justify-center p-4 text-center z-10">
            
            {NeedsExplicitAck && isUnlocked ? (
              // Explicit Content Warning for unlocked/free posts
              <div className="bg-black/90 p-6 border-2 border-zinc-700 max-w-sm w-full animate-in fade-in zoom-in duration-300 flex flex-col items-center">
                <AlertTriangle className="w-12 h-12 text-yellow-500 mb-4" />
                <h3 className="text-sm font-black text-white uppercase tracking-widest mb-2">{t('afterDarkUiExplicitContent')}</h3>
                <p className="text-[10px] font-bold text-zinc-400 uppercase tracking-widest mb-6 leading-relaxed">
                  This media contains mature themes. Viewer discretion is advised.
                </p>
                <button 
                  onClick={() => setExplicitAcknowledged(true)}
                  className="w-full py-3 bg-white text-black font-black uppercase text-xs tracking-widest border-2 border-white hover:bg-zinc-200 transition-colors shadow-[4px_4px_0px_rgba(var(--highlight-rgb), 0.2)]"
                >
                  <Eye className="w-4 h-4 inline mr-2" /> REVEAL MEDIA
                </button>
              </div>
            ) : (
              <div className="flex items-center gap-3 border-2 border-zinc-700 bg-black/90 p-3 shadow-lg">
                <span className={`flex h-10 w-10 items-center justify-center border-2 ${
                  pricingStrategy === 'subscriber' ? 'border-green-500 text-green-500' : 'border-yellow-500 text-yellow-500'
                }`}>
                  {pricingStrategy === 'subscriber' ? <Crown className="h-5 w-5" /> : <Lock className="h-5 w-5" />}
                </span>
                {!isOwner && (
                  <button
                    type="button"
                    onClick={handleUnlockClick}
                    aria-label={pricingStrategy === 'ppv'
                      ? t('afterDarkUiUnlockKes', { amount: price })
                      : t('afterDarkUiSubscribeVip')}
                    className="flex h-10 w-10 items-center justify-center border-2 border-zinc-600 text-white transition-colors hover:border-white"
                  >
                    {pricingStrategy === 'ppv' ? <DollarSign className="h-4 w-4" /> : <UserPlus className="h-4 w-4" />}
                  </button>
                )}
                <button
                  type="button"
                  onClick={event => {
                    event.stopPropagation();
                    openPost();
                  }}
                  aria-label={t('afterDarkUiInspect')}
                  title={t('afterDarkUiInspect')}
                  className="flex h-10 w-10 items-center justify-center border-2 border-zinc-600 text-white transition-colors hover:border-white"
                >
                  <Eye className="h-4 w-4" />
                </button>
              </div>
            )}
          </div>
        )}
      </div>

      {/* CAPTION & TAGS */}
      <div className="p-4 bg-black">
        <p className="text-[11px] font-bold text-white leading-relaxed tracking-wider mb-3">
          <span className="font-black uppercase text-zinc-400 mr-2">{creator.name}</span>
          {isUnlocked ? caption : (
            <span className="text-zinc-600 italic">{t('afterDarkUiCaptionHiddenUnlock')}</span>
          )}
        </p>
        
        {isUnlocked && tags && tags.length > 0 && (
          <div className="flex flex-wrap gap-2 mt-2">
            {tags.map(tag => (
              <span key={tag} className="text-[9px] font-black text-black bg-yellow-500 px-2 py-0.5 uppercase tracking-widest hover:bg-white transition-colors cursor-pointer">
                #{tag}
              </span>
            ))}
          </div>
        )}
      </div>

      {/* ACTION BAR */}
      <div className="px-4 py-3 border-t-2 border-zinc-900 bg-zinc-950 flex items-center justify-between shrink-0">
        <div className="flex items-center gap-6">
          <button 
            onClick={handleLike}
            disabled={isOwner || isLikePending}
            aria-label={t(isLiked ? 'afterDarkUiUnlike' : 'afterDarkUiLike')}
            className={`flex items-center gap-2 transition-colors disabled:opacity-50 ${isLiked ? 'text-red-500' : 'text-zinc-400 hover:text-white'}`}
          >
            <Heart className={`w-5 h-5 ${isLiked ? 'fill-current' : ''}`} />
            <span className="text-[10px] font-black uppercase">{likesCount}</span>
          </button>
          
          <button 
            onClick={toggleComments}
            aria-label={t('afterDarkUiToggleComments')}
            className={`flex items-center gap-2 transition-colors ${showComments ? 'text-white' : 'text-zinc-400 hover:text-white'}`}
          >
            <MessageSquare className="w-5 h-5" />
            <span className="text-[10px] font-black uppercase">{commentsCount}</span>
          </button>
          
          <button onClick={copyPostLink} aria-label={t('afterDarkUiCopyPostLink')} className="flex items-center gap-2 text-zinc-400 hover:text-white transition-colors">
            <Share2 className="w-5 h-5" />
          </button>
        </div>

        <div className="flex gap-2">
          {!isOwner && <button
            onClick={() => navigate(`/afterdark/cprofile/${encodeURIComponent(creator.id)}`, { state: { creator, openTip: true } })}
            className="hidden sm:flex items-center gap-1.5 px-3 py-1.5 bg-yellow-500/10 border-2 border-yellow-500/50 text-yellow-500 hover:bg-yellow-500 hover:text-black transition-colors"
          >
            <Coins className="w-4 h-4" />
            <span className="text-[9px] font-black uppercase tracking-widest">{t('afterDarkUiSendTip')}</span>
          </button>}
          {!isOwner && <button
            type="button"
            onClick={() => onMessageCreator?.(creator)}
            className="flex items-center gap-1.5 border-2 border-zinc-700 bg-black px-3 py-1.5 text-zinc-300 transition-colors hover:border-white hover:text-white"
            aria-label={t('afterDarkUiOpenPaidChatWith', { name: creator.name })}
          >
            <MessageSquare className="h-4 w-4" />
            <span className="text-[9px] font-black uppercase tracking-widest">{t('afterDarkUiPaidChat')}</span>
          </button>}
        </div>
      </div>

      {/* COMMENTS SECTION (EXPANDABLE) */}
      {showComments && (
        <div className="border-t-2 border-zinc-900 bg-black animate-in slide-in-from-top-2 duration-200">
          
          {/* Add Comment Input */}
          {!isOwner && <div className="p-4 border-b-2 border-zinc-900 bg-zinc-950 flex gap-3">
            <AfterDarkAvatar
              src={currentUser?.avatar || currentUser?.avatar_url}
              name={currentUser?.name || currentUser?.username || t('afterDarkUiYou')}
              className="h-8 w-8 border-2 border-zinc-700 grayscale"
            />
            <form onSubmit={handleAddComment} className="flex-1 flex gap-2">
              <input 
                type="text" 
                value={commentInput}
                onChange={(e) => setCommentInput(e.target.value)}
                placeholder={t(isUnlocked || pricingStrategy === 'free' ? 'afterDarkUiAddComment' : 'afterDarkUiUnlockToComment')}
                disabled={!isUnlocked && pricingStrategy !== 'free'}
                className="flex-1 bg-black border-2 border-zinc-800 text-white text-[10px] font-bold px-3 outline-none focus:border-zinc-500 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
              />
              <button 
                type="submit"
                aria-label={t('afterDarkUiPostComment')}
                disabled={isSubmittingComment || (!isUnlocked && pricingStrategy !== 'free') || !commentInput.trim()}
                className="px-4 bg-white text-black border-2 border-white font-black hover:bg-zinc-200 disabled:opacity-50 disabled:hover:bg-white transition-colors flex items-center justify-center"
              >
                {isSubmittingComment ? <Loader2 className="w-4 h-4 animate-spin" /> : <Send className="w-4 h-4" />}
              </button>
            </form>
          </div>}

          {/* Comment List */}
          <div className="max-h-[min(60dvh,36rem)] overflow-y-auto p-4 space-y-4 custom-scrollbar">
            {isLoadingComments && comments.length === 0 ? (
              <div role="status" className="flex justify-center py-4">
                <Loader2 className="h-5 w-5 animate-spin text-zinc-400" />
              </div>
            ) : comments.length === 0 ? (
              <p className="text-[9px] font-black text-zinc-600 uppercase tracking-widest text-center py-4">{t('afterDarkUiNoCommentsBeFirst')}</p>
            ) : (
              comments.filter(Boolean).map((comment, index) => {
                const user = comment.user && typeof comment.user === 'object' ? comment.user : {};
                const isCurrentUser = Boolean(comment.user_id && currentUser?.id
                  && String(comment.user_id) === String(currentUser.id));
                const userName = user.name || user.display_name || user.username
                  || comment.user_name || comment.username
                  || (isCurrentUser ? currentUser?.name || currentUser?.username : '')
                  || t('afterDarkUiMember');
                const userAvatar = user.avatar || user.avatar_url || comment.avatar_url
                  || (isCurrentUser ? currentUser?.avatar || currentUser?.avatar_url : '')
                  || '';
                const timestamp = comment.timestamp || (comment.created_at
                  ? new Date(comment.created_at).toLocaleString()
                  : '');

                return (
                  <div key={comment.id || `${comment.user_id || 'comment'}-${index}`} className="flex gap-3 group">
                    <AfterDarkAvatar
                      src={userAvatar}
                      name={userName}
                      className="mt-1 h-6 w-6 border border-zinc-700 grayscale"
                      fallbackClassName="text-[8px]"
                    />
                    <div className="flex-1">
                      <div className="flex items-baseline gap-2 mb-1">
                        <span className="text-[10px] font-black text-white uppercase tracking-widest">{userName}</span>
                        <span className="text-[8px] font-bold text-zinc-600 uppercase">{timestamp}</span>
                      </div>
                      <p className="text-[10px] font-bold text-zinc-400 leading-relaxed">{comment.text ?? comment.content ?? ''}</p>
                    </div>
                    {!isOwner && <button aria-label={t('afterDarkUiReportComment')} className="opacity-0 group-hover:opacity-100 p-1 text-zinc-600 hover:text-red-500 transition-all">
                      <Flag className="w-3 h-3" />
                    </button>}
                  </div>
                );
              })
            )}
            {hasMoreComments && (
              <button
                type="button"
                onClick={() => loadComments(commentsOffset, true)}
                disabled={isLoadingComments}
                className="mx-auto flex items-center gap-2 border border-zinc-700 px-4 py-2 text-[10px] font-black uppercase tracking-widest text-zinc-300 hover:border-white hover:text-white disabled:opacity-50"
              >
                {isLoadingComments && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                {isLoadingComments ? t('afterDarkUiLoadingComments') : t('afterDarkUiLoadOlderComments')}
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}