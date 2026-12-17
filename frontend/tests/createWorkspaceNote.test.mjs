import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'vite';
import { fileURLToPath } from 'node:url';

test('workspace creation serializes requests, respects notebook selection and handles partial failure', async () => {
  const server = await createServer({
    root: fileURLToPath(new URL('../', import.meta.url)), configFile: false,
    server: { middlewareMode: true, ws: false, hmr: false, watch: null }, optimizeDeps: { noDiscovery: true },
  });
  const alerts = [];
  let calls = 0;
  const api = {
    CreateNote: async (title, content) => ({ id: String(++calls), title, content, pinned: false }),
    SetNoteNotebook: async () => {},
  };
  const storage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: { getItem: () => null } });
  globalThis.document = { documentElement: {} };
  globalThis.window = { go: { main: { App: api } } };
  globalThis.alert = message => alerts.push(message);
  try {
    const { useStore } = await server.ssrLoadModule('/src/store/index.ts');
    const { createWorkspaceNote } = await server.ssrLoadModule('/src/createWorkspaceNote.ts');
    const state = useStore.getState;
    await createWorkspaceNote();
    assert.equal(calls, 0);
    useStore.setState({ isUnlocked: true, selectedNotebookId: 'work', editorMode: 'preview', notes: [{ id: 'pin', pinned: true }] });
    await Promise.all([createWorkspaceNote(), createWorkspaceNote()]);
    assert.equal(calls, 1);
    assert.equal(state().selectedNote.notebookId, 'work');
    assert.equal(state().selectedNotebookId, 'work');
    assert.equal(state().expandedNotebooks.has('work'), true);
    assert.equal(state().editorMode, 'edit');
    assert.equal(state().newNoteFocusId, '1');
    assert.deepEqual(state().notes.map(note => note.id), ['pin', '1']);
    state().setSelectedTagId('tag');
    await createWorkspaceNote('personal');
    assert.equal(state().selectedTagId, null);
    assert.equal(state().selectedNote.notebookId, 'personal');
    assert.equal(state().expandedNotebooks.has('personal'), true);
    state().setSelectedNotebookId('work');
    api.SetNoteNotebook = async () => { throw new Error('filing failed'); };
    await createWorkspaceNote();
    assert.equal(calls, 3);
    assert.equal(state().selectedNoteId, '3');
    assert.equal(state().selectedNotebookId, null);
    assert.equal(alerts.length, 1);
    api.CreateNote = async () => { throw new Error('creation failed'); };
    await createWorkspaceNote();
    assert.equal(state().creatingNote, false);
    assert.equal(state().selectedNoteId, '3');
    assert.equal(alerts.length, 2);

    const filed = [];
    api.CreateNote = async (title, content) => ({ id: String(++calls), title, content, pinned: false });
    api.SetNoteNotebook = async (id, notebookId) => { filed.push([id, notebookId]); };
    state().setNotebooks([{ id: 'work' }, { id: 'personal' }]);
    state().toggleNotebookExpand('work');
    await createWorkspaceNote();
    assert.deepEqual(filed, [['4', 'work']]);
    assert.equal(state().selectedNotebookId, null, 'the notebook tree stays visible');
    state().toggleNotebookExpand('personal');
    assert.equal(state().expandedNotebooks.has('work'), true);
    await createWorkspaceNote();
    assert.deepEqual(filed, [['4', 'work'], ['5', 'personal']]);
    state().toggleNotebookExpand('personal');
    await createWorkspaceNote();
    assert.equal(state().activeNotebookId, null);
    assert.equal(state().selectedNote.notebookId, undefined, 'an expanded but inactive notebook is not used');
    state().toggleNotebookExpand('work');
    state().setNotebooks([{ id: 'personal' }]);
    await createWorkspaceNote();
    assert.equal(filed.length, 2, 'a removed notebook is not used');
  } finally {
    await server.close();
    delete globalThis.window;
    delete globalThis.document;
    delete globalThis.alert;
    if (storage) Object.defineProperty(globalThis, 'localStorage', storage);
    else delete globalThis.localStorage;
  }
});
