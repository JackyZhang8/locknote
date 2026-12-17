type EditorFlushHandler = () => Promise<unknown>;

export interface EditorDraft {
  base?: { revision: string };
  title: string;
  content: string;
}

const drafts = new Map<string, { draft: EditorDraft; save: EditorFlushHandler; checkpoint?: EditorFlushHandler; checkpointed?: boolean }>();
const listeners = new Set<() => void>();
let saveFailure: { noteId: string; error: unknown } | null = null;

export function subscribeEditorSave(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

function notifySave() {
  listeners.forEach(listener => listener());
}

export const getSaveFailure = () => saveFailure;

export function getSaveStatus(noteId?: string): 'pending' | 'draft' | 'saving' | 'saved' {
  const entry = noteId ? drafts.get(noteId) : undefined;
  if (!entry) return 'saved';
  if (writing && !saveFailure) return 'saving';
  return entry.checkpointed ? 'draft' : 'pending';
}

let checkpointTimer: ReturnType<typeof setTimeout> | null = null;
let checkpointing: Promise<void> | null = null;
let writing: Promise<void> | null = null;
let transition: Promise<void> | null = null;

export function getEditorDraft(noteId: string): EditorDraft | undefined {
  return drafts.get(noteId)?.draft;
}

async function checkpointDrafts() {
  await Promise.all([...drafts.values()].map(async entry => {
    const job = entry.checkpoint;
    if (!job) return;
    try {
      await job();
      entry.checkpoint = undefined;
      entry.checkpointed = true;
      notifySave();
    } catch (error) {
      console.error('Draft checkpoint failed:', error);
    }
  }));
}

function scheduleCheckpoint(delay = 250) {
  if (checkpointTimer || writing || checkpointing) return;
  if (![...drafts.values()].some(entry => entry.checkpoint)) return;
  checkpointTimer = setTimeout(() => {
    checkpointTimer = null;
    checkpointing = checkpointDrafts().finally(() => {
      checkpointing = null;
      scheduleCheckpoint(1000);
    });
  }, delay);
}

export function stageEditorSave(noteId: string, draft: EditorDraft, save: EditorFlushHandler, checkpoint?: EditorFlushHandler) {
  drafts.set(noteId, { draft, save, checkpoint });
  notifySave();
  scheduleCheckpoint();
}

async function writeDrafts() {
  if (checkpointTimer) clearTimeout(checkpointTimer);
  checkpointTimer = null;
  if (checkpointing) await checkpointing;
  while (drafts.size > 0) {
    const [noteId, pending] = drafts.entries().next().value!;
    if (pending.checkpoint) await checkpointDrafts();
    if (drafts.get(noteId) !== pending) continue;
    try {
      await pending.save();
    } catch (error) {
      saveFailure = { noteId, error };
      throw error;
    }
    if (drafts.get(noteId) === pending) drafts.delete(noteId);
    notifySave();
  }
}

export async function flushEditor(): Promise<void> {
  if (!writing) {
    saveFailure = null;
    writing = Promise.resolve().then(writeDrafts).finally(() => {
      writing = null;
      scheduleCheckpoint();
      notifySave();
    });
    notifySave();
  }
  await writing;
}

export function runAfterEditorSave(action: () => Promise<void>, hideWorkspace = false): Promise<void> {
  if (transition) return transition;

  const workspace = typeof document === 'undefined' ? null : document.getElementById('unlocked-workspace');
  if (workspace) workspace.inert = true;
  if (workspace && hideWorkspace) workspace.style.visibility = 'hidden';

  transition = flushEditor().then(action).finally(() => {
    if (workspace) {
      workspace.inert = false;
      if (hideWorkspace) workspace.style.visibility = '';
    }
    transition = null;
  });
  return transition;
}
