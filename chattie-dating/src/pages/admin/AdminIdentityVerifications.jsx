import React, { useCallback, useEffect, useState } from 'react';
import { AlertCircle, Check, Eye, Loader2, RefreshCw, ShieldAlert, Sparkles, X } from 'lucide-react';
import { adminService } from '../../api/admin.service';

const errorMessage = (error) => error?.response?.data?.error || 'Could not complete the request.';

export default function AdminIdentityVerifications() {
  const [items, setItems] = useState([]);
  const [selectedId, setSelectedId] = useState('');
  const [media, setMedia] = useState(null);
  const [reason, setReason] = useState('');
  const [loading, setLoading] = useState(true);
  const [mediaLoading, setMediaLoading] = useState(false);
  const [poseAnalyzing, setPoseAnalyzing] = useState(false);
  const [action, setAction] = useState('');
  const [error, setError] = useState('');

  const refresh = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      setItems(await adminService.getIdentityVerificationQueue() || []);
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
    if (!selectedId || poseAnalyzing || selected?.pose_ai_status !== 'not_analyzed') return;
    setPoseAnalyzing(true);
    setError('');
    try {
      const result = await adminService.analyzeIdentityVerificationPose(selectedId);
      setItems((current) => current.map((item) => (item.id === selectedId ? {
        ...item,
        pose_ai_status: result.status,
        pose_ai_matched: result.matched,
        pose_ai_score: result.score,
        pose_ai_detected_pose: result.detected_pose,
        pose_ai_feedback: result.feedback,
        pose_ai_model: result.model,
        pose_ai_analyzed_at: result.analyzed_at,
        pose_ai_threshold: result.threshold,
      } : item)));
    } catch (analysisError) {
      setError(errorMessage(analysisError));
    } finally {
      setPoseAnalyzing(false);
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
            Gemini can auto-pass the requested pose check at a score of {items[0]?.pose_ai_threshold || 85}% or higher. Admins must still compare the private ID images and make the final identity decision.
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
                  {item.pose_ai_status !== 'not_analyzed' && (
                    <p className="mt-2 text-xs font-semibold" style={{ color: item.pose_ai_status === 'passed' ? 'var(--success)' : 'var(--warning)' }}>
                      AI pose: {item.pose_ai_status === 'passed' ? 'passed' : 'manual check needed'}
                      {Number.isInteger(item.pose_ai_score) ? ` (${item.pose_ai_score}%)` : ''}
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
                <div className="grid gap-4 md:grid-cols-3">
                  {[
                    ['ID front', media.id_front_url],
                    ['ID back', media.id_back_url],
                    ['Live pose', media.pose_url],
                  ].map(([label, src]) => (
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
                      <h3 className="text-sm font-bold">AI pose assessment</h3>
                      <p className="mt-1 text-xs text-[var(--text-secondary)]">
                        Only the pose image is sent to Gemini. A pass clears the pose check only, not identity verification.
                      </p>
                    </div>
                    {selected.pose_ai_consent && selected.pose_ai_status === 'not_analyzed' && (
                      <button
                        type="button"
                        onClick={analyzePose}
                        disabled={poseAnalyzing || Boolean(action)}
                        className="inline-flex items-center gap-2 border px-3 py-2 text-xs font-bold disabled:opacity-50"
                        style={{ borderColor: 'var(--accent)', color: 'var(--accent)' }}
                      >
                        {poseAnalyzing ? <Loader2 className="animate-spin" size={15} /> : <Sparkles size={15} />}
                        {poseAnalyzing ? 'Analyzing…' : `Analyze & auto-pass pose (≥${selected.pose_ai_threshold || 85}%)`}
                      </button>
                    )}
                  </div>
                  {!selected.pose_ai_consent && selected.pose_ai_status === 'not_analyzed' && (
                    <p className="mt-3 text-xs font-semibold text-[var(--warning)]">
                      This request predates Gemini consent. Continue with manual review only.
                    </p>
                  )}
                  {selected.pose_ai_status !== 'not_analyzed' && (
                    <div className="mt-3 border p-3 text-sm" style={{
                      borderColor: selected.pose_ai_status === 'passed' ? 'var(--success)' : 'var(--warning)',
                      color: 'var(--text-primary)',
                    }}>
                      <p className="font-bold">
                        {selected.pose_ai_status === 'passed'
                          ? `Pose check auto-passed (${selected.pose_ai_score}% / ${selected.pose_ai_threshold || 85}% threshold).`
                          : `Pose check needs manual review (${selected.pose_ai_score}% / ${selected.pose_ai_threshold || 85}% threshold).`}
                      </p>
                      <p className="mt-1 text-xs text-[var(--text-secondary)]">
                        Detected: {selected.pose_ai_detected_pose || 'Unclear'}
                        {selected.pose_ai_model ? ` · ${selected.pose_ai_model}` : ''}
                      </p>
                      <p className="mt-2">{selected.pose_ai_feedback}</p>
                      <p className="mt-2 text-xs font-semibold text-[var(--warning)]">
                        AI assessment is an uncalibrated visual estimate. Verify the ID and make the final identity decision yourself.
                      </p>
                    </div>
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
