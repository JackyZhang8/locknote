export const shortcuts = { palette: 'k', lock: 'l', newNote: 'n' } as const;

export function shortcutLabel(key: string) {
  return `Cmd/Ctrl + ${key.toUpperCase()}`;
}

export function getAppShortcut(event: Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey' | 'altKey' | 'shiftKey' | 'defaultPrevented' | 'isComposing' | 'keyCode' | 'repeat'>) {
  if (event.defaultPrevented || event.isComposing || event.keyCode === 229 || event.repeat ||
    event.altKey || event.shiftKey || event.ctrlKey === event.metaKey) return undefined;
  const key = event.key.toLowerCase();
  return key === shortcuts.palette || key === shortcuts.lock || key === shortcuts.newNote ? key : undefined;
}
