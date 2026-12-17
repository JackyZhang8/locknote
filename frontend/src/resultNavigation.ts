export function nextResultIndex(index: number, count: number, key: 'ArrowDown' | 'ArrowUp') {
  if (!count) return -1;
  if (index < 0 || index >= count) return key === 'ArrowDown' ? 0 : count - 1;
  return (index + (key === 'ArrowDown' ? 1 : -1) + count) % count;
}
