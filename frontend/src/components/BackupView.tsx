import { useState, useEffect } from 'react';
import { Download, Upload, FileText, AlertCircle, Check, Key, ShieldCheck, Trash2 } from 'lucide-react';
import { useStore } from '../store';
import { flushEditor } from '../editorFlush';
import { formatMessage, useI18n } from '../i18n';
import { translateAppError } from '../appError';
import * as App from '../../wailsjs/go/main/App';
import { EventsOn } from '../../wailsjs/runtime/runtime';

interface BackupViewProps {
  embedded?: boolean;
}

export function BackupView({ embedded = false }: BackupViewProps) {
  const { setNotes } = useStore();
  const { t } = useI18n();
  const [loading, setLoading] = useState<string | null>(null);
  const [processed, setProcessed] = useState(0);
  useEffect(() => {
    setProcessed(0);
    if (loading !== 'backup' && loading !== 'health') return;
    return EventsOn('maintenance:progress', (action: string, count: number) => {
      if (action === loading) setProcessed(count);
    });
  }, [loading]);
  const [message, setMessage] = useState<{ type: 'success' | 'error'; text: string } | null>(null);
  const [showRestoreConfirm, setShowRestoreConfirm] = useState(false);
  const [showImportDialog, setShowImportDialog] = useState(false);
  const [importKey, setImportKey] = useState('');
  const [daily, setDaily] = useState<boolean | null>(null);
  const [events, setEvents] = useState<Awaited<ReturnType<typeof App.Diagnostics>>>([]);
  const [expanded, setExpanded] = useState(false);
  const labels: Record<string, string> = { ...t.backup, daily: t.backup.dailyLabel };
  useEffect(() => {
    if (!expanded || loading) return;
    let active = true;
    App.Diagnostics(false).then(rows => { if (active) setEvents(rows.reverse()); })
      .catch(() => { if (active) setMessage({ type: 'error', text: t.common.error }); });
    return () => { active = false; };
  }, [expanded, loading, t.common.error]);
  useEffect(() => {
    App.AutomaticBackupEnabled().then(setDaily).catch(() => setMessage({ type: 'error', text: t.common.error }));
  }, [t.common.error]);

  const toggleDaily = async (enabled: boolean) => {
    setLoading('daily');
    setMessage(null);
    try {
      await App.SetAutomaticBackup(enabled);
      setDaily(enabled);
      if (enabled) await App.RunAutomaticBackup();
    } catch {
      setMessage({ type: 'error', text: `${t.backup.daily}: ${t.common.error}` });
    } finally {
      setLoading(null);
    }
  };

  useEffect(() => {
    if (!showRestoreConfirm) return;

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setShowRestoreConfirm(false);
      }
    };

    document.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('keydown', handleKeyDown);
    };
  }, [showRestoreConfirm]);

  const cleanupThumbnails = async () => {
    setLoading('thumbnails');
    setMessage(null);
    try {
      const count = await App.OrphanThumbnails(false);
      if (count && !window.confirm(formatMessage(t.backup.cleanConfirm, { count }))) return;
      const removed = count ? await App.OrphanThumbnails(true) : 0;
      setMessage({ type: 'success', text: formatMessage(t.backup.cleaned, { count: removed }) });
    } catch (error) {
      setMessage({ type: 'error', text: translateAppError(error, t) });
    } finally {
      setLoading(null);
    }
  };

  const maintainDatabase = async () => {
    setLoading('compact');
    setMessage(null);
    try {
      await flushEditor();
      const free = await App.MaintainDatabase(false);
      const report = (bytes: number) => formatMessage(t.backup.freePages, { count: Math.ceil(bytes / 1024) });
      if (!free || !window.confirm(`${report(free)}\n${t.backup.compactConfirm}`)) {
        setMessage({ type: 'success', text: report(free) });
        return;
      }
      const remaining = await App.MaintainDatabase(true);
      setMessage({ type: 'success', text: `${t.common.success} · ${report(remaining)}` });
    } catch (error) {
      setMessage({ type: 'error', text: translateAppError(error, t) });
    } finally {
      setLoading(null);
    }
  };

  const checkHealth = async () => {
    setLoading('health');
    setMessage(null);
    try {
      await flushEditor();
      const report = await App.CheckHealth();
      const ok = report.databaseOK && !report.missing && !report.damaged && !report.brokenLinks;
      const database = report.databaseOK ? t.common.success : t.common.error;
      setMessage({ type: ok ? 'success' : 'error', text: formatMessage(t.backup.healthResult, {
        database, notes: report.notes, history: report.history, images: report.images,
        missing: report.missing, damaged: report.damaged, broken: report.brokenLinks,
      }) });
    } catch (error) {
      setMessage({ type: 'error', text: `${t.common.error}: ${translateAppError(error, t)}` });
    } finally {
      setLoading(null);
    }
  };

  const handleBackup = async () => {
    setLoading('backup');
    setMessage(null);

    try {
      await flushEditor();
      const path = await App.CreateBackup();
      if (path) {
        setMessage({ type: 'success', text: `${t.backup.backupSuccess}：${path}` });
      }
    } catch (error) {
      setMessage({ type: 'error', text: `${t.backup.backupFailed}：${translateAppError(error, t)}` });
    } finally {
      setLoading(null);
    }
  };

  const handleRestoreClick = () => {
    setShowRestoreConfirm(true);
  };

  const handleConfirmRestore = async () => {
    setShowRestoreConfirm(false);
    setLoading('restore');
    setMessage(null);

    try {
      await flushEditor();
      if (!await App.RestoreBackup()) return;
      useStore.setState({ selectedNote: null, selectedNoteId: null, selectedNoteIds: [] });
      const notesList = await App.ListNotes();
      setNotes(notesList || []);
      setMessage({ type: 'success', text: t.backup.restoreSuccess });
    } catch (error) {
      setMessage({ type: 'error', text: `${t.backup.restoreFailed}：${translateAppError(error, t)}` });
    } finally {
      setLoading(null);
    }
  };

  const handleImport = async () => {
    setLoading('import');
    setMessage(null);

    try {
      const note = await App.ImportMarkdown();
      if (note) {
        const notesList = await App.ListNotes();
        setNotes(notesList || []);
        setMessage({ type: 'success', text: `${t.backup.importSuccess}：${note.title}` });
      }
    } catch (error) {
      setMessage({ type: 'error', text: `${t.backup.importFailed}：${translateAppError(error, t)}` });
    } finally {
      setLoading(null);
    }
  };

  const handleImportWithKey = async () => {
    if (!importKey.trim()) {
      setMessage({ type: 'error', text: t.backup.dataKeyRequired });
      return;
    }

    setShowImportDialog(false);
    setLoading('importWithKey');
    setMessage(null);

    try {
      const count = await App.ImportBackupWithKey(importKey.trim());
      if (count > 0) {
        const notesList = await App.ListNotes();
        setNotes(notesList || []);
        setMessage({ type: 'success', text: formatMessage(t.backup.importedCount, { count }) });
      }
    } catch (error) {
      await App.ListNotes().then(notes => setNotes(notes || [])).catch(console.error);
      setMessage({ type: 'error', text: `${t.backup.importFailed}：${translateAppError(error, t)}` });
    } finally {
      setLoading(null);
      setImportKey('');
    }
  };

  return (
    <div className={embedded ? 'bg-white' : 'flex-1 flex flex-col bg-white'}>
      {!embedded && (
        <div className="p-6 border-b border-gray-100">
          <h2 className="text-xl font-semibold text-gray-800">{t.backup.title}</h2>
          <p className="text-sm text-gray-500 mt-1">{t.backup.subtitle}</p>
          <p className="mt-2 text-sm text-gray-500">{t.backup.securityHint}</p>
        </div>
      )}

      <div className={embedded ? '' : 'flex-1 overflow-y-auto p-6'}>
        <div className="mb-4 flex flex-wrap items-center justify-end gap-3 border-b border-gray-200 pb-3">
          <button type="button" onClick={cleanupThumbnails} disabled={loading !== null} className="text-sm text-accent disabled:opacity-50">
            {loading === 'thumbnails' ? t.common.loading : t.backup.cleanThumbnails}
          </button>
          <button type="button" onClick={maintainDatabase} disabled={loading !== null} className="text-sm text-accent disabled:opacity-50">
            {loading === 'compact' ? t.common.loading : t.backup.compact}
          </button>
          <button type="button" onClick={checkHealth} disabled={loading !== null}
            className="inline-flex items-center gap-2 text-sm text-accent disabled:opacity-50">
            <ShieldCheck size={16} />{loading === 'health' ? t.common.loading : t.backup.health}
          </button>
        </div>
        {(loading === 'backup' || loading === 'health') && processed > 0 && (
          <p role="status" className="mb-3 text-sm text-gray-600">
            {formatMessage(t.backup.processed, { count: processed })}
          </p>
        )}
        {message && (
          <div
            role="status"
            className={`mb-6 p-4 rounded-xl flex items-start gap-3 ${
              message.type === 'success'
                ? 'bg-green-50 border border-green-200'
                : 'bg-red-50 border border-red-200'
            }`}
          >
            {message.type === 'success' ? (
              <Check className="w-5 h-5 text-green-600 flex-shrink-0 mt-0.5" />
            ) : (
              <AlertCircle className="w-5 h-5 text-red-600 flex-shrink-0 mt-0.5" />
            )}
            <p className={message.type === 'success' ? 'text-green-700' : 'text-red-700'}>
              {message.text}
            </p>
          </div>
        )}

        <details className="mb-4 text-sm text-gray-600" onToggle={event => setExpanded(event.currentTarget.open)}>
          <summary className="cursor-pointer">{t.backup.diagnostics}</summary>
          <div className="mt-2 max-h-44 overflow-auto">
            {!events.length && t.common.noData}
            {events.map((entry, index) => (
              <div className="flex flex-wrap gap-3 py-1" key={index}>
                <time>{new Date(entry.at).toLocaleString()}</time>
                <span>{labels[entry.action]}</span>
                <span className={entry.ok ? 'text-green-700' : 'text-red-700'}>{entry.ok ? t.common.success : t.common.error}</span>
              </div>
            ))}
          </div>
          {!!events.length && <button className="flex items-center gap-1 mt-2" disabled={!!loading}
            onClick={() => App.Diagnostics(true).then(setEvents).catch(() => setMessage({ type: 'error', text: t.common.error }))}>
            <Trash2 size={14} />{t.common.clear}
          </button>}
        </details>
        <div className="grid gap-6 md:grid-cols-2">
          <div className="p-6 border border-gray-200 rounded-xl">
            <div className="flex items-center gap-3 mb-4">
              <div className="w-12 h-12 bg-primary-100 rounded-xl flex items-center justify-center">
                <Download className="w-6 h-6 text-accent" />
              </div>
              <div>
                <h3 className="font-semibold text-gray-800">{t.backup.createBackup}</h3>
                <p className="text-sm text-gray-500">{t.backup.createBackupDesc}</p>
              </div>
            </div>
            <label className="flex gap-2 items-start text-sm text-gray-600 mb-4">
              <input type="checkbox" className="mt-1" checked={daily === true} disabled={daily === null || loading !== null}
                onChange={event => void toggleDaily(event.target.checked)} />
              {t.backup.daily}
            </label>
            <button
              onClick={handleBackup}
              disabled={loading !== null}
              className="w-full py-3 bg-accent text-white rounded-lg font-medium hover:bg-primary-600 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
            >
              {loading === 'backup' ? t.common.loading : t.backup.createBackup}
            </button>
          </div>

          <div className="p-6 border border-gray-200 rounded-xl">
            <div className="flex items-center gap-3 mb-4">
              <div className="w-12 h-12 bg-primary-100 rounded-xl flex items-center justify-center">
                <Upload className="w-6 h-6 text-accent" />
              </div>
              <div>
                <h3 className="font-semibold text-gray-800">{t.backup.restoreBackup}</h3>
                <p className="text-sm text-gray-500">{t.backup.restoreBackupDesc}</p>
              </div>
            </div>
            <p className="text-sm text-gray-600 mb-4">
              {t.backup.restoreBackupDesc}
            </p>
            <button
              onClick={handleRestoreClick}
              disabled={loading !== null}
              className="w-full py-3 bg-accent text-white rounded-lg font-medium hover:bg-primary-600 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
            >
              {loading === 'restore' ? t.common.loading : t.backup.restoreBackup}
            </button>
          </div>

          <div className="p-6 border border-gray-200 rounded-xl">
            <div className="flex items-center gap-3 mb-4">
              <div className="w-12 h-12 bg-primary-100 rounded-xl flex items-center justify-center">
                <FileText className="w-6 h-6 text-accent" />
              </div>
              <div>
                <h3 className="font-semibold text-gray-800">{t.backup.importMarkdown}</h3>
                <p className="text-sm text-gray-500">{t.backup.importMarkdownDesc}</p>
              </div>
            </div>
            <p className="text-sm text-gray-600 mb-4">
              {t.backup.importMarkdownDesc}
            </p>
            <button
              onClick={handleImport}
              disabled={loading !== null}
              className="w-full py-3 bg-accent text-white rounded-lg font-medium hover:bg-primary-600 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
            >
              {loading === 'import' ? t.common.loading : t.backup.importMarkdown}
            </button>
          </div>

          <div className="p-6 border border-gray-200 rounded-xl">
            <div className="flex items-center gap-3 mb-4">
              <div className="w-12 h-12 bg-primary-100 rounded-xl flex items-center justify-center">
                <Key className="w-6 h-6 text-accent" />
              </div>
              <div>
                <h3 className="font-semibold text-gray-800">{t.backup.importBackup}</h3>
                <p className="text-sm text-gray-500">{t.backup.importBackupDesc}</p>
              </div>
            </div>
            <p className="text-sm text-gray-600 mb-4">
              {t.backup.importBackupDesc}
            </p>
            <button
              onClick={() => setShowImportDialog(true)}
              disabled={loading !== null}
              className="w-full py-3 bg-accent text-white rounded-lg font-medium hover:bg-primary-600 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
            >
              {loading === 'importWithKey' ? t.common.loading : t.backup.importBackup}
            </button>
          </div>
        </div>

        <div className="mt-8 p-4 bg-yellow-50 border border-yellow-200 rounded-xl">
          <h4 className="font-medium text-yellow-800 mb-2">{t.backup.securityTipTitle}</h4>
          <ul className="text-sm text-yellow-700 space-y-1">
            <li>{t.backup.securityTip1}</li>
            <li>{t.backup.securityTip2}</li>
            <li>{t.backup.securityTip3}</li>
          </ul>
        </div>
      </div>

      {showRestoreConfirm && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/30"
          onClick={() => setShowRestoreConfirm(false)}
        >
          <div
            className="w-[360px] bg-white rounded-xl shadow-xl border border-gray-200 p-4"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="text-sm font-semibold text-gray-900">{t.backup.restoreBackup}</div>
            <div className="mt-2 text-sm text-gray-600">{t.backup.restoreBackupDesc}</div>
            <div className="mt-4 flex justify-end gap-2">
              <button
                className="px-3 py-2 text-sm rounded-lg border border-gray-200 hover:bg-gray-50"
                onClick={() => setShowRestoreConfirm(false)}
              >
                {t.common.cancel}
              </button>
              <button
                className="px-3 py-2 text-sm rounded-lg bg-accent text-white hover:bg-primary-600"
                onClick={handleConfirmRestore}
              >
                {t.common.confirm}
              </button>
            </div>
          </div>
        </div>
      )}

      {showImportDialog && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/30"
          onClick={() => { setShowImportDialog(false); setImportKey(''); }}
        >
          <div
            className="w-[420px] bg-white rounded-xl shadow-xl border border-gray-200 p-4"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="text-sm font-semibold text-gray-900">{t.backup.importBackup}</div>
            <div className="mt-2 text-sm text-gray-600">{t.backup.dataKeyTip}</div>
            <div className="mt-4">
              <input
                type="text"
                value={importKey}
                onChange={(e) => setImportKey(e.target.value)}
                placeholder={t.backup.dataKeyPlaceholder}
                className="w-full px-3 py-2 border border-gray-200 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-accent/50 font-mono"
                autoFocus
              />
            </div>
            <div className="mt-4 flex justify-end gap-2">
              <button
                className="px-3 py-2 text-sm rounded-lg border border-gray-200 hover:bg-gray-50"
                onClick={() => { setShowImportDialog(false); setImportKey(''); }}
              >
                {t.common.cancel}
              </button>
              <button
                className="px-3 py-2 text-sm rounded-lg bg-accent text-white hover:bg-primary-600"
                onClick={handleImportWithKey}
              >
                {t.common.confirm}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
