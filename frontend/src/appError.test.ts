import assert from 'node:assert/strict';
import test from 'node:test';
import { isAppError, translateAppError } from './appError.js';
import { enUS } from './i18n/locales/en-US.js';
import { zhCN } from './i18n/locales/zh-CN.js';
import { zhTW } from './i18n/locales/zh-TW.js';

test('legacy messages and stable codes resolve in all locales', () => {
  for (const locale of [zhCN, zhTW, enUS]) {
    for (const [code, message] of Object.entries(zhCN.appErrors)) {
      const expected = locale.appErrors[code as keyof typeof locale.appErrors];
      assert.equal(translateAppError(message, locale), expected);
      assert.equal(translateAppError(code, locale), expected);
      assert.equal(translateAppError({ code, message: 'private' }, locale), expected);
    }
    assert.equal(translateAppError(new Error('not unlocked'), locale), locale.appErrors.NOT_UNLOCKED);
    assert.equal(translateAppError('EDIT_CONFLICT', locale), locale.editor.conflictPending);
  }
  assert.equal(isAppError('save: EDIT_CONFLICT', 'EDIT_CONFLICT'), true);
  assert.equal(isAppError('NOT_EDIT_CONFLICT', 'EDIT_CONFLICT'), false);
  assert.equal(isAppError(new Error('请先解锁'), 'NOT_UNLOCKED'), true);
});

test('unknown strings survive and objects never become UI placeholders', () => {
  assert.equal(translateAppError('legacy failure', enUS), 'legacy failure');
  assert.equal(translateAppError(new Error('legacy failure'), enUS), 'legacy failure');
  assert.equal(translateAppError({ message: 'legacy failure' }, enUS), 'legacy failure');
  assert.equal(translateAppError({ code: 'constructor' }, enUS), enUS.common.error);
  assert.equal(translateAppError(null, enUS, 'fallback'), 'fallback');
  assert.equal(translateAppError('[object Object]', zhTW), zhTW.common.error);
  assert.equal(translateAppError('备份写后校验失败: private/file', enUS), enUS.appErrors.BACKUP_VERIFY_FAILED);
});

test('partial imports preserve counts without disclosing file details', () => {
  const error = '共 5 项，已导入 3 篇，失败 2 项：private.enc: secret';
  assert.equal(translateAppError(error, enUS), '5 items: 3 notes imported, 2 failed.');
  assert.equal(translateAppError(error, zhCN), '共 5 项，已导入 3 篇，失败 2 项');
  assert.equal(translateAppError(error, zhTW), '共 5 項，已匯入 3 篇，失敗 2 項');
});
