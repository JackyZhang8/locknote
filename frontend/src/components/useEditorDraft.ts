import { useCallback, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react';
import { isAppError } from '../appError';
import { flushEditor, getEditorDraft, stageEditorSave, subscribeEditorSave, getSaveStatus, getSaveFailure } from '../editorFlush';
import { useI18n } from '../i18n';
import { useStore } from '../store';
import type { notes } from '../../wailsjs/go/models';
import * as App from '../../wailsjs/go/main/App';

export const MAX_TITLE_LENGTH = 80;
export const getLimitedTitle = (value: string) => value.slice(0, MAX_TITLE_LENGTH);

interface EditorDraftOptions {
  selectedNote: notes.Note | null;
  updateSelectedNote: (note: notes.Note) => void;
  setNotes: (items: notes.Note[]) => void;
  onNotesReloaded?: (items: notes.Note[]) => void;
}

export function useEditorDraft({ selectedNote, updateSelectedNote, setNotes, onNotesReloaded }: EditorDraftOptions) {
  const { t } = useI18n();
  const [title, setTitle] = useState('');
  const [content, setContent] = useState('');
  const saveStatus = useSyncExternalStore(subscribeEditorSave, () => getSaveStatus(selectedNote?.id));
  const saveFailure = useSyncExternalStore(subscribeEditorSave, getSaveFailure);
  const [draftSource, setDraftSource] = useState<notes.Note | null>(null);
  const latestDraftRef = useRef({ selectedNote, title, content });
  latestDraftRef.current = { selectedNote, title, content };
  const saveTimeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const mountedRef = useRef(false);

  useLayoutEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      if (saveTimeoutRef.current) clearTimeout(saveTimeoutRef.current);
      if (useStore.getState().isUnlocked) {
        void flushEditor().catch((error) => console.error('Failed to save editor draft:', error));
      }
    };
  }, []);

  useLayoutEffect(() => {
    if (selectedNote) {
      const draft = getEditorDraft(selectedNote.id);
      setTitle(draft?.title ?? getLimitedTitle(selectedNote.title || ''));
      setContent(draft?.content ?? (selectedNote.content || ''));
    } else {
      setTitle('');
      setContent('');
    }
    setDraftSource(selectedNote ?? null);
  }, [selectedNote]);

  const saveNote = useCallback(async (): Promise<boolean> => {
    if (saveTimeoutRef.current) clearTimeout(saveTimeoutRef.current);
    try {
      await flushEditor();
      return true;
    } catch (error) {
      // The shared queue exposes the failure even if the initiating editor unmounts.
      return false;
    }
  }, []);

  const cancelPendingSave = useCallback(() => {
    if (saveTimeoutRef.current) {
      clearTimeout(saveTimeoutRef.current);
      saveTimeoutRef.current = null;
    }
  }, []);

  useLayoutEffect(() => {
    if (!selectedNote || selectedNote !== draftSource) return;
    const pending = getEditorDraft(selectedNote.id);
    if (pending?.title === title && pending.content === content) return;
    if (!pending && title === getLimitedTitle(selectedNote.title || '') && content === selectedNote.content) return;

    const base = pending?.base ?? { revision: selectedNote.revision ?? '' };
    stageEditorSave(selectedNote.id, { title, content, base }, async () => {
      let updated: notes.Note;
      try {
        updated = await App.UpdateNote(selectedNote.id, title, content, base.revision);
        base.revision = updated.revision ?? '';
      } catch (error) {
        if (!isAppError(error, 'EDIT_CONFLICT')) throw error;
        if (!window.confirm(t.editor.saveConflict)) throw new Error(t.editor.conflictPending);
        updated = await App.GetNote(selectedNote.id);
        await App.SaveConflictCopy(selectedNote.id, title, content);
      }
      const current = latestDraftRef.current;
      if (mountedRef.current && current.selectedNote?.id === selectedNote.id &&
          current.title === title && current.content === content) {
        updateSelectedNote(updated);
      }
      void App.ListNotes().then((notesList) => {
        const safeNotes = notesList || [];
        setNotes(safeNotes);
        onNotesReloaded?.(safeNotes);
      }).catch((error) => console.error('Failed to refresh notes:', error));
    }, () => App.SaveDraft(selectedNote.id, title, content));

    cancelPendingSave();
    saveTimeoutRef.current = setTimeout(() => {
      saveTimeoutRef.current = null;
      void saveNote();
    }, 800);
  }, [title, content, selectedNote, draftSource, saveNote, updateSelectedNote, setNotes, onNotesReloaded, cancelPendingSave, t.editor]);

  return { title, setTitle, content, setContent, draftSource, latestDraftRef, saveStatus, saveFailure, saveNote, cancelPendingSave };
}
