import React, { useEffect, useRef, useState } from 'react';
import {
  AlertCircle, Camera, CheckCircle2, FileCheck2, LoaderCircle, LockKeyhole, ShieldCheck, X,
} from 'lucide-react';
import { settingsService } from '../../api/settings.service';
import { scoreIdentityPose } from '../../utils/identityPoseScorer';

const getErrorMessage = (error, fallback) => error?.response?.data?.error || fallback;

export default function IdentityVerificationModal({ isOpen, onClose, onVerified, zIndex = 50 }) {
  const [consent, setConsent] = useState(false);
  const [poseAIConsent, setPoseAIConsent] = useState(false);
  const [frontImage, setFrontImage] = useState(null);
  const [backImage, setBackImage] = useState(null);
  const [request, setRequest] = useState(null);
  const [status, setStatus] = useState('loading');
  const [poseImage, setPoseImage] = useState(null);
  const [posePreview, setPosePreview] = useState('');
  const [poseScore, setPoseScore] = useState(null);
  const [isScoringPose, setIsScoringPose] = useState(false);
  const [cameraError, setCameraError] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [cameraAttempt, setCameraAttempt] = useState(0);
  const videoRef = useRef(null);
  const streamRef = useRef(null);
  const didNotifyVerified = useRef(false);
  const isOpenRef = useRef(isOpen);
  const verifiedRef = useRef(onVerified);
  isOpenRef.current = isOpen;
  verifiedRef.current = onVerified;

  useEffect(() => {
    if (!isOpen) return undefined;
    let active = true;
    didNotifyVerified.current = false;
    setConsent(false);
    setPoseAIConsent(false);
    setFrontImage(null);
    setBackImage(null);
    setPoseImage(null);
    setError('');
    setCameraError('');
    setBusy(false);
    setStatus('loading');
    setRequest(null);
    settingsService.getLatestIdentityVerification()
      .then((result) => {
        if (!active) return;
        const latest = result?.status === 'none' ? null : result;
        setRequest(latest);
        setStatus(latest?.status || 'none');
        if (latest?.status === 'approved' && !didNotifyVerified.current) {
          didNotifyVerified.current = true;
          verifiedRef.current?.();
        }
      })
      .catch(() => {
        if (active) {
          setStatus('none');
          setError('Could not load your verification status. Please try again.');
        }
      });
    return () => { active = false; };
  }, [isOpen]);

  useEffect(() => {
    if (!isOpen || !request?.id || !['awaiting_pose', 'pending_review'].includes(status)) {
      return undefined;
    }
    let active = true;
    const refresh = async () => {
      try {
        const current = await settingsService.getIdentityVerificationStatus(request.id);
        if (!active) return;
        setError('');
        setRequest(current);
        setStatus(current.status);
        if (current.status === 'approved' && !didNotifyVerified.current) {
          didNotifyVerified.current = true;
          verifiedRef.current?.();
        }
      } catch {
        if (active) setError('Could not refresh verification status. Your request is still saved.');
      }
    };
    const timer = window.setInterval(refresh, 12000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [isOpen, request?.id, status]);

  useEffect(() => {
    if (!isOpen || status !== 'awaiting_pose') return undefined;
    let active = true;
    let stream;
    setCameraError('');
    if (!navigator.mediaDevices?.getUserMedia) {
      setCameraError('This browser does not support camera capture. Open verification in a modern browser.');
      return () => { active = false; };
    }
    navigator.mediaDevices.getUserMedia({ video: { facingMode: 'user' }, audio: false })
      .then((cameraStream) => {
        stream = cameraStream;
        streamRef.current = cameraStream;
        if (active && videoRef.current) videoRef.current.srcObject = cameraStream;
        else cameraStream.getTracks().forEach((track) => track.stop());
      })
      .catch(() => {
        if (active) setCameraError('Camera access is required. Allow camera permission and try again.');
      });
    return () => {
      active = false;
      stream?.getTracks().forEach((track) => track.stop());
      if (streamRef.current === stream) streamRef.current = null;
    };
  }, [cameraAttempt, isOpen, status]);

  useEffect(() => {
    if (!poseImage || status !== 'awaiting_pose' || !request?.pose_code) {
      setPoseScore(null);
      setIsScoringPose(false);
      return undefined;
    }
    let active = true;
    setPoseScore(null);
    setIsScoringPose(true);
    scoreIdentityPose(poseImage, request.pose_code)
      .then((result) => {
        if (active) setPoseScore(result);
      })
      .catch(() => {
        if (active) setPoseScore({ available: false });
      })
      .finally(() => {
        if (active) setIsScoringPose(false);
      });
    return () => { active = false; };
  }, [poseImage, request?.pose_code, status]);

  useEffect(() => {
    if (!poseImage) {
      setPosePreview('');
      return undefined;
    }
    const previewUrl = URL.createObjectURL(poseImage);
    setPosePreview(previewUrl);
    return () => URL.revokeObjectURL(previewUrl);
  }, [poseImage]);

  if (!isOpen) return null;

  const close = () => {
    streamRef.current?.getTracks().forEach((track) => track.stop());
    streamRef.current = null;
    onClose?.();
  };

  const startRequest = async () => {
    if (!consent || !frontImage || !backImage || busy) return;
    setBusy(true);
    setError('');
    try {
      const created = await settingsService.startIdentityVerification(frontImage, backImage, poseAIConsent);
      setRequest(created);
      setStatus(created.status);
    } catch (requestError) {
      setError(getErrorMessage(requestError, 'Could not start identity verification.'));
    } finally {
      setBusy(false);
    }
  };

  const capturePose = () => {
    const video = videoRef.current;
    if (!video?.videoWidth || !video?.videoHeight) {
      setCameraError('The camera is not ready yet. Please wait and try again.');
      return;
    }
    const canvas = document.createElement('canvas');
    canvas.width = video.videoWidth;
    canvas.height = video.videoHeight;
    canvas.getContext('2d')?.drawImage(video, 0, 0, canvas.width, canvas.height);
    canvas.toBlob((blob) => {
      if (!blob) {
        setCameraError('Could not capture the photo. Please try again.');
        return;
      }
      setPoseImage(new File([blob], 'verification-pose.jpg', { type: 'image/jpeg' }));
      setCameraError('');
    }, 'image/jpeg', 0.9);
  };

  const submitPose = async () => {
    if (!request?.id || !poseImage || busy) return;
    setBusy(true);
    setError('');
    try {
      await settingsService.submitIdentityVerificationPose(request.id, poseImage);
      setStatus('pending_review');
    } catch (requestError) {
      if (requestError.response?.status === 409) {
        setRequest((current) => ({ ...current, status: 'expired', review_note: 'This verification session expired. Start a new request to continue.' }));
        setStatus('expired');
      }
      setError(getErrorMessage(requestError, 'Could not submit the verification photo.'));
    } finally {
      setBusy(false);
    }
  };

  const canStart = ['none', 'rejected', 'expired'].includes(status);
  const stateLabel = {
    loading: 'Loading verification status…',
    awaiting_pose: 'Capture the requested pose to continue.',
    pending_review: 'Your photos are securely submitted and waiting for manual review.',
    approved: 'Your identity verification is approved.',
    rejected: request?.review_note || 'Your verification was not approved. Review the note and submit again.',
    expired: 'This verification session expired. Start a new request to continue.',
  }[status];

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/75 p-4 backdrop-blur-sm"
      style={{ zIndex }}
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) close();
      }}
    >
      <section
        role="dialog"
        aria-modal="true"
        aria-labelledby="identity-verification-title"
        className="relative max-h-[calc(100dvh-2rem)] w-full max-w-xl overflow-y-auto border-2 shadow-2xl"
        style={{ backgroundColor: 'var(--surface-strong)', borderColor: 'var(--border-strong)', color: 'var(--text-primary)' }}
      >
        <div className="h-1" style={{ backgroundColor: 'var(--accent)' }} />
        <button
          type="button"
          onClick={close}
          aria-label="Close verification"
          className="absolute right-3 top-3 border p-2"
          style={{ borderColor: 'var(--border)', color: 'var(--text-secondary)' }}
        >
          <X size={18} />
        </button>
        <div className="p-5 sm:p-8">
          <div
            className="mb-5 flex h-12 w-12 items-center justify-center border-2"
            style={{ backgroundColor: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }}
          >
            {status === 'approved' ? <CheckCircle2 size={26} /> : <ShieldCheck size={26} />}
          </div>
          <p className="mb-2 text-xs font-bold uppercase tracking-[0.2em]" style={{ color: 'var(--accent)' }}>
            Secure identity check
          </p>
          <h2 id="identity-verification-title" className="text-xl font-bold sm:text-2xl">Verify your identity</h2>
          <p className="mt-3 text-sm leading-6" style={{ color: 'var(--text-secondary)' }}>
            Upload both sides of your government-issued ID, then take a live camera photo following a randomly assigned pose.
            An on-device gesture model gives you a pose-shape score to help with retakes. An authorized admin still reviews every submission;
            the score does not verify identity or gender and cannot approve a request.
          </p>

          <div
            className="mt-5 flex gap-3 border p-3 text-xs leading-5"
            style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface-alt)', color: 'var(--text-secondary)' }}
          >
            <LockKeyhole className="mt-0.5 shrink-0" size={17} style={{ color: 'var(--accent)' }} />
            <span>            Your ID images stay in private storage for authorized admin review. With your consent, only the live pose photo is sent to Google Gemini for gesture assessment; it cannot clear your identity verification.</span>
          </div>

          {(status === 'rejected' || status === 'expired') && request?.review_note && (
            <div className="mt-5 border p-3 text-sm" style={{ borderColor: 'var(--warning)', color: 'var(--text-secondary)' }}>
              Previous review: {request.review_note}
            </div>
          )}

          {canStart && (
            <div className="mt-5 space-y-4">
              <label className="block text-sm font-semibold">
                Front of ID
                <input
                  type="file"
                  accept="image/jpeg,image/png"
                  capture="environment"
                  onChange={(event) => setFrontImage(event.target.files?.[0] || null)}
                  className="mt-2 block w-full border p-2 text-xs"
                  style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)', color: 'var(--text-primary)' }}
                />
              </label>
              <label className="block text-sm font-semibold">
                Back of ID
                <input
                  type="file"
                  accept="image/jpeg,image/png"
                  capture="environment"
                  onChange={(event) => setBackImage(event.target.files?.[0] || null)}
                  className="mt-2 block w-full border p-2 text-xs"
                  style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)', color: 'var(--text-primary)' }}
                />
              </label>
              <label className="flex items-start gap-3 text-xs leading-5" style={{ color: 'var(--text-secondary)' }}>
                <input
                  type="checkbox"
                  checked={consent}
                  onChange={(event) => setConsent(event.target.checked)}
                  className="mt-1"
                  style={{ accentColor: 'var(--accent)' }}
                />
                <span>I consent to private storage and authorized admin review of my ID images and pose photo for identity verification.</span>
              </label>
              <label className="flex items-start gap-3 text-xs leading-5" style={{ color: 'var(--text-secondary)' }}>
                <input
                  type="checkbox"
                  checked={poseAIConsent}
                  onChange={(event) => setPoseAIConsent(event.target.checked)}
                  className="mt-1"
                  style={{ accentColor: 'var(--accent)' }}
                />
                <span>Optional: I consent to sending only my live pose photo (not my ID images) to Google Gemini to assess the requested gesture. The AI may be wrong and can only pass the pose check; an admin makes the final identity decision. If unchecked, my request will be reviewed manually.</span>
              </label>
              <button
                type="button"
                onClick={startRequest}
                disabled={!consent || !frontImage || !backImage || busy}
                className="inline-flex w-full items-center justify-center gap-2 px-4 py-3 text-sm font-bold disabled:opacity-50"
                style={{ backgroundColor: 'var(--accent)', color: 'var(--text-on-accent)' }}
              >
                {busy ? <LoaderCircle size={16} className="animate-spin" /> : <FileCheck2 size={16} />}
                {busy ? 'Uploading securely…' : 'Continue to live pose'}
              </button>
            </div>
          )}

          {status === 'awaiting_pose' && (
            <div className="mt-5 space-y-4">
              <div className="border p-4" style={{ borderColor: 'var(--accent)', backgroundColor: 'var(--accent-soft)' }}>
                <p className="text-xs font-bold uppercase tracking-wider" style={{ color: 'var(--accent)' }}>Your random pose</p>
                <p className="mt-2 text-sm font-semibold">{request?.instruction}</p>
              </div>
              {posePreview ? (
                <div className="space-y-3">
                  <img src={posePreview} alt="Captured verification pose" className="mx-auto max-h-64 max-w-full border object-contain" />
                  <div
                    role="status"
                    className="border p-3 text-sm"
                    style={{
                      borderColor: poseScore?.matched && poseScore.score >= 75 ? 'var(--success)' : 'var(--border)',
                      backgroundColor: 'var(--surface-alt)',
                      color: 'var(--text-secondary)',
                    }}
                  >
                    {isScoringPose ? (
                      <span className="inline-flex items-center gap-2"><LoaderCircle size={15} className="animate-spin" /> Checking hand gesture on this device…</span>
                    ) : poseScore?.available ? (
                      <span>
                        Local AI gesture score: <strong>{poseScore.score}%</strong>
                        {poseScore.matched && poseScore.score >= 75
                          ? ' — likely matches the requested hand shape.'
                          : ` — detected ${poseScore.prediction}; expected ${request?.pose_code === 'two_fingers' ? 'Victory' : request?.pose_code === 'thumbs_up' ? 'Thumbs up' : 'Open palm'}.`}
                        {' '}This is advisory; the reviewer checks the photo.
                      </span>
                    ) : (
                      <span>On-device scoring is unavailable. You can still submit for manual review.</span>
                    )}
                  </div>
                  <button type="button" onClick={() => setPoseImage(null)} className="w-full border px-4 py-2 text-sm font-semibold" style={{ borderColor: 'var(--border)' }}>
                    Retake photo
                  </button>
                </div>
              ) : (
                <div className="overflow-hidden border" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}>
                  {cameraError ? (
                    <div className="flex min-h-40 flex-col items-center justify-center gap-3 p-5 text-center text-sm">
                      <AlertCircle size={22} style={{ color: 'var(--danger)' }} />
                      <p>{cameraError}</p>
                      <button type="button" onClick={() => setCameraAttempt((value) => value + 1)} className="border px-3 py-2 text-xs font-bold" style={{ borderColor: 'var(--border)' }}>Retry camera</button>
                    </div>
                  ) : (
                    <video ref={videoRef} autoPlay muted playsInline className="max-h-72 w-full object-contain" />
                  )}
                  {!cameraError && (
                    <button type="button" onClick={capturePose} className="flex w-full items-center justify-center gap-2 border-t px-4 py-3 text-sm font-bold" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface-alt)' }}>
                      <Camera size={17} /> Capture live photo
                    </button>
                  )}
                </div>
              )}
              {poseImage && (
                <button
                  type="button"
                  onClick={submitPose}
                  disabled={busy}
                  className="inline-flex w-full items-center justify-center gap-2 px-4 py-3 text-sm font-bold disabled:opacity-50"
                  style={{ backgroundColor: 'var(--accent)', color: 'var(--text-on-accent)' }}
                >
                  {busy && <LoaderCircle size={16} className="animate-spin" />}
                  {busy ? 'Submitting…' : 'Submit for review'}
                </button>
              )}
            </div>
          )}

          {!canStart && status !== 'loading' && status !== 'awaiting_pose' && (
            <div
              role="status"
              className="mt-5 flex items-start gap-3 border p-4 text-sm"
              style={{
                borderColor: status === 'approved' ? 'var(--success)' : 'var(--accent)',
                backgroundColor: 'var(--surface-alt)',
                color: status === 'approved' ? 'var(--success-strong)' : 'var(--text-primary)',
              }}
            >
              {status === 'approved' ? <CheckCircle2 className="shrink-0" size={18} /> : <AlertCircle className="shrink-0" size={18} />}
              <span>{stateLabel || 'Verification status updated.'}</span>
            </div>
          )}

          {error && <p role="alert" className="mt-4 text-sm" style={{ color: 'var(--danger)' }}>{error}</p>}
          <div className="mt-6 flex justify-end">
            <button type="button" onClick={close} className="border px-4 py-2 text-sm font-semibold" style={{ borderColor: 'var(--border-strong)' }}>
              Close
            </button>
          </div>
        </div>
      </section>
    </div>
  );
}
