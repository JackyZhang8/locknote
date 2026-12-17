import test from 'node:test';
import assert from 'node:assert/strict';
import { getAppShortcut, shortcutLabel, shortcuts } from './shortcuts.js';

const event = {
  key: 'K', ctrlKey: true, metaKey: false, altKey: false, shiftKey: false,
  defaultPrevented: false, isComposing: false, keyCode: 0, repeat: false,
};

test('recognized shortcuts match the keys shown in settings', () => {
  assert.equal(getAppShortcut(event), shortcuts.palette);
  assert.equal(getAppShortcut({ ...event, key: 'l', ctrlKey: false, metaKey: true }), shortcuts.lock);
  assert.equal(getAppShortcut({ ...event, key: 'n' }), shortcuts.newNote);
  assert.equal(shortcutLabel(shortcuts.palette), 'Cmd/Ctrl + K');
});

test('global shortcuts ignore IME, repeated keys, and unrelated modifier combinations', () => {
  for (const override of [
    { isComposing: true }, { keyCode: 229 }, { repeat: true }, { defaultPrevented: true },
    { altKey: true }, { shiftKey: true }, { ctrlKey: false }, { metaKey: true }, { key: 'q' },
  ]) assert.equal(getAppShortcut({ ...event, ...override }), undefined);
});
