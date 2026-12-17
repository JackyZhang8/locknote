import { useState, useEffect, useRef } from 'react';
import { Search, X, Loader2, Folder } from 'lucide-react';
import { useVirtualizer } from '@tanstack/react-virtual';
import { nextResultIndex } from '../resultNavigation';
import { shortcutLabel, shortcuts } from '../shortcuts';
import { useStore } from '../store';
import { formatMessage, useI18n } from '../i18n';
import { translateAppError } from '../appError';
import { TagsPanel } from './TagsView';
import { notes as notesModel } from '../../wailsjs/go/models';
import * as App from '../../wailsjs/go/main/App';
import { EventsOn } from '../../wailsjs/runtime/runtime';

let requestSequence = 0;

export function SearchView() {
  const {
    notebooks,
    searchQuery,
    setSearchQuery,
    searchResults,
    setSearchResults,
    isSearching,
    setIsSearching,
    searchProgress,
    setSearchProgress,
    setCurrentView,
    setSelectedNoteId,
    setSelectedNotebookId,
    expandNotebook,
  } = useStore();

  const { t } = useI18n();

  const [localQuery, setLocalQuery] = useState(searchQuery);
  const [failure, setFailure] = useState<{ error: unknown } | null>(null);
  const [active, setActive] = useState(-1);
  const searchRef = useRef<HTMLInputElement>(null);
  const listContainerRef = useRef<HTMLDivElement>(null);
  const activeRequest = useRef('');

  const handleCancel = () => {
    const id = activeRequest.current;
    activeRequest.current = '';
    if (id) {
      void App.CancelSearch(id).catch(() => {});
      setSearchResults([]);
      setSearchQuery('');
    }
    setIsSearching(false);
  };

  useEffect(() => {
    searchRef.current?.focus();
    const off = EventsOn('search:batch', (id: string, done: number, total: number, batch: notesModel.Note[]) => {
      if (activeRequest.current !== id || !useStore.getState().isUnlocked) return;
      setSearchProgress(Math.floor(done * 100 / total));
      if (batch.length) setSearchResults(useStore.getState().searchResults.concat(batch));
    });
    return () => { off(); handleCancel(); };
  }, []);

  const handleSearch = async () => {
    if (activeRequest.current) return;
    setActive(-1);
    searchRef.current?.focus();
    setFailure(null);
    if (!localQuery.trim()) {
      setSearchQuery('');
      handleCancel();
      setSearchResults([]);
      return;
    }

    setIsSearching(true);
    setSearchResults([]);
    setSearchQuery(localQuery);
    setSearchProgress(0);
    const id = String(++requestSequence);
    activeRequest.current = id;

    try {
      const results = await App.SearchNotes(localQuery.trim(), id);
      if (activeRequest.current === id) {
        setSearchResults(results || []);
        setSearchQuery(localQuery);
      }
    } catch (error) {
      if (activeRequest.current !== id) return;
      activeRequest.current = '';
      setSearchResults([]);
      setSearchQuery('');
      setSearchProgress(0);
      setIsSearching(false);
      setFailure({ error });
      return;
    }
    if (activeRequest.current !== id) return;
    activeRequest.current = '';
    setSearchProgress(100);
    setIsSearching(false);
  };

  const handleSelectNote = (note: notesModel.Note) => {
    setSelectedNoteId(note.id);
    // 如果笔记属于某个笔记本，展开该笔记本并清除筛选
    if (note.notebookId) {
      expandNotebook(note.notebookId);
    }
    // 清除笔记本筛选，显示全部笔记视图
    setSelectedNotebookId(null);
    setCurrentView('notes');
  };

  const escapeRegExp = (str: string) => {
    return str.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  };

  const highlightText = (text: string, query: string) => {
    if (!query || !text) return text;

    const escapedQuery = escapeRegExp(query);
    const parts = text.split(new RegExp(`(${escapedQuery})`, 'gi'));
    return parts.map((part, i) =>
      part.toLowerCase() === query.toLowerCase() ? (
        <mark key={i} className="bg-yellow-200 rounded px-0.5">
          {part}
        </mark>
      ) : (
        part
      )
    );
  };

  const virtualizer = useVirtualizer({
    count: searchResults.length,
    getScrollElement: () => listContainerRef.current,
    estimateSize: () => 120,
    overscan: 5,
    scrollPaddingEnd: 80,
  });

  const canNavigate = !isSearching && localQuery === searchQuery && searchResults.length > 0;
  const rows = virtualizer.getVirtualItems();
  const visibleActive = canNavigate && rows.some(row => row.index === active);

  const getNotebookName = (notebookId: string | null | undefined) => {
    if (!notebookId) return null;
    const notebook = notebooks.find((nb) => nb.id === notebookId);
    return notebook?.name || null;
  };

  return (
    <div className="flex-1 grid min-h-0 bg-white lg:grid-cols-[minmax(0,2fr)_minmax(280px,1fr)]">
      <section className="min-w-0 flex flex-col overflow-hidden">
        <div className="p-6 border-b border-gray-100">
          <div className="flex items-center gap-3">
            <div className="flex-1 relative">
              <Search className="absolute left-4 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
              <input
                ref={searchRef}
                type="text"
                role="combobox"
                aria-label={t.search.placeholder}
                aria-expanded={searchResults.length > 0}
                aria-controls={searchResults.length ? 'search-options' : undefined}
                aria-activedescendant={visibleActive ? `search-option-${active}` : undefined}
                value={localQuery}
                onChange={(e) => {
                  if (activeRequest.current) handleCancel();
                  setFailure(null);
                  setActive(-1);
                  setLocalQuery(e.target.value);
                }}
                onKeyDown={(e) => {
                  if (e.nativeEvent.isComposing || e.keyCode === 229 || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
                  if (canNavigate && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
                    e.preventDefault();
                    const next = nextResultIndex(active, searchResults.length, e.key);
                    setActive(next);
                    virtualizer.scrollToIndex(next, { align: 'auto' });
                  } else if (e.key === 'Enter') {
                    e.preventDefault();
                    if (canNavigate && searchResults[active]) handleSelectNote(searchResults[active]);
                    else void handleSearch();
                  } else if (e.key === 'Escape') {
                    setActive(-1);
                    if (activeRequest.current) handleCancel();
                  }
                }}
                className="w-full pl-12 pr-4 py-3 border border-gray-200 rounded-xl focus:outline-none focus:ring-2 focus:ring-accent focus:border-transparent"
                placeholder={t.search.placeholder}
              />
              {localQuery && (
                <button
                  onClick={() => {
                    handleCancel();
                    setFailure(null);
                    setSearchQuery('');
                    setActive(-1);
                    searchRef.current?.focus();
                    setLocalQuery('');
                    setSearchResults([]);
                  }}
                  className="absolute right-4 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600"
                >
                  <X className="w-5 h-5" />
                </button>
              )}
            </div>
            <button
              onClick={handleSearch}
              disabled={isSearching || !localQuery.trim()}
              className="px-6 py-3 bg-accent text-white rounded-xl font-medium hover:bg-primary-600 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
            >
              {t.common.search}
            </button>
          </div>

          {isSearching && (
            <div className="mt-4">
              <div className="flex items-center justify-between mb-2">
                <div className="flex items-center gap-2 text-sm text-gray-500">
                  <Loader2 className="w-4 h-4 animate-spin" />
                  {t.search.searching} {searchProgress}%
                </div>
                <button onClick={handleCancel} className="text-sm text-red-500 hover:text-red-600">
                  {t.common.cancel}
                </button>
              </div>
              <div className="w-full bg-gray-200 rounded-full h-1.5">
                <div
                  className="bg-accent h-1.5 rounded-full transition-all"
                  style={{ width: `${searchProgress}%` }}
                />
              </div>
            </div>
          )}

          <p className="text-sm text-gray-500 mt-3">
            {canNavigate ? `↑↓ ${t.commandPalette.navigate} · Enter ${t.commandPalette.select}`
              : `${t.settings.shortcutPalette} · ${shortcutLabel(shortcuts.palette)}`}
          </p>
        </div>

        <div className="flex-1 overflow-y-auto p-6" ref={listContainerRef}>
          {failure ? (
            <div role="alert" className="rounded-xl bg-amber-50 p-4 text-sm text-amber-900">
              <p className="break-words">{t.feedback.searchFailed} · {translateAppError(failure.error, t)}</p>
              <button onClick={handleSearch} className="mt-2 font-medium underline">{t.feedback.retry}</button>
            </div>
          ) : searchResults.length === 0 && searchQuery && !isSearching ? (
            <div className="text-center text-gray-400 py-12">
              <Search className="w-12 h-12 mx-auto mb-4 opacity-50" />
              <p>{t.search.noResults}</p>
            </div>
          ) : searchResults.length > 0 ? (
            <div>
              <p className="text-sm text-gray-500 mb-4">
                {formatMessage(t.search.resultsCount, { count: searchResults.length })}
              </p>
              <div
                id="search-options" role="listbox" aria-label={t.search.title}
                style={{
                  height: `${virtualizer.getTotalSize()}px`,
                  width: '100%',
                  position: 'relative',
                }}
              >
                {rows.map((virtualRow) => {
                  const note = searchResults[virtualRow.index];
                  const notebookName = getNotebookName(note.notebookId);
                  return (
                    <div
                      key={note.id}
                      data-index={virtualRow.index}
                      ref={virtualizer.measureElement}
                      style={{
                        position: 'absolute',
                        top: 0,
                        left: 0,
                        width: '100%',
                        transform: `translateY(${virtualRow.start}px)`,
                      }}
                    >
                      <div
                        id={`search-option-${virtualRow.index}`}
                        role="option"
                        aria-posinset={virtualRow.index + 1}
                        aria-setsize={searchResults.length}
                        aria-selected={active === virtualRow.index}
                        onClick={() => handleSelectNote(note)}
                        className={`p-4 mb-3 border rounded-xl cursor-pointer ${active === virtualRow.index
                          ? 'border-accent bg-primary-100 ring-1 ring-accent'
                          : 'border-gray-200 hover:border-accent hover:bg-primary-50'}`}
                      >
                        <div className="flex items-center gap-2">
                          <h3 className="font-medium text-gray-800 flex-1">
                            {highlightText(note.title || t.noteList.untitled, searchQuery.trim())}
                          </h3>
                          {notebookName && (
                            <span className="text-xs text-gray-400 flex items-center gap-1">
                              <Folder className="w-3 h-3" />
                              {notebookName}
                            </span>
                          )}
                        </div>
                        <p className="text-sm text-gray-500 mt-2 line-clamp-2">
                          {highlightText(note.content?.substring(0, 200) || t.noteList.noContent, searchQuery.trim())}
                        </p>
                        {note.tags && note.tags.length > 0 && (
                          <div className="flex gap-1 mt-2">
                            {note.tags.map((tag) => (
                              <span
                                key={tag.id}
                                className="text-xs px-2 py-0.5 rounded"
                                style={{ backgroundColor: tag.color + '20', color: tag.color }}
                              >
                                {tag.name}
                              </span>
                            ))}
                          </div>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>
          ) : (
            <div className="text-center text-gray-400 py-12">
              <Search className="w-12 h-12 mx-auto mb-4 opacity-50" />
              <p>{t.search.startSearch}</p>
            </div>
          )}
        </div>
      </section>
      <aside className="min-w-0 border-t border-gray-100 bg-gray-50/60 lg:border-l lg:border-t-0">
        <TagsPanel embedded />
      </aside>
    </div>
  );
}
