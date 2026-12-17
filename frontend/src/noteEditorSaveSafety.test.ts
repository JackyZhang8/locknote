import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { flushEditor, getEditorDraft, getSaveFailure, getSaveStatus, stageEditorSave, subscribeEditorSave } from './editorFlush.js';

test('failed writes retain the checkpoint, report the correct note and retry the latest edit', async () => {
  const states: string[] = [];
  const unsubscribe = subscribeEditorSave(() => states.push(getSaveStatus('a')));
  const error = new Error('disk full');
  stageEditorSave('a', { title: '', content: 'first' }, async () => { throw error; }, async () => {});
  assert.equal(getSaveStatus('a'), 'pending');
  const saving = flushEditor();
  assert.equal(getSaveStatus('a'), 'saving');
  assert.equal(await saving.catch(reason => reason), error);
  assert.equal(getSaveStatus('a'), 'draft');
  assert.equal(getSaveStatus('b'), 'saved');
  assert.equal(getSaveFailure()?.noteId, 'a');
  assert.equal(getEditorDraft('a')?.content, 'first');
  let retried = false;
  stageEditorSave('a', { title: '', content: 'latest' }, async () => { retried = true; });
  assert.equal(getSaveStatus('a'), 'pending');
  await flushEditor();
  unsubscribe();
  assert.equal(retried, true);
  assert.equal(getSaveFailure(), null);
  assert.equal(states[states.length - 1], 'saved');
});

const editor = readFileSync('src/components/NoteEditor.tsx', 'utf8');
const source = readFileSync('src/components/useEditorDraft.ts', 'utf8');

test('save responses only replace the same unchanged draft', () => {
  assert.match(source, /latestDraftRef\.current = \{ selectedNote, title, content \};/);
  assert.match(source, /stageEditorSave\(selectedNote\.id, \{ title, content, base \}, async \(\) => \{/);
  assert.match(source, /const current = latestDraftRef\.current;\s*if \(mountedRef\.current && current\.selectedNote\?\.id === selectedNote\.id &&\s*current\.title === title && current\.content === content\) \{\s*updateSelectedNote\(updated\);\s*\}/);
  assert.equal(source.split('updateSelectedNote(updated)').length, 2);
});

test('only revision conflicts enter the conflict copy flow', () => {
  assert.match(source, /if \(!selectedNote \|\| selectedNote !== draftSource\) return;/);
  assert.match(source, /App\.UpdateNote\(selectedNote\.id, title, content, base\.revision\);\s*base\.revision = updated\.revision/);
  assert.match(source, /if \(!isAppError\(error, 'EDIT_CONFLICT'\)\) throw error;\s*if \(!window\.confirm\(t\.editor\.saveConflict\)\) throw new Error\(t\.editor\.conflictPending\);/);
  assert.match(source, /await App\.SaveConflictCopy\(selectedNote\.id, title, content\)/);
});

test('concurrent flushes serialize writes even when a new draft reverts to stored content', async () => {
  const events: string[] = [];
  let release!: () => void;
  const blocked = new Promise<void>(resolve => { release = resolve; });
  stageEditorSave('note', { title: '', content: 'edit' }, async () => {
    events.push('start');
    await blocked;
    events.push('finish');
  });
  const first = flushEditor();
  await Promise.resolve();
  stageEditorSave('note', { title: '', content: 'stored' }, async () => { events.push('revert'); });
  const closing = flushEditor().then(() => { events.push('close'); });
  await Promise.resolve();
  assert.deepEqual(events, ['start']);
  release();
  await Promise.all([first, closing]);
  assert.deepEqual(events, ['start', 'finish', 'revert', 'close']);
  assert.equal(getEditorDraft('note'), undefined);
});

test('close awaits a successful flush even when the draft matches stored content', () => {
  assert.match(source, /if \(!pending && title === getLimitedTitle\(selectedNote\.title \|\| ''\) && content === selectedNote\.content\) return;/);
  assert.match(source, /const saveNote = useCallback\(async [\s\S]*?await flushEditor\(\);\s*return true;\s*\} catch \(error\) \{[\s\S]*?return false;/);
  assert.match(editor, /const handleRequestClose = async \(\) => \{\s*if \(!onRequestClose\) return;\s*cancelPendingSave\(\);\s*if \(selectedNote\) \{\s*const saved = await saveNote\(\);\s*if \(!saved\) return;\s*\}\s*onRequestClose\(\);/);
});
