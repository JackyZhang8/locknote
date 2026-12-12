import { useEffect, useMemo, useRef, useState, type ChangeEvent, type DragEvent } from 'react';
import { useVirtualizer } from '@tanstack/react-virtual';
import { Check, Copy, Heart, Image as ImageIcon, Link2Off, Loader2, Plus, Trash2, X } from 'lucide-react';
import { flushEditor } from '../editorFlush';
import { useStore } from '../store';
import { useI18n } from '../i18n';
import { isAppError, translateAppError } from '../appError';
import { filterFavoriteImages, getImageGridColumnCount, toImageRows } from '../imageGrid';
import { attachmentMarkdown, fileToDataURL } from '../imageAttachments';
import { attachments } from '../../wailsjs/go/models';
import * as App from '../../wailsjs/go/main/App';

function formatBytes(size: number): string {
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / 1024 / 1024).toFixed(1)} MB`;
}

interface ImageCardProps {
  attachment: attachments.Attachment;
  deleting: boolean;
  onOpenPreview: (attachment: attachments.Attachment) => void;
  onToggleFavorite: (attachment: attachments.Attachment) => void;
  onCopyMarkdown: (attachment: attachments.Attachment) => void;
  onInsertIntoNote: (attachment: attachments.Attachment) => void;
  onDelete: (attachment: attachments.Attachment) => void;
}

function ImageCard({
  attachment,
  deleting,
  onOpenPreview,
  onToggleFavorite,
  onCopyMarkdown,
  onInsertIntoNote,
  onDelete,
}: ImageCardProps) {
  const { t, language } = useI18n();
  const [dataURL, setDataURL] = useState('');

  useEffect(() => {
    let cancelled = false;
    App.GetAttachmentThumbnailDataURL(attachment.id)
      .then((nextDataURL) => {
        if (!cancelled) {
          setDataURL(nextDataURL);
        }
      })
      .catch((error) => {
        console.error('Failed to load image preview:', error);
      });

    return () => {
      cancelled = true;
    };
  }, [attachment.id]);

  return (
    <div className="overflow-hidden rounded-md border border-gray-200 bg-white">
      <div
        className={`relative flex aspect-square items-center justify-center bg-gray-100 ${
          dataURL ? 'cursor-zoom-in' : ''
        }`}
        role={dataURL ? 'button' : undefined}
        tabIndex={dataURL ? 0 : -1}
        title={dataURL ? t.attachments.openPreview : undefined}
        onClick={() => {
          if (dataURL) {
            onOpenPreview(attachment);
          }
        }}
        onKeyDown={(event) => {
          if (!dataURL || (event.key !== 'Enter' && event.key !== ' ')) return;
          event.preventDefault();
          onOpenPreview(attachment);
        }}
      >
        {dataURL ? (
          <img
            src={dataURL}
            alt={attachment.originalName}
            className="h-full w-full object-cover"
            draggable
            loading="lazy"
            onDragStart={(event) => {
              event.dataTransfer.setData('text/plain', attachmentMarkdown(attachment));
            }}
          />
        ) : (
          <Loader2 className="h-4 w-4 animate-spin text-gray-400" />
        )}
        <button
          type="button"
          onClick={(event) => {
            event.stopPropagation();
            onToggleFavorite(attachment);
          }}
          className={`absolute right-2 top-2 rounded-full border p-1.5 shadow-sm transition-colors ${
            attachment.favorite
              ? 'border-red-100 bg-red-50 text-red-500 hover:bg-red-100'
              : 'border-gray-200 bg-white/90 text-gray-500 hover:bg-white'
          }`}
          title={attachment.favorite ? t.attachments.unfavorite : t.attachments.favorite}
          aria-pressed={attachment.favorite}
        >
          <Heart className={`h-3.5 w-3.5 ${attachment.favorite ? 'fill-current' : ''}`} />
        </button>
      </div>
      <div className="space-y-2 p-2">
        <div className="min-w-0">
          <div className="truncate text-xs font-medium text-gray-900" title={attachment.originalName}>
            {attachment.originalName}
          </div>
          <div className="mt-1 flex items-center justify-between gap-2 text-[11px] text-gray-400">
            <span>{formatBytes(attachment.size)}</span>
            <span>{new Date(attachment.createdAt).toLocaleDateString(language)}</span>
          </div>
        </div>
        <div className="flex items-center justify-between gap-1">
          <span className="truncate text-[11px] text-gray-400">{t.attachments.encrypted}</span>
          <div className="flex items-center gap-1">
            <button
              onClick={() => onCopyMarkdown(attachment)}
              className="rounded-md border border-gray-200 p-1.5 text-gray-500 hover:bg-gray-50"
              title={t.attachments.copyMarkdown}
            >
              <Copy className="h-3.5 w-3.5" />
            </button>
            <button
              onClick={() => onInsertIntoNote(attachment)}
              className="rounded-md border border-primary-100 p-1.5 text-accent hover:bg-primary-50"
              title={t.attachments.insertIntoNote}
            >
              <Plus className="h-3.5 w-3.5" />
            </button>
            <button
              onClick={() => onDelete(attachment)}
              disabled={deleting}
              className="rounded-md border border-red-100 p-1.5 text-red-500 hover:bg-red-50 disabled:opacity-50"
              title={t.common.delete}
            >
              {deleting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Trash2 className="h-3.5 w-3.5" />}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

export function ImageManager() {
  const { selectedNoteId, setCurrentView, setSelectedNote, setSelectedNoteId } = useStore();
  const { t } = useI18n();
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const scrollContainerRef = useRef<HTMLDivElement | null>(null);

  const [items, setItems] = useState<attachments.Attachment[]>([]);
  const [previewDataURL, setPreviewDataURL] = useState('');
  const [containerWidth, setContainerWidth] = useState(0);
  const [loading, setLoading] = useState(true);
  const [importing, setImporting] = useState(false);
  const [dragActive, setDragActive] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [confirmDeleteAttachment, setConfirmDeleteAttachment] = useState<attachments.Attachment | null>(null);
  const [previewAttachment, setPreviewAttachment] = useState<attachments.Attachment | null>(null);
  const [showFavoritesOnly, setShowFavoritesOnly] = useState(false);
  const [message, setMessage] = useState('');
  const [unused, setUnused] = useState<Set<string> | null>(null);
  const visibleItems = useMemo(() => unused ? items.filter(item => unused.has(item.id)) : filterFavoriteImages(items, showFavoritesOnly), [items, showFavoritesOnly, unused]);
  const toggleUnused = async () => {
    if (unused) return setUnused(null);
    setLoading(true);
    setMessage('');
    try {
      await flushEditor();
      const result = await App.UnusedImages();
      setUnused(new Set(result));
      setShowFavoritesOnly(false);
    } catch (error) {
      setMessage(`${t.common.error}: ${translateAppError(error, t)}`);
    } finally {
      setLoading(false);
    }
  };
  const columnCount = getImageGridColumnCount(containerWidth);
  const rows = useMemo(() => toImageRows(visibleItems, columnCount), [columnCount, visibleItems]);
  useEffect(() => {
    setPreviewDataURL('');
    if (!previewAttachment) return;
    let active = true;
    App.GetAttachmentDataURL(previewAttachment.id).then(url => {
      if (active) setPreviewDataURL(url);
    }).catch(() => {
      if (!active) return;
      setPreviewAttachment(null);
      setMessage(t.common.error);
    });
    return () => { active = false; };
  }, [previewAttachment, t.common.error]);
  const rowVirtualizer = useVirtualizer({
    count: rows.length,
    getScrollElement: () => scrollContainerRef.current,
    estimateSize: () => 164,
    overscan: 6,
  });

  const loadImages = async () => {
    setLoading(true);
    try {
      const nextItems = await App.ListAttachments();
      setUnused(null);
      setItems(nextItems || []);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadImages().catch((error) => {
      console.error('Failed to list images:', error);
      setLoading(false);
    });
  }, []);

  useEffect(() => {
    if (!previewAttachment) return;

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setPreviewAttachment(null);
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => {
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [previewAttachment]);

  useEffect(() => {
    const element = scrollContainerRef.current;
    if (!element) return;

    const updateWidth = () => {
      setContainerWidth(element.clientWidth);
    };
    updateWidth();

    const observer = new ResizeObserver(updateWidth);
    observer.observe(element);
    return () => {
      observer.disconnect();
    };
  }, []);

  const importFiles = async (files: File[]) => {
    const imageFiles = files.filter((file) => file.type.startsWith('image/'));
    if (imageFiles.length === 0) return;

    setImporting(true);
    setMessage('');
    try {
      for (const file of imageFiles) {
        const dataURL = await fileToDataURL(file);
        await App.CreateImageFromDataURL('', file.name, dataURL);
      }
      await loadImages();
    } catch (error) {
      console.error('Failed to import images:', error);
      setMessage(`${t.common.error}：${translateAppError(error, t)}`);
    } finally {
      setImporting(false);
    }
  };

  const handleFileChange = (event: ChangeEvent<HTMLInputElement>) => {
    const files = Array.from(event.target.files || []);
    event.target.value = '';
    importFiles(files);
  };

  const handleDrop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault();
    setDragActive(false);
    importFiles(Array.from(event.dataTransfer.files));
  };

  const handleCopyMarkdown = async (attachment: attachments.Attachment) => {
    await navigator.clipboard.writeText(attachmentMarkdown(attachment));
    setMessage(t.attachments.copied);
  };

  const handleInsertIntoSelectedNote = async (attachment: attachments.Attachment) => {
    if (!selectedNoteId) {
      setMessage(t.attachments.noSelectedNote);
      return;
    }

    await flushEditor();
    const note = await App.GetNote(selectedNoteId);
    const markdown = attachmentMarkdown(attachment);
    const prefix = note.content && !note.content.endsWith('\n') ? '\n' : '';
    const updated = await App.UpdateNote(note.id, note.title, `${note.content}${prefix}${markdown}\n`, note.revision ?? '');
    await App.AttachAttachmentToNote(note.id, attachment.id);
    setSelectedNoteId(note.id);
    setSelectedNote(updated);
    setCurrentView('notes');
    setMessage(t.attachments.inserted);
  };

  const handleRequestDelete = (attachment: attachments.Attachment) => {
    setConfirmDeleteAttachment(attachment);
  };

  const handleOpenPreview = (attachment: attachments.Attachment) => {
    setPreviewAttachment(attachment);
  };

  const handleToggleFavorite = async (attachment: attachments.Attachment) => {
    const nextFavorite = !attachment.favorite;
    setItems((current) =>
      current.map((item) => (item.id === attachment.id ? { ...item, favorite: nextFavorite } : item)),
    );
    try {
      await App.SetAttachmentFavorite(attachment.id, !attachment.favorite);
    } catch (error) {
      console.error('Failed to update image favorite:', error);
      setItems((current) =>
        current.map((item) => (item.id === attachment.id ? { ...item, favorite: attachment.favorite } : item)),
      );
      setMessage(`${t.common.error}：${translateAppError(error, t)}`);
    }
  };

  const handleConfirmDelete = async () => {
    const attachment = confirmDeleteAttachment;
    if (!attachment) return;

    setConfirmDeleteAttachment(null);
    setDeletingId(attachment.id);
    try {
      await App.SoftDeleteAttachment(attachment.id);
      setItems((current) => current.filter((item) => item.id !== attachment.id));
      setPreviewAttachment((current) => (current?.id === attachment.id ? null : current));
      setMessage(t.attachments.movedToTrash);
    } catch (error) {
      console.error('Failed to delete image:', error);
      setMessage(`${t.common.error}：${translateAppError(error, t)}`);
    } finally {
      setDeletingId(null);
    }
  };

  return (
    <div className="relative flex-1 overflow-hidden bg-gray-50 flex flex-col">
      <div className="border-b border-gray-200 bg-white px-6 py-4">
        <div className="flex items-center justify-between gap-4">
          <div>
            <h1 className="text-xl font-semibold text-gray-900">{t.attachments.title}</h1>
            <p className="mt-1 text-sm text-gray-500">{t.attachments.subtitle}</p>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={toggleUnused}
              disabled={loading || importing}
              aria-pressed={!!unused}
              title={t.attachments.unused}
              aria-label={t.attachments.unused}
              className="inline-flex h-9 w-9 items-center justify-center rounded-lg border text-gray-500 hover:bg-gray-50 aria-pressed:bg-primary-100 aria-pressed:text-accent disabled:opacity-50"
            >
              <Link2Off size={16} />
            </button>
            <button type="button" disabled={loading}
              onClick={() => { setUnused(null); setShowFavoritesOnly((current) => !current); }}
              className={`inline-flex h-9 w-9 items-center justify-center rounded-lg border transition-colors ${
                showFavoritesOnly
                  ? 'border-red-100 bg-red-50 text-red-500 hover:bg-red-100'
                  : 'border-gray-200 bg-white text-gray-500 hover:bg-gray-50'
              }`}
              title={showFavoritesOnly ? t.attachments.showAllImages : t.attachments.showFavoritesOnly}
              aria-pressed={showFavoritesOnly}
            >
              <Heart className={`h-4 w-4 ${showFavoritesOnly ? 'fill-current' : ''}`} />
            </button>
            <button
              onClick={() => fileInputRef.current?.click()}
              className="inline-flex items-center gap-2 rounded-lg bg-accent px-4 py-2 text-sm font-medium text-white hover:bg-primary-600 disabled:opacity-50"
              disabled={importing}
            >
              {importing ? <Loader2 className="h-4 w-4 animate-spin" /> : <Plus className="h-4 w-4" />}
              {t.attachments.add}
            </button>
          </div>
          <input
            ref={fileInputRef}
            type="file"
            accept="image/png,image/jpeg,image/webp,image/gif"
            multiple
            className="hidden"
            onChange={handleFileChange}
          />
        </div>
      </div>

      <div className="border-b border-gray-200 bg-gray-50 px-6 py-4">
        <div
          onDrop={handleDrop}
          onDragOver={(event) => event.preventDefault()}
          onDragEnter={() => setDragActive(true)}
          onDragLeave={() => setDragActive(false)}
          className={`flex min-h-[5rem] flex-col items-center justify-center rounded-lg border-2 border-dashed bg-white px-4 text-center transition-colors ${
            dragActive ? 'border-accent bg-primary-50' : 'border-gray-200'
          }`}
        >
          <ImageIcon className="mb-1.5 h-6 w-6 text-gray-400" />
          <div className="text-sm font-medium text-gray-700">{t.attachments.dropTitle}</div>
          <div className="mt-1 text-xs text-gray-400">{t.attachments.dropDesc}</div>
        </div>

        {message && (
          <div className="mt-3 flex items-center gap-2 rounded-lg border border-primary-100 bg-white px-4 py-2 text-sm text-gray-600">
            <Check className="h-4 w-4 text-accent" />
            {message}
          </div>
        )}
      </div>

      <div ref={scrollContainerRef} className="flex-1 overflow-y-auto px-6 py-4">
        {loading ? (
          <div className="flex h-64 items-center justify-center text-gray-400">
            <Loader2 className="h-6 w-6 animate-spin" />
          </div>
        ) : items.length === 0 ? (
          <div className="flex h-64 flex-col items-center justify-center rounded-lg border border-gray-200 bg-white text-gray-400">
            <ImageIcon className="mb-3 h-10 w-10 opacity-60" />
            <div>{t.attachments.empty}</div>
          </div>
        ) : visibleItems.length === 0 ? (
          <div className="flex h-64 flex-col items-center justify-center rounded-lg border border-gray-200 bg-white text-gray-400">
            <Heart className="mb-3 h-10 w-10 opacity-60" />
            <div>{unused ? t.attachments.unusedEmpty : t.attachments.favoritesEmpty}</div>
          </div>
        ) : (
          <div className="relative w-full" style={{ height: `${rowVirtualizer.getTotalSize()}px` }}>
            {rowVirtualizer.getVirtualItems().map((virtualRow) => (
              <div
                key={virtualRow.key}
                className="absolute left-0 top-0 grid w-full gap-3"
                style={{
                  gridTemplateColumns: `repeat(${columnCount}, minmax(0, 1fr))`,
                  transform: `translateY(${virtualRow.start}px)`,
                }}
              >
                {(rows[virtualRow.index] || []).map((attachment) => (
                  <ImageCard
                    key={attachment.id}
                    attachment={attachment}
                    deleting={deletingId === attachment.id}
                    onOpenPreview={handleOpenPreview}
                    onToggleFavorite={handleToggleFavorite}
                    onCopyMarkdown={handleCopyMarkdown}
                    onInsertIntoNote={item => void handleInsertIntoSelectedNote(item).catch(error =>
                      setMessage(isAppError(error, 'EDIT_CONFLICT') ? t.editor.conflictPending : `${t.common.error}: ${translateAppError(error, t)}`))}
                    onDelete={handleRequestDelete}
                  />
                ))}
                {Array.from({ length: columnCount - (rows[virtualRow.index]?.length || 0) }).map((_, index) => (
                  <div key={`placeholder-${index}`} />
                ))}
              </div>
            ))}
          </div>
        )}
      </div>

      {previewAttachment && previewDataURL && (
        <div
          className="absolute inset-0 z-40 flex items-center justify-center bg-black/80 p-4"
          onClick={() => setPreviewAttachment(null)}
        >
          <button
            type="button"
            className="absolute right-4 top-4 rounded-full bg-white/90 p-2 text-gray-700 shadow-lg transition-colors hover:bg-white"
            onClick={() => setPreviewAttachment(null)}
            title={t.common.close}
          >
            <X className="h-5 w-5" />
          </button>
          <div className="max-h-full max-w-full" onClick={(event) => event.stopPropagation()}>
            <img
              src={previewDataURL}
              alt={previewAttachment.originalName}
              className="max-h-[86vh] max-w-[92vw] object-contain shadow-2xl"
            />
            <div className="mt-3 max-w-[92vw] truncate text-center text-sm text-white/90">
              {previewAttachment.originalName}
            </div>
          </div>
        </div>
      )}

      {confirmDeleteAttachment && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/30 px-4"
          onClick={() => setConfirmDeleteAttachment(null)}
        >
          <div
            className="w-full max-w-sm rounded-xl border border-gray-200 bg-white p-5 shadow-xl"
            onClick={(event) => event.stopPropagation()}
          >
            <div className="flex items-start gap-3">
              <div className="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-xl bg-red-50 text-red-500">
                <Trash2 className="h-5 w-5" />
              </div>
              <div className="min-w-0">
                <div className="text-base font-semibold text-gray-900">{t.attachments.deleteTitle}</div>
                <div className="mt-1 text-sm text-gray-600">{t.attachments.deleteDesc}</div>
                <div className="mt-3 truncate rounded-lg bg-gray-50 px-3 py-2 text-sm text-gray-500">
                  {confirmDeleteAttachment.originalName}
                </div>
              </div>
            </div>
            <div className="mt-5 flex justify-end gap-2">
              <button
                type="button"
                className="rounded-lg border border-gray-200 px-3 py-2 text-sm font-medium text-gray-600 transition-colors hover:bg-gray-50"
                onClick={() => setConfirmDeleteAttachment(null)}
              >
                {t.common.cancel}
              </button>
              <button
                type="button"
                className="rounded-lg bg-red-500 px-3 py-2 text-sm font-medium text-white transition-colors hover:bg-red-600"
                onClick={handleConfirmDelete}
              >
                {t.common.delete}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
