import test from 'node:test';
import assert from 'node:assert/strict';
import { nextResultIndex } from './resultNavigation.js';

test('arrows enter the results from either end and wrap across groups', () => {
  assert.equal(nextResultIndex(-1, 4, 'ArrowDown'), 0);
  assert.equal(nextResultIndex(-1, 4, 'ArrowUp'), 3);
  assert.equal(nextResultIndex(3, 4, 'ArrowDown'), 0);
  assert.equal(nextResultIndex(0, 4, 'ArrowUp'), 3);
  assert.equal(nextResultIndex(2, 4, 'ArrowUp'), 1);
});

test('empty, single and shortened lists never yield an invalid option', () => {
  assert.equal(nextResultIndex(0, 0, 'ArrowDown'), -1);
  assert.equal(nextResultIndex(0, 1, 'ArrowUp'), 0);
  assert.equal(nextResultIndex(8, 2, 'ArrowDown'), 0);
});
