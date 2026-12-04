import React, { useEffect, useRef, useState } from 'react';
import {
  AlertCircle, Camera, CheckCircle2, FileCheck2, LoaderCircle, LockKeyhole, ShieldCheck, X,
} from 'lucide-react';
import { settingsService } from '../../api/settings.service';

const getErrorMessage = (error, fallback) => error?.response?.data?.error || fallback;

export default function IdentityVerificationModal({ isOpen, onClose, onVerified, zIndex = 50 }) {
  const [consent, setConsent] = useState(false);
  const [verificationAIConsent, setVerificationAIConsent] = useState(false);
  const [profilePhotoMatchingConsent, setProfilePhotoMatchingConsent] = useState(false);
  const [frontImage, setFrontImage] = useState(null);
  const [backImage, setBackImage] = useState(null);
  const [request, setRequest] = useState(null);
  const [status, setStatus] = useState('loading');
  const [poseImage, setPoseImage] = useState(null);
  const [posePreview, setPosePreview] = useState('');
  const [cameraError, setCameraError] = useState('');
  const [cameraReady, setCameraReady] = useState(false);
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
    setVerificationAIConsent(false);
    setProfilePhotoMatchingConsent(false);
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
    let video;
    let markReady;
    let readinessTimeout;
    setCameraError('');
    setCameraReady(false);
    if (!navigator.mediaDevices?.getUserMedia) {
      setCameraError('This browser does not support camera capture. Open verification in a modern browser.');
      return () => { active = false; };
    }
    navigator.mediaDevices.getUserMedia({ video: { facingMode: 'user' }, audio: false })
      .then((cameraStream) => {
        stream = cameraStream;
        if (!active) {
          cameraStream.getTracks().forEach((track) => track.stop());
          return;
        }
        streamRef.current = cameraStream;
        video = videoRef.current;
        if (!video) {
          cameraStream.getTracks().forEach((track) => track.stop());
          if (streamRef.current === cameraStream) streamRef.current = null;
          setCameraError('Could not start the camera preview. Please retry.');
          return;
        }
        markReady = () => {
          if (active && video.videoWidth > 0 && video.videoHeight > 0) {
            window.clearTimeout(readinessTimeout);
            setCameraReady(true);
            setCameraError('');
          }
        };
        video.addEventListener('loadedmetadata', markReady);
        video.addEventListener('canplay', markReady);
        readinessTimeout = window.setTimeout(() => {
          if (active && (!video.videoWidth || !video.videoHeight)) {
            setCameraError('Camera preview did not become ready. Please retry.');
          }
        }, 10000);
        video.srcObject = cameraStream;
        Promise.resolve(video.play()).then(markReady).catch(() => {
          if (active) setCameraError('Could not start the camera preview. Please allow camera access and retry.');
        });
      })
      .catch(() => {
        if (active) setCameraError('Camera access is required. Allow camera permission and try again.');
      });
    return () => {
      active = false;
      window.clearTimeout(readinessTimeout);
      if (video && markReady) {
        video.removeEventListener('loadedmetadata', markReady);
        video.removeEventListener('canplay', markReady);
        if (video.srcObject === stream) video.srcObject = null;
      }
      stream?.getTracks().forEach((track) => track.stop());
      if (streamRef.current === stream) streamRef.current = null;
    };
  }, [cameraAttempt, isOpen, status]);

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
      const created = await settingsService.startIdentityVerification(
        frontImage,
        backImage,
        verificationAIConsent,
        profilePhotoMatchingConsent,
      );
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
    if (!cameraReady || !video?.videoWidth || !video?.videoHeight) {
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
    pending_review: 'Your photos are securely submitted and being reviewed. Consented AI checks may complete automatically if enabled.',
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
            Your live photo is compared with the pose reference shown below and the portrait on your ID front.
          </p>

          <div
            className="mt-5 flex gap-3 border p-3 text-xs leading-5"
            style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface-alt)', color: 'var(--text-secondary)' }}
          >
            <LockKeyhole className="mt-0.5 shrink-0" size={17} style={{ color: 'var(--accent)' }} />
            <span>Your ID images stay in private storage. Optional AI assessment sends the stored pose reference, your live pose photo, and the ID front to Google Gemini for comparison. The ID back is never sent. AI estimates may be wrong; if auto-processing is enabled, approval requires both comparisons to meet the admin-set threshold.</span>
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
                  checked={verificationAIConsent}
                  onChange={(event) => setVerificationAIConsent(event.target.checked)}
                  className="mt-1"
                  style={{ accentColor: 'var(--accent)' }}
                />
                <span>Optional: I consent to sending the stored pose reference, my live pose photo, and the front of my ID to Google Gemini to assess pose similarity and whether the portraits appear visually similar. The ID back is excluded. These estimates are not proof of identity and can be wrong. If unchecked, my request will be reviewed manually.</span>
              </label>
              <label className="flex items-start gap-3 text-xs leading-5" style={{ color: 'var(--text-secondary)' }}>
                <input
                  type="checkbox"
                  checked={profilePhotoMatchingConsent}
                  onChange={(event) => setProfilePhotoMatchingConsent(event.target.checked)}
                  className="mt-1"
                  style={{ accentColor: 'var(--accent)' }}
                />
                <span>Optional: I consent to securely retaining my live pose photo as a private reference for up to 90 days after approval. During that period, proposed profile-photo changes may be compared with it by Google Gemini. Uncertain changes will be held for admin review. I can withdraw this consent any time in settings.</span>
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
                {request?.pose_reference_url ? (
                  <img
                    src={request.pose_reference_url}
                    alt={`Reference image for ${request?.pose_code?.replace(/_/g, ' ') || 'the requested pose'}`}
                    referrerPolicy="no-referrer"
                    className="mt-3 max-h-56 w-full border object-contain"
                    style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}
                  />
                ) : (
                  <p className="mt-3 text-xs" style={{ color: 'var(--warning)' }}>
                    A reference image is not available for this challenge. Please contact support before submitting.
                  </p>
                )}
              </div>
              {posePreview ? (
                <div className="space-y-3">
                  <img src={posePreview} alt="Captured verification pose" className="mx-auto max-h-64 max-w-full border object-contain" />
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
                    <button
                      type="button"
                      onClick={capturePose}
                      disabled={!cameraReady}
                      className="flex w-full items-center justify-center gap-2 border-t px-4 py-3 text-sm font-bold disabled:cursor-not-allowed disabled:opacity-50"
                      style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface-alt)' }}
                    >
                      {cameraReady ? <Camera size={17} /> : <LoaderCircle size={17} className="animate-spin" />}
                      {cameraReady ? 'Capture live photo' : 'Starting camera…'}
                    </button>
                  )}
                </div>
              )}
              {poseImage && (
                <button
                  type="button"
                  onClick={submitPose}
                  disabled={busy || !request?.pose_reference_url}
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
