import * as App from '../wailsjs/go/main/App';
import { translateAppError } from './appError';
import { flushEditor } from './editorFlush';
import { useI18n } from './i18n';
import { useStore } from './store';

// All workspace entry points share this synchronous guard, including the shortcut.
export async function createWorkspaceNote(explicitNotebookId?: string) {
  const start = useStore.getState();
  if (!start.isUnlocked || start.creatingNote) return;
  const filter = start.currentView === 'notes' ? start.selectedNotebookId : null;
  const notebookId = explicitNotebookId ?? filter ?? (start.currentView === 'notes' ? start.activeNotebookId : null);
  const { t } = useI18n.getState();
  useStore.setState({ creatingNote: true });
  try {
    await flushEditor();
    if (!useStore.getState().isUnlocked) return;
    const note = await App.CreateNote(t.noteList.newNote, '');
    if (!useStore.getState().isUnlocked) return;
    // Creation is already committed. Never create a second note to retry filing.
    if (notebookId) {
      try {
        await App.SetNoteNotebook(note.id, notebookId);
        note.notebookId = notebookId;
      } catch (error) {
        if (useStore.getState().isUnlocked) alert(`${t.noteList.fileFailed} · ${translateAppError(error, t)}`);
      }
    }
    if (!useStore.getState().isUnlocked) return;
    useStore.setState(state => {
      const expandedNotebooks = new Set(state.expandedNotebooks);
      if (note.notebookId) expandedNotebooks.add(note.notebookId);
      const notes = state.notes.filter(item => item.id !== note.id);
      const firstUnpinned = notes.findIndex(item => !item.pinned);
      notes.splice(firstUnpinned < 0 ? notes.length : firstUnpinned, 0, note);
      return {
        notes, expandedNotebooks, selectedNote: note, selectedNoteId: note.id,
        newNoteFocusId: note.id, editorMode: 'edit', selectedTagId: null,
        currentView: start.currentView === 'recent' ? 'recent' : 'notes',
        selectedNotebookId: note.notebookId === filter ? filter : null,
        selectedNoteIds: [], isMultiSelectMode: false,
      };
    });
  } catch (error) {
    if (useStore.getState().isUnlocked) alert(`${t.common.error} · ${translateAppError(error, t)}`);
  } finally {
    useStore.setState({ creatingNote: false });
  }
}
