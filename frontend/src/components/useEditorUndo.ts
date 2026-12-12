import { useLayoutEffect, useRef, type KeyboardEvent as ReactKeyboardEvent, type RefObject } from 'react';
import { trimUndoHistory } from '../editorLimits';

export type EditableContextTarget = HTMLInputElement | HTMLTextAreaElement;
type EditorSnapshot = {
  title: string;
  content: string;
};

export const restoreEditableSelection = (
  target: EditableContextTarget,
  selectionStart: number,
  selectionEnd: number,
) => {
  requestAnimationFrame(() => {
    const safeStart = Math.min(selectionStart, target.value.length);
    const safeEnd = Math.min(selectionEnd, target.value.length);
    target.focus();
    target.setSelectionRange(safeStart, safeEnd);
  });
};

interface EditorUndoOptions extends EditorSnapshot {
  noteId?: string;
  titleInputRef: RefObject<HTMLInputElement | null>;
  setTitle: (value: string) => void;
  setContent: (value: string) => void;
}

export function useEditorUndo({ noteId, titleInputRef, title, content, setTitle, setContent }: EditorUndoOptions) {
  const undoStackRef = useRef<EditorSnapshot[]>([]);
  useLayoutEffect(() => {
    undoStackRef.current = [];
  }, [noteId]);

  const pushUndoSnapshot = () => {
    const snapshot: EditorSnapshot = { title, content };
    const stack = undoStackRef.current;
    const last = stack[stack.length - 1];
    if (last && last.title === snapshot.title && last.content === snapshot.content) return;
    undoStackRef.current = trimUndoHistory([...stack, snapshot]);
  };

  const undoLastEdit = (target: EditableContextTarget | null) => {
    const previous = undoStackRef.current.pop();
    if (!previous) return false;

    setTitle(previous.title);
    setContent(previous.content);
    if (target) {
      const nextValue = target === titleInputRef.current ? previous.title : previous.content;
      restoreEditableSelection(target, nextValue.length, nextValue.length);
    }
    return true;
  };

  const handleEditorUndoShortcut = (event: ReactKeyboardEvent<EditableContextTarget>) => {
    const isUndoShortcut =
      (event.metaKey || event.ctrlKey) && !event.shiftKey && event.key.toLowerCase() === 'z';
    if (!isUndoShortcut) return false;

    const didUndo = undoLastEdit(event.currentTarget);
    if (!didUndo) return false;

    event.preventDefault();
    return true;
  };

  return { pushUndoSnapshot, handleEditorUndoShortcut };
}
