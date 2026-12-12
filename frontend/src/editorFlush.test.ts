import test from 'node:test';
import assert from 'node:assert/strict';
import { flushEditor, getEditorDraft, runAfterEditorSave, stageEditorSave } from './editorFlush.js';

test('an immediate flush checkpoints a pending edit before attempting the final save', async () => {
  const events: string[] = [];
  stageEditorSave('immediate', { title: '', content: 'new' }, async () => {
    events.push('save');
  }, async () => { events.push('checkpoint'); });
  await flushEditor();
  assert.deepEqual(events, ['checkpoint', 'save']);
});

test('a pending checkpoint finishes before the final note write', async () => {
  const events: string[] = [];
  let finish!: () => void;
  const blocked = new Promise<void>((resolve) => { finish = resolve; });
  stageEditorSave('checkpoint', { title: 'test', content: 'text' }, async () => {
    events.push('saved');
  }, async () => {
    events.push('checkpoint');
    await blocked;
  });
  await new Promise(resolve => setTimeout(resolve, 300));
  const saving = flushEditor();
  await Promise.resolve();
  assert.deepEqual(events, ['checkpoint']);
  finish();
  await saving;
  assert.deepEqual(events, ['checkpoint', 'saved']);
});

test('lock or close waits for in-flight and newly staged drafts', async () => {
  const events: string[] = [];
  let finishWrite!: () => void;
  const blocked = new Promise<void>((resolve) => { finishWrite = resolve; });
  stageEditorSave('note', { title: 'old', content: 'old body' }, async () => {
    events.push('writing old draft');
    await blocked;
  });
  const transition = runAfterEditorSave(async () => { events.push('transition'); });
  await Promise.resolve();
  await Promise.resolve();
  assert.deepEqual(events, ['writing old draft']);
  stageEditorSave('note', { title: 'new', content: 'new body' }, async () => {
    events.push('saved new draft');
  });
  finishWrite();
  await transition;
  assert.deepEqual(events, ['writing old draft', 'saved new draft', 'transition']);
});

test('failed drafts survive a transition and can be retried', async () => {
  const events: string[] = [];
  let fail = true;
  stageEditorSave('first', { title: 'first', content: 'first body' }, async () => {
    if (fail) throw new Error('save failed');
    events.push('first');
  });
  stageEditorSave('second', { title: 'second', content: 'second body' }, async () => {
    events.push('second');
  });
  const close = async () => { events.push('close'); };
  const result = await runAfterEditorSave(close).then(() => 'closed', (error: Error) => error.message);
  assert.equal(result, 'save failed');
  assert.deepEqual(events, []);
  assert.deepEqual(getEditorDraft('first'), { title: 'first', content: 'first body' });
  fail = false;
  await runAfterEditorSave(close);
  assert.deepEqual(events, ['first', 'second', 'close']);
});
