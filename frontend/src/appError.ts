import { zhCN, type Translations } from './i18n/locales/zh-CN.js';

export type AppErrorCode = keyof Translations['appErrors'] | 'EDIT_CONFLICT';

const legacyMessages = new Map<string, AppErrorCode>([
  ['not unlocked', 'NOT_UNLOCKED'],
  ['invalid key format', 'INVALID_KEY_FORMAT'],
  ['无效的密钥格式', 'INVALID_KEY_FORMAT'],
  ['verification file missing', 'KEY_VERIFICATION_FAILED'],
  ['decrypted data key does not match verifier', 'KEY_VERIFICATION_FAILED'],
  ['data key verification failed', 'KEY_VERIFICATION_FAILED'],
  ['invalid backup directory', 'INVALID_BACKUP_DIRECTORY'],
  ['备份索引超过恢复容量限制', 'BACKUP_LIMIT_EXCEEDED'],
  ['file in zip exceeds size limit', 'BACKUP_LIMIT_EXCEEDED'],
  ['zip exceeds total size limit', 'BACKUP_LIMIT_EXCEEDED'],
  ['zip: not a valid zip file', 'INVALID_BACKUP'],
  ['备份文件格式无效：找不到笔记目录', 'INVALID_BACKUP'],
]);

for (const [code, message] of Object.entries(zhCN.appErrors)) {
  legacyMessages.set(message, code as AppErrorCode);
}

function isCode(value: unknown): value is AppErrorCode {
  return typeof value === 'string' &&
    (value === 'EDIT_CONFLICT' || Object.prototype.hasOwnProperty.call(zhCN.appErrors, value));
}

function errorMessage(error: unknown): string {
  if (typeof error === 'string') return error;
  if (error && typeof error === 'object' && 'message' in error && typeof error.message === 'string') {
    return error.message;
  }
  return '';
}

function codeOf(error: unknown): AppErrorCode | undefined {
  if (error && typeof error === 'object' && 'code' in error && isCode(error.code)) return error.code;
  const message = errorMessage(error).trim().replace(/^Error: /, '');
  if (isCode(message)) return message;
  if (/(?:^|\n)回滚失败，(?:恢复快照位于|已保留快照)/.test(message)) return 'ROLLBACK_FAILED';
  if (/(?:^|: |\n)EDIT_CONFLICT(?:$|\n)/.test(message)) return 'EDIT_CONFLICT';
  if (/^(?:zip contains too many entries|zip exceeds total size limit|file .+ exceeds size limit) \(/.test(message)) {
    return 'BACKUP_LIMIT_EXCEEDED';
  }
  const [firstLine] = message.split('\n', 1);
  return legacyMessages.get(firstLine) ?? legacyMessages.get(firstLine.split(': ', 1)[0]);
}

export function isAppError(error: unknown, code: AppErrorCode): boolean {
  return codeOf(error) === code;
}

export function translateAppError(error: unknown, t: Translations, fallback?: string): string {
  const code = codeOf(error);
  if (code === 'EDIT_CONFLICT') return t.editor.conflictPending;
  if (code) return t.appErrors[code];
  const message = errorMessage(error);
  const counts = /^共 (\d+) 项，已导入 (\d+) 篇，失败 (\d+) 项：/.exec(message);
  if (counts) {
    return t.backup.partialImport
      .replace('{total}', counts[1])
      .replace('{imported}', counts[2])
      .replace('{failed}', counts[3]);
  }
  return fallback || (message && message !== '[object Object]' ? message : t.common.error);
}
