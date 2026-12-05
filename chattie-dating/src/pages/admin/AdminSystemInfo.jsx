import React, { useCallback, useEffect, useState } from 'react';
import {
  Activity, AlertTriangle, CheckCircle2, Database, HardDrive, Loader2,
  RefreshCcw, RotateCcw, Server, ShieldCheck,
} from 'lucide-react';
import { toast } from 'sonner';
import { adminService } from '../../api/admin.service';
import { useAppDialogs } from '../../components/modals/useAppDialogs';

const errorMessage = (error) => error?.response?.data?.error
  || (error instanceof Error ? error.message : 'Request failed');

const formatBytes = (value) => {
  const bytes = Number(value);
  if (!Number.isFinite(bytes) || bytes < 0) return 'Unavailable';
  if (bytes < 1024) return `${bytes} B`;
  const units = ['KB', 'MB', 'GB', 'TB'];
  let amount = bytes / 1024;
  let unit = units[0];
  for (let index = 1; amount >= 1024 && index < units.length; index += 1) {
    amount /= 1024;
    unit = units[index];
  }
  return `${amount.toFixed(1)} ${unit}`;
};

const StatusValue = ({ ready, children }) => (
  <span className={`inline-flex items-center gap-2 text-[10px] font-bold uppercase ${ready ? 'text-emerald-300' : 'text-amber-300'}`}>
    {ready ? <CheckCircle2 className="h-4 w-4" /> : <AlertTriangle className="h-4 w-4" />}
    {children}
  </span>
);

export default function AdminSystemInfo() {
  const { confirm } = useAppDialogs();
  const [info, setInfo] = useState(null);
  const [snapshots, setSnapshots] = useState([]);
  const [job, setJob] = useState(null);
  const [selectedSnapshot, setSelectedSnapshot] = useState('');
  const [databaseName, setDatabaseName] = useState('');
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [backupLoadError, setBackupLoadError] = useState('');
  const activeJobId = job?.status === 'running' ? job.id : null;

  const refresh = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const systemInfo = await adminService.getSystemInfo();
      setInfo(systemInfo);
      try {
        const backupList = await adminService.getSystemBackups();
        setSnapshots(Array.isArray(backupList) ? backupList : []);
        setBackupLoadError('');
      } catch (backupError) {
        setSnapshots([]);
        setBackupLoadError(errorMessage(backupError));
      }
      try {
        const activeJob = await adminService.getActiveSystemBackupJob();
        if (activeJob) setJob(activeJob);
      } catch {
        setBackupLoadError((current) => current || 'Could not load active backup status.');
      }
    } catch (requestError) {
      setError(errorMessage(requestError));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    refresh();
    const timer = window.setInterval(() => {
      adminService.getSystemInfo().then(setInfo).catch(() => {});
    }, 30000);
    return () => window.clearInterval(timer);
  }, [refresh]);

  useEffect(() => {
    if (!activeJobId) return undefined;
    let active = true;
    const timer = window.setInterval(async () => {
      try {
        const updated = await adminService.getSystemBackupJob(activeJobId);
        if (!active) return;
        setJob(updated);
        if (updated.status !== 'running') {
          window.clearInterval(timer);
          if (updated.status === 'completed') toast.success(updated.message);
          else toast.error(updated.message);
          refresh();
        }
      } catch (requestError) {
        window.clearInterval(timer);
        toast.error(errorMessage(requestError));
      }
    }, 3000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [activeJobId, refresh]);

  const startBackup = async () => {
    setBusy(true);
    try {
      const started = await adminService.createSystemBackup();
      setJob(started);
      toast.info('Backup started. You can keep this page open to follow progress.');
    } catch (requestError) {
      toast.error(errorMessage(requestError));
    } finally {
      setBusy(false);
    }
  };

  const startRestore = async () => {
    const targetName = databaseName.trim();
    if (!selectedSnapshot || !/^restore_[a-z0-9_]{3,48}$/.test(targetName)) {
      toast.error('Choose a snapshot and use a new name starting with restore_.');
      return;
    }
    const accepted = await confirm(
      `Create a brand-new database named "${targetName}" and restore the selected database and media snapshot? Existing databases are never overwritten. The restore media bucket must be empty.`,
      { title: 'Restore to a new database', confirmLabel: 'Create and restore', tone: 'danger' },
    );
    if (!accepted) return;
    setBusy(true);
    try {
      const started = await adminService.createSystemRestore(selectedSnapshot, targetName);
      setJob(started);
      toast.info('Restore started. Do not use the target until the job completes.');
    } catch (requestError) {
      toast.error(errorMessage(requestError));
    } finally {
      setBusy(false);
    }
  };

  const backup = info?.backups || {};
  const database = info?.database || {};
  const requests = info?.requests || {};
  const process = info?.process || {};
  const readiness = [
    ['Database export tool', backup.pg_dump_available],
    ['Database restore tool', backup.pg_restore_available],
    ['Separate database backup bucket', backup.database_bucket_ready],
    ['Backup buckets confirmed private', backup.database_bucket_private_ack && backup.media_bucket_private_ack],
    ['Separate Aiven backup database credentials', backup.backup_admin_ready],
    ['Separate media backup bucket', backup.media_bucket_ready],
    ['New-database restore credentials', backup.restore_admin_ready],
    ['Empty restore media bucket configured', backup.restore_media_ready],
    ['Restore media bucket confirmed private', backup.restore_media_private_ack],
    ['Backup job migration applied', backup.job_table_ready],
    ['Safe isolated backup target configured', backup.backup_ready],
    ['New isolated restore targets configured', backup.restore_ready],
  ];

  return (
    <main className="h-full min-h-0 min-w-0 flex-1 overflow-y-auto p-3 font-mono text-[var(--text-primary)] sm:p-5">
      <div className="mx-auto w-full max-w-7xl space-y-5">
        <header className="flex flex-wrap items-end justify-between gap-4 border-b border-[var(--border)] pb-5">
          <div>
            <p className="mb-2 flex items-center gap-2 text-[10px] font-black uppercase tracking-widest text-[var(--accent)]">
              <ShieldCheck className="h-4 w-4" /> Admin operations
            </p>
            <h1 className="flex items-center gap-3 text-2xl font-black uppercase tracking-widest sm:text-3xl">
              <Server className="h-7 w-7" /> System information
            </h1>
            <p className="mt-2 text-xs text-[var(--text-secondary)]">Live backend, database, traffic, and backup readiness.</p>
          </div>
          <button type="button" onClick={refresh} disabled={loading} className="flex items-center gap-2 border border-[var(--border)] px-4 py-2 text-[10px] font-bold uppercase hover:border-[var(--accent)] disabled:opacity-50">
            <RefreshCcw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} /> Refresh
          </button>
        </header>

        {error && <section role="alert" className="border border-red-500/50 bg-red-950/30 p-4 text-sm text-red-200">{error}</section>}

        <section className="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
          <article className="border border-[var(--border)] bg-[var(--surface)] p-4">
            <p className="flex items-center gap-2 text-[10px] font-bold uppercase text-[var(--text-secondary)]"><Activity className="h-4 w-4" /> Backend</p>
            <p className="mt-3 text-lg font-black">{loading && !info ? 'Loading…' : `${Math.floor(Number(info?.uptime_seconds || 0) / 3600)}h ${Math.floor((Number(info?.uptime_seconds || 0) % 3600) / 60)}m`}</p>
            <p className="mt-1 text-[10px] text-[var(--text-secondary)]">{process.goroutines ?? '—'} goroutines · {formatBytes(process.memory_bytes)} allocated</p>
          </article>
          <article className="border border-[var(--border)] bg-[var(--surface)] p-4">
            <p className="flex items-center gap-2 text-[10px] font-bold uppercase text-[var(--text-secondary)]"><Activity className="h-4 w-4" /> Web client</p>
            <p className="mt-3 text-lg font-black">{info ? 'Connected' : 'Waiting for API'}</p>
            <p className="mt-1 break-all text-[10px] text-[var(--text-secondary)]">{window.location.host}{info?.generated_at ? ` · checked ${new Date(info.generated_at).toLocaleTimeString()}` : ''}</p>
          </article>
          <article className="border border-[var(--border)] bg-[var(--surface)] p-4">
            <p className="flex items-center gap-2 text-[10px] font-bold uppercase text-[var(--text-secondary)]"><Database className="h-4 w-4" /> Database</p>
            <p className={`mt-3 text-lg font-black ${database.healthy ? 'text-emerald-300' : 'text-red-300'}`}>{database.healthy ? 'Connected' : 'Unavailable'}</p>
            <p className="mt-1 text-[10px] text-[var(--text-secondary)]">{formatBytes(database.size_bytes)} · {database.active_connections ?? '—'} active connections</p>
          </article>
          <article className="border border-[var(--border)] bg-[var(--surface)] p-4">
            <p className="flex items-center gap-2 text-[10px] font-bold uppercase text-[var(--text-secondary)]"><Activity className="h-4 w-4" /> Traffic</p>
            <p className="mt-3 text-lg font-black">{requests.requests_last_minute ?? 0} / min</p>
            <p className="mt-1 text-[10px] text-[var(--text-secondary)]">{requests.in_flight ?? 0} in flight · {requests.requests_total ?? 0} since restart</p>
          </article>
          <article className="border border-[var(--border)] bg-[var(--surface)] p-4">
            <p className="flex items-center gap-2 text-[10px] font-bold uppercase text-[var(--text-secondary)]"><HardDrive className="h-4 w-4" /> Connection pool</p>
            <p className="mt-3 text-lg font-black">{database.pool?.in_use ?? 0} / {database.pool?.max_open || '∞'} max</p>
            <p className="mt-1 text-[10px] text-[var(--text-secondary)]">{database.pool?.idle ?? 0} idle · {database.pool?.wait_count ?? 0} cumulative waits</p>
          </article>
        </section>

        <section className="grid gap-4 xl:grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)]">
          <article className="border border-[var(--border)] bg-[var(--surface)] p-4 sm:p-5">
            <h2 className="text-sm font-black uppercase tracking-widest">Backup readiness</h2>
            <div className="mt-4 space-y-3">
              {readiness.map(([label, ready]) => (
                <div key={label} className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border)] pb-2">
                  <span className="text-xs">{label}</span>
                  <StatusValue ready={Boolean(ready)}>{ready ? 'Ready' : 'Needs configuration'}</StatusValue>
                </div>
              ))}
            </div>
            <div className="mt-4 flex flex-wrap gap-2">
              <button type="button" onClick={startBackup} disabled={busy || Boolean(job && job.status === 'running') || !backup.backup_ready} className="flex items-center gap-2 border border-[var(--accent)] px-4 py-2 text-[10px] font-bold uppercase text-[var(--accent)] hover:bg-[var(--accent)]/10 disabled:cursor-not-allowed disabled:opacity-40">
                {busy || (job?.kind === 'backup' && job.status === 'running') ? <Loader2 className="h-4 w-4 animate-spin" /> : <HardDrive className="h-4 w-4" />} Create backup
              </button>
            </div>
            <p className="mt-3 text-[10px] leading-relaxed text-[var(--text-secondary)]">Database exports and a versioned copy of uploaded media are stored in separate configured buckets. Database credentials are only read by the server.</p>
          </article>

          <article className="border border-[var(--border)] bg-[var(--surface)] p-4 sm:p-5">
            <h2 className="text-sm font-black uppercase tracking-widest">Backup history and restore</h2>
            <div className="mt-4 grid gap-2 sm:grid-cols-[minmax(0,1fr)_minmax(12rem,0.7fr)]">
              <select value={selectedSnapshot} onChange={(event) => setSelectedSnapshot(event.target.value)} className="min-w-0 border border-[var(--border)] bg-[var(--surface-strong)] px-3 py-2 text-xs">
                <option value="">Select a completed backup</option>
                {snapshots.map((snapshot) => (
                  <option value={snapshot.database_key} key={snapshot.id}>
                    {new Date(snapshot.created_at).toLocaleString()} · {snapshot.backup_database_name || 'database dump'} · {formatBytes(snapshot.database_size)} dump · {snapshot.media_objects} media
                  </option>
                ))}
              </select>
              <input value={databaseName} onChange={(event) => setDatabaseName(event.target.value)} placeholder="restore_newname" className="min-w-0 border border-[var(--border)] bg-[var(--surface-strong)] px-3 py-2 text-xs" />
            </div>
            {backupLoadError && <p className="mt-2 text-[10px] text-amber-300">{backupLoadError}</p>}
            <button type="button" onClick={startRestore} disabled={busy || !selectedSnapshot || !backup.restore_ready} className="mt-3 flex items-center gap-2 border border-amber-500/70 px-4 py-2 text-[10px] font-bold uppercase text-amber-300 hover:bg-amber-950/30 disabled:cursor-not-allowed disabled:opacity-40">
              {job?.kind === 'restore' && job.status === 'running' ? <Loader2 className="h-4 w-4 animate-spin" /> : <RotateCcw className="h-4 w-4" />} Restore into a new database
            </button>
            <p className="mt-3 text-[10px] leading-relaxed text-[var(--text-secondary)]">Restore never overwrites an existing database. It creates a new <code>restore_…</code> database and requires an empty, separate media bucket.</p>
            {job && (
              <div role="status" className={`mt-4 border p-3 text-xs ${job.status === 'failed' ? 'border-red-500/50 text-red-200' : job.status === 'completed' ? 'border-emerald-500/50 text-emerald-200' : 'border-[var(--border)] text-[var(--text-primary)]'}`}>
                <p className="flex items-center gap-2 font-bold uppercase"><span className="capitalize">{job.kind} · {job.status}</span>{job.status === 'running' && <Loader2 className="h-3 w-3 animate-spin" />}</p>
                <p className="mt-1">{job.message}</p>
                {job.restore_database_name && <p className="mt-1">Target: {job.restore_database_name}</p>}
                {job.backup_database_name && <p className="mt-1">Backup database: {job.backup_database_name}</p>}
              </div>
            )}
          </article>
        </section>

        {(info?.trusted_proxy_configured === false || !info?.trusted_country_code) && (
          <aside className="border border-amber-500/50 bg-amber-950/20 p-4 text-xs text-amber-200">
            Trusted proxy ranges: {info?.trusted_proxy_configured ? 'configured' : 'using the loopback default'} · country header for this admin request: {info?.trusted_country_code || 'not detected'}. Confirm the hosting proxy replaces/appends forwarded IP headers and supplies a trusted country header for reliable IP and country bans.
          </aside>
        )}
      </div>
    </main>
  );
}
