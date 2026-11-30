type EditorFlushHandler = () => Promise<unknown>;

export interface EditorDraft {
  title: string;
  content: string;
}

const drafts = new Map<string, { draft: EditorDraft; save: EditorFlushHandler }>();
let writing: Promise<void> | null = null;
let transition: Promise<void> | null = null;

export function getEditorDraft(noteId: string): EditorDraft | undefined {
  return drafts.get(noteId)?.draft;
}

export function stageEditorSave(noteId: string, draft: EditorDraft, save: EditorFlushHandler) {
  drafts.set(noteId, { draft, save });
}

async function writeDrafts() {
  while (drafts.size > 0) {
    const [noteId, pending] = drafts.entries().next().value!;
    await pending.save();
    if (drafts.get(noteId) === pending) drafts.delete(noteId);
  }
}

export async function flushEditor(): Promise<void> {
  writing ??= Promise.resolve().then(writeDrafts).finally(() => { writing = null; });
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
