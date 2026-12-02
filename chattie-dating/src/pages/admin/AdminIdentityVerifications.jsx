import React, { useCallback, useEffect, useState } from 'react';
import { AlertCircle, Check, Eye, FileImage, Loader2, RefreshCw, Save, ShieldAlert, Sparkles, X } from 'lucide-react';
import { adminService } from '../../api/admin.service';

const errorMessage = (error) => error?.response?.data?.error || 'Could not complete the request.';

export default function AdminIdentityVerifications() {
  const [items, setItems] = useState([]);
  const [poses, setPoses] = useState([]);
  const [aiSettings, setAISettings] = useState({ auto_process_enabled: false, auto_approve_threshold: 95 });
  const [selectedId, setSelectedId] = useState('');
  const [media, setMedia] = useState(null);
  const [reason, setReason] = useState('');
  const [loading, setLoading] = useState(true);
  const [mediaLoading, setMediaLoading] = useState(false);
  const [poseAnalyzing, setPoseAnalyzing] = useState(false);
  const [settingsSaving, setSettingsSaving] = useState(false);
  const [uploadingPose, setUploadingPose] = useState('');
  const [action, setAction] = useState('');
  const [error, setError] = useState('');

  const refresh = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [queue, poseReferences, settings] = await Promise.all([
        adminService.getIdentityVerificationQueue(),
        adminService.getIdentityVerificationPoses(),
        adminService.getIdentityVerificationAISettings(),
      ]);
      setItems(queue || []);
      setPoses(poseReferences || []);
      setAISettings(settings || { auto_process_enabled: false, auto_approve_threshold: 95 });
    } catch (loadError) {
      setError(errorMessage(loadError));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { refresh(); }, [refresh]);

  const openReview = async (item) => {
    setSelectedId(item.id);
    setMedia(null);
    setReason('');
    setMediaLoading(true);
    setError('');
    try {
      setMedia(await adminService.getIdentityVerificationMedia(item.id));
    } catch (loadError) {
      setError(errorMessage(loadError));
    } finally {
      setMediaLoading(false);
    }
  };

  const submitDecision = async (decision) => {
    if (!selectedId || action || poseAnalyzing || (decision === 'reject' && !reason.trim())) return;
    setAction(decision);
    setError('');
    try {
      await adminService.reviewIdentityVerification(selectedId, decision, reason.trim());
      setSelectedId('');
      setMedia(null);
      setReason('');
      await refresh();
    } catch (reviewError) {
      setError(errorMessage(reviewError));
    } finally {
      setAction('');
    }
  };

  const analyzePose = async () => {
    if (!selectedId || poseAnalyzing || selected?.verification_ai_status !== 'not_analyzed') return;
    setPoseAnalyzing(true);
    setError('');
    try {
      const result = await adminService.analyzeIdentityVerificationPose(selectedId);
      if (result.auto_approved) {
        setSelectedId('');
        setMedia(null);
        await refresh();
        return;
      }
      setItems((current) => current.map((item) => (item.id === selectedId ? {
        ...item,
        pose_ai_status: result.pose_matched && result.pose_score >= result.threshold ? 'passed' : 'needs_review',
        pose_ai_matched: result.pose_matched,
        pose_ai_score: result.pose_score,
        pose_ai_detected_pose: 'Compared with stored reference image',
        pose_ai_feedback: result.feedback,
        pose_ai_model: result.model,
        pose_ai_threshold: result.threshold,
        face_ai_matched: result.face_matched,
        face_ai_score: result.face_score,
        verification_ai_status: result.status,
        verification_ai_threshold: result.threshold,
        verification_ai_feedback: result.feedback,
      } : item)));
    } catch (analysisError) {
      setError(errorMessage(analysisError));
    } finally {
      setPoseAnalyzing(false);
    }
  };

  const saveAISettings = async () => {
    if (settingsSaving) return;
    setSettingsSaving(true);
    setError('');
    try {
      setAISettings(await adminService.updateIdentityVerificationAISettings(aiSettings));
    } catch (saveError) {
      setError(errorMessage(saveError));
    } finally {
      setSettingsSaving(false);
    }
  };

  const uploadPoseReference = async (pose, image) => {
    if (!image || uploadingPose) return;
    setUploadingPose(pose.code);
    setError('');
    try {
      const result = await adminService.uploadIdentityVerificationPoseReference(pose.code, image);
      setPoses((current) => current.map((item) => (item.code === pose.code ? {
        ...item,
        has_reference_image: true,
        reference_image_url: result.reference_image_url,
      } : item)));
    } catch (uploadError) {
      setError(errorMessage(uploadError));
    } finally {
      setUploadingPose('');
    }
  };

  const selected = items.find((item) => item.id === selectedId);

  return (
    <div className="min-h-full p-4 text-[var(--text-primary)] sm:p-8">
      <header className="mb-6 flex flex-wrap items-center justify-between gap-4">
        <div>
          <p className="text-xs font-bold uppercase tracking-[0.2em] text-[var(--accent)]">Identity review</p>
          <h1 className="mt-2 text-2xl font-black sm:text-3xl">Verification queue</h1>
          <p className="mt-2 max-w-2xl text-sm text-[var(--text-secondary)]">
            AI compares each live pose with its stored reference and checks visual similarity to the ID-front portrait. AI scores are estimates; automatic approval is optional and requires both scores to meet your threshold.
          </p>
        </div>
        <button
          type="button"
          onClick={refresh}
          disabled={loading}
          className="inline-flex items-center gap-2 border px-4 py-2 text-sm font-bold disabled:opacity-50"
          style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface-strong)' }}
        >
          <RefreshCw size={16} className={loading ? 'animate-spin' : ''} /> Refresh
        </button>
      </header>

      {error && (
        <div role="alert" className="mb-4 flex items-center gap-2 border p-3 text-sm" style={{ borderColor: 'var(--danger)', color: 'var(--danger)' }}>
          <AlertCircle size={17} /> {error}
        </div>
      )}

      <div className="mb-6 grid gap-4 xl:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
        <section className="border p-4" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface-strong)' }}>
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div>
              <h2 className="font-bold">AI processing</h2>
              <p className="mt-1 max-w-xl text-xs leading-5 text-[var(--text-secondary)]">
                When enabled, consented submissions are assessed in the background. Only requests with both comparisons above the threshold are auto-approved; all other results stay in the review queue.
              </p>
            </div>
            <label className="inline-flex items-center gap-2 text-sm font-semibold">
              <input
                type="checkbox"
                checked={aiSettings.auto_process_enabled}
                onChange={(event) => setAISettings((current) => ({ ...current, auto_process_enabled: event.target.checked }))}
                style={{ accentColor: 'var(--accent)' }}
              />
              Enable auto-processing
            </label>
          </div>
          <div className="mt-4 flex flex-wrap items-end gap-3">
            <label className="text-xs font-bold">
              Minimum score for both checks (%)
              <input
                type="number"
                min="80"
                max="100"
                value={aiSettings.auto_approve_threshold}
                onChange={(event) => setAISettings((current) => ({
                  ...current,
                  auto_approve_threshold: Number(event.target.value),
                }))}
                className="mt-1 block w-28 border p-2 text-sm"
                style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)', color: 'var(--text-primary)' }}
              />
            </label>
            <button
              type="button"
              onClick={saveAISettings}
              disabled={settingsSaving || aiSettings.auto_approve_threshold < 80 || aiSettings.auto_approve_threshold > 100}
              className="inline-flex items-center gap-2 border px-3 py-2 text-xs font-bold disabled:opacity-50"
              style={{ borderColor: 'var(--accent)', color: 'var(--accent)' }}
            >
              {settingsSaving ? <Loader2 className="animate-spin" size={15} /> : <Save size={15} />}
              Save AI settings
            </button>
          </div>
        </section>

        <section className="border p-4" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface-strong)' }}>
          <h2 className="font-bold">Pose reference images</h2>
          <p className="mt-1 text-xs leading-5 text-[var(--text-secondary)]">
            Add clear example images before accepting new verification requests. These stay private and are shown only to the assigned applicant and authorized reviewers.
          </p>
          <div className="mt-3 grid gap-3 sm:grid-cols-2">
            {poses.map((pose) => (
              <div key={pose.code} className="border p-2" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}>
                <p className="text-xs font-bold">{pose.code.replace(/_/g, ' ')}</p>
                {pose.reference_image_url ? (
                  <img src={pose.reference_image_url} alt={`${pose.code} reference`} className="mt-2 h-24 w-full object-contain" />
                ) : (
                  <p className="mt-2 flex h-24 items-center justify-center gap-2 text-xs text-[var(--warning)]">
                    <FileImage size={16} /> Reference required
                  </p>
                )}
                <label className="mt-2 block cursor-pointer border p-2 text-center text-xs font-semibold" style={{ borderColor: 'var(--border)' }}>
                  {uploadingPose === pose.code ? 'Uploading…' : pose.has_reference_image ? 'Replace image' : 'Upload image'}
                  <input
                    type="file"
                    accept="image/jpeg,image/png"
                    className="sr-only"
                    disabled={Boolean(uploadingPose)}
                    onChange={(event) => {
                      uploadPoseReference(pose, event.target.files?.[0]);
                      event.target.value = '';
                    }}
                  />
                </label>
              </div>
            ))}
          </div>
        </section>
      </div>

      <div className="overflow-x-auto border" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface-strong)' }}>
        <table className="w-full min-w-[620px] text-left text-sm">
          <thead className="border-b text-xs uppercase tracking-wider text-[var(--text-secondary)]" style={{ borderColor: 'var(--border)' }}>
            <tr>
              <th className="p-4">Account</th>
              <th className="p-4">Requested pose</th>
              <th className="p-4">Submitted</th>
              <th className="p-4">Review</th>
            </tr>
          </thead>
          <tbody>
            {!loading && items.length === 0 && (
              <tr><td colSpan="4" className="p-8 text-center text-[var(--text-secondary)]">No identity verifications are waiting for review.</td></tr>
            )}
            {items.map((item) => (
              <tr key={item.id} className="border-b last:border-b-0" style={{ borderColor: 'var(--border)' }}>
                <td className="p-4">
                  <p className="font-bold">{item.display_name}</p>
                  <p className="mt-1 text-xs text-[var(--text-secondary)]">@{item.username}</p>
                </td>
                <td className="max-w-sm p-4">
                  <p className="font-semibold">{item.pose_code.replace(/_/g, ' ')}</p>
                  <p className="mt-1 text-xs leading-5 text-[var(--text-secondary)]">{item.instruction}</p>
                  {item.verification_ai_status !== 'not_analyzed' && (
                    <p className="mt-2 text-xs font-semibold" style={{ color: ['eligible', 'auto_approved'].includes(item.verification_ai_status) ? 'var(--success)' : 'var(--warning)' }}>
                      AI review: {item.verification_ai_status.replace(/_/g, ' ')}
                      {Number.isInteger(item.pose_ai_score) ? ` · pose ${item.pose_ai_score}%` : ''}
                      {Number.isInteger(item.face_ai_score) ? ` · ID portrait ${item.face_ai_score}%` : ''}
                    </p>
                  )}
                </td>
                <td className="p-4 text-xs text-[var(--text-secondary)]">
                  {item.submitted_at ? new Date(item.submitted_at).toLocaleString() : '—'}
                </td>
                <td className="p-4">
                  <button
                    type="button"
                    onClick={() => openReview(item)}
                    className="inline-flex items-center gap-2 border px-3 py-2 text-xs font-bold hover:border-[var(--accent)]"
                    style={{ borderColor: 'var(--border)' }}
                  >
                    <Eye size={15} /> Review files
                  </button>
                </td>
              </tr>
            ))}
            {loading && <tr><td colSpan="4" className="p-8 text-center"><Loader2 className="mx-auto animate-spin" /></td></tr>}
          </tbody>
        </table>
      </div>

      {selected && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/75 p-4" role="presentation" onMouseDown={(event) => {
          if (event.target === event.currentTarget && !action && !poseAnalyzing) setSelectedId('');
        }}>
          <section role="dialog" aria-modal="true" aria-labelledby="identity-review-title" className="max-h-[92dvh] w-full max-w-5xl overflow-y-auto border shadow-2xl" style={{ backgroundColor: 'var(--surface-strong)', borderColor: 'var(--border-strong)' }}>
            <header className="sticky top-0 z-10 flex items-center justify-between border-b p-4" style={{ backgroundColor: 'var(--surface-strong)', borderColor: 'var(--border)' }}>
              <div>
                <h2 id="identity-review-title" className="font-black">Review @{selected.username}</h2>
                <p className="mt-1 text-xs text-[var(--text-secondary)]">{selected.instruction}</p>
              </div>
              <button type="button" onClick={() => setSelectedId('')} disabled={Boolean(action) || poseAnalyzing} aria-label="Close review" className="border p-2" style={{ borderColor: 'var(--border)' }}><X size={18} /></button>
            </header>
            {mediaLoading ? (
              <div className="p-12 text-center"><Loader2 className="mx-auto animate-spin" /></div>
            ) : media ? (
              <div className="space-y-4 p-4">
                <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
                  {[
                    ['ID front', media.id_front_url],
                    ['ID back', media.id_back_url],
                    ['Pose reference', media.pose_reference_url],
                    ['Live pose', media.pose_url],
                  ].filter(([, src]) => src).map(([label, src]) => (
                    <figure key={label} className="border p-2" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}>
                      <figcaption className="mb-2 text-xs font-bold uppercase tracking-wider">{label}</figcaption>
                      <a href={src} target="_blank" rel="noreferrer" className="block">
                        <img src={src} alt={label} referrerPolicy="no-referrer" className="h-64 w-full object-contain" />
                      </a>
                    </figure>
                  ))}
                </div>
                <section className="border p-4" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}>
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <div>
                      <h3 className="text-sm font-bold">AI image assessment</h3>
                      <p className="mt-1 text-xs text-[var(--text-secondary)]">
                        The pose reference, live pose, and ID front are sent to Gemini only with the applicant&apos;s consent. The ID back is excluded. Auto-approval requires both scores to meet the configured threshold.
                      </p>
                    </div>
                    {selected.verification_ai_consent && selected.verification_ai_status === 'not_analyzed' && (
                      <button
                        type="button"
                        onClick={analyzePose}
                        disabled={poseAnalyzing || Boolean(action)}
                        className="inline-flex items-center gap-2 border px-3 py-2 text-xs font-bold disabled:opacity-50"
                        style={{ borderColor: 'var(--accent)', color: 'var(--accent)' }}
                      >
                        {poseAnalyzing ? <Loader2 className="animate-spin" size={15} /> : <Sparkles size={15} />}
                        {poseAnalyzing ? 'Analyzing…' : 'Run Gemini assessment'}
                      </button>
                    )}
                  </div>
                  {!selected.verification_ai_consent && selected.verification_ai_status === 'not_analyzed' && (
                    <p className="mt-3 text-xs font-semibold text-[var(--warning)]">
                      This request did not consent to AI processing. Continue with manual review only.
                    </p>
                  )}
                  {selected.verification_ai_status !== 'not_analyzed' && selected.verification_ai_status !== 'processing' && (
                    <div className="mt-3 border p-3 text-sm" style={{
                      borderColor: selected.verification_ai_status === 'eligible' || selected.verification_ai_status === 'auto_approved'
                        ? 'var(--success)'
                        : 'var(--warning)',
                      color: 'var(--text-primary)',
                    }}>
                      <p className="font-bold">
                        {selected.verification_ai_status === 'eligible'
                          ? `Eligible for approval: both checks met the ${selected.verification_ai_threshold || aiSettings.auto_approve_threshold}% threshold.`
                          : `AI result: ${selected.verification_ai_status.replace(/_/g, ' ')}.`}
                      </p>
                      <p className="mt-1 text-xs text-[var(--text-secondary)]">
                        Pose comparison: {selected.pose_ai_matched ? 'matched' : 'not matched'} ({selected.pose_ai_score ?? '—'}%)
                        {' · '}
                        ID portrait: {selected.face_ai_matched ? 'matched' : 'not matched'} ({selected.face_ai_score ?? '—'}%)
                        {selected.pose_ai_model ? ` · ${selected.pose_ai_model}` : ''}
                      </p>
                      <p className="mt-2">{selected.verification_ai_feedback || selected.pose_ai_feedback}</p>
                      <p className="mt-2 text-xs font-semibold text-[var(--warning)]">
                        AI scores are uncalibrated estimates, not proof of identity. Confirm the images before a manual approval.
                      </p>
                    </div>
                  )}
                  {selected.verification_ai_status === 'processing' && (
                    <p className="mt-3 inline-flex items-center gap-2 text-xs text-[var(--text-secondary)]">
                      <Loader2 size={14} className="animate-spin" /> AI assessment is processing.
                    </p>
                  )}
                </section>
              </div>
            ) : (
              <div className="p-6 text-sm text-[var(--text-secondary)]">Verification images could not be loaded.</div>
            )}
            <div className="space-y-3 border-t p-4" style={{ borderColor: 'var(--border)' }}>
              <label className="block text-xs font-bold uppercase tracking-wider">
                Rejection reason (required to reject)
                <textarea
                  value={reason}
                  onChange={(event) => setReason(event.target.value)}
                  maxLength={1000}
                  rows={3}
                  className="mt-2 w-full resize-y border p-3 text-sm font-normal normal-case"
                  style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)', color: 'var(--text-primary)' }}
                />
              </label>
              <div className="flex flex-wrap justify-end gap-3">
                <button type="button" onClick={() => submitDecision('reject')} disabled={!media || Boolean(action) || poseAnalyzing || !reason.trim()} className="inline-flex items-center gap-2 border px-4 py-2 text-sm font-bold disabled:opacity-50" style={{ borderColor: 'var(--danger)', color: 'var(--danger)' }}>
                  {action === 'reject' ? <Loader2 className="animate-spin" size={16} /> : <ShieldAlert size={16} />} Reject
                </button>
                <button type="button" onClick={() => submitDecision('approve')} disabled={!media || Boolean(action) || poseAnalyzing} className="inline-flex items-center gap-2 px-4 py-2 text-sm font-bold disabled:opacity-50" style={{ backgroundColor: 'var(--success)', color: 'var(--text-on-accent)' }}>
                  {action === 'approve' ? <Loader2 className="animate-spin" size={16} /> : <Check size={16} />} Approve
                </button>
              </div>
            </div>
          </section>
        </div>
      )}
    </div>
  );
}
