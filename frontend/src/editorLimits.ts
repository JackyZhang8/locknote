export function countLines(text: string): number {
  let count = 1;
  for (let offset = text.indexOf('\n'); offset !== -1; offset = text.indexOf('\n', offset + 1)) count++;
  return count;
}

export function trimUndoHistory<T extends { title: string; content: string }>(history: T[], budget = 8 * 1024 * 1024): T[] {
  let start = history.length;
  while (start > 0 && history.length - start < 50) {
    const snapshot = history[start - 1];
    budget -= snapshot.title.length + snapshot.content.length;
    if (budget < 0 && start !== history.length) break;
    start--;
  }
  return history.slice(start);
}
