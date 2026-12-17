import { create } from 'zustand';
import { notes, tags, database, notebooks } from '../../wailsjs/go/models';

export type ViewType = 'notes' | 'search' | 'settings' | 'recent' | 'todos' | 'images' | 'calendar';
export type EditorMode = 'edit' | 'preview' | 'split';

interface AppState {
  isUnlocked: boolean;
  isFirstRun: boolean;
  currentView: ViewType;
  notes: notes.Note[];
  deletedNotes: notes.Note[];
  undecryptableNotes: number;
  tags: tags.Tag[];
  notebooks: notebooks.Notebook[];
  selectedNoteId: string | null;
  creatingNote: boolean;
  newNoteFocusId: string | null;
  selectedNoteIds: string[];
  selectedNote: notes.Note | null;
  selectedNotebookId: string | null;
  activeNotebookId: string | null;
  selectedTodoId: string | null;
  editorMode: EditorMode;
  searchQuery: string;
  searchResults: notes.Note[];
  isSearching: boolean;
  searchProgress: number;
  selectedTagId: string | null;
  settings: database.Settings | null;
  version: string;
  dataDir: string;
  isCommandPaletteOpen: boolean;
  isMultiSelectMode: boolean;
  expandedNotebooks: Set<string>;
  isNoteListCollapsed: boolean;

  setUnlocked: (unlocked: boolean) => void;
  setFirstRun: (firstRun: boolean) => void;
  setCurrentView: (view: ViewType) => void;
  setNotes: (notes: notes.Note[]) => void;
  setDeletedNotes: (notes: notes.Note[]) => void;
  setUndecryptableNotes: (count: number) => void;
  setTags: (tags: tags.Tag[]) => void;
  setNotebooks: (notebooks: notebooks.Notebook[]) => void;
  setSelectedNoteId: (id: string | null) => void;
  setSelectedNoteIds: (ids: string[]) => void;
  toggleNoteSelection: (id: string) => void;
  selectNotesRange: (fromId: string, toId: string) => void;
  clearNoteSelection: () => void;
  setSelectedNote: (note: notes.Note | null) => void;
  setSelectedNotebookId: (id: string | null) => void;
  setSelectedTodoId: (id: string | null) => void;
  setEditorMode: (mode: EditorMode) => void;
  setSearchQuery: (query: string) => void;
  setSearchResults: (results: notes.Note[]) => void;
  setIsSearching: (searching: boolean) => void;
  setSearchProgress: (progress: number) => void;
  setSelectedTagId: (id: string | null) => void;
  setSettings: (settings: database.Settings | null) => void;
  setVersion: (version: string) => void;
  setDataDir: (dir: string) => void;
  setCommandPaletteOpen: (open: boolean) => void;
  setMultiSelectMode: (mode: boolean) => void;
  setNoteListCollapsed: (collapsed: boolean) => void;
  toggleNoteListCollapsed: () => void;
  expandNotebook: (id: string) => void;
  collapseNotebook: (id: string) => void;
  toggleNotebookExpand: (id: string) => void;
  reset: () => void;
}

const initialState = {
  isUnlocked: false,
  isFirstRun: true,
  currentView: 'notes' as ViewType,
  notes: [] as notes.Note[],
  deletedNotes: [] as notes.Note[],
  undecryptableNotes: 0,
  tags: [] as tags.Tag[],
  notebooks: [] as notebooks.Notebook[],
  selectedNoteId: null as string | null,
  creatingNote: false,
  newNoteFocusId: null as string | null,
  selectedNoteIds: [] as string[],
  selectedNote: null as notes.Note | null,
  selectedNotebookId: null as string | null,
  activeNotebookId: null as string | null,
  selectedTodoId: null as string | null,
  editorMode: 'edit' as EditorMode,
  searchQuery: '',
  searchResults: [] as notes.Note[],
  isSearching: false,
  searchProgress: 0,
  selectedTagId: null as string | null,
  settings: null as database.Settings | null,
  // 版本号由后端 GetVersion() 在启动时注入，前端不再硬编码。
  version: '',
  dataDir: '',
  isCommandPaletteOpen: false,
  isMultiSelectMode: false,
  expandedNotebooks: new Set<string>(),
  isNoteListCollapsed: false,
};

export const useStore = create<AppState>((set, get) => ({
  ...initialState,

  setUnlocked: (unlocked) => set({ isUnlocked: unlocked, newNoteFocusId: null }),
  setFirstRun: (firstRun) => set({ isFirstRun: firstRun }),
  setCurrentView: (view) => set({ currentView: view }),
  setNotes: (notes) => set({ notes }),
  setDeletedNotes: (notes) => set({ deletedNotes: notes }),
  setUndecryptableNotes: (count) => set({ undecryptableNotes: count }),
  setTags: (tags) => set({ tags }),
  setNotebooks: (notebooks) => set(state => ({
    notebooks,
    activeNotebookId: notebooks.some(nb => nb.id === state.activeNotebookId) ? state.activeNotebookId : null,
  })),
  setSelectedNoteId: (id) => set({ selectedNoteId: id, newNoteFocusId: null }),
  setSelectedNoteIds: (ids) => set({ selectedNoteIds: ids }),
  toggleNoteSelection: (id) => {
    const { selectedNoteIds } = get();
    if (selectedNoteIds.includes(id)) {
      set({ selectedNoteIds: selectedNoteIds.filter((i) => i !== id) });
    } else {
      set({ selectedNoteIds: [...selectedNoteIds, id] });
    }
  },
  selectNotesRange: (fromId, toId) => {
    const { notes: notesList } = get();
    const fromIndex = notesList.findIndex((n) => n.id === fromId);
    const toIndex = notesList.findIndex((n) => n.id === toId);
    if (fromIndex === -1 || toIndex === -1) return;
    const start = Math.min(fromIndex, toIndex);
    const end = Math.max(fromIndex, toIndex);
    const ids = notesList.slice(start, end + 1).map((n) => n.id);
    set({ selectedNoteIds: ids });
  },
  clearNoteSelection: () => set({ selectedNoteIds: [], isMultiSelectMode: false }),
  setSelectedNote: (note) => set({ selectedNote: note }),
  setSelectedNotebookId: (id) => set({ selectedNotebookId: id, selectedTagId: null, activeNotebookId: null }),
  setSelectedTodoId: (id) => set({ selectedTodoId: id }),
  setEditorMode: (mode) => set({ editorMode: mode }),
  setSearchQuery: (query) => set({ searchQuery: query }),
  setSearchResults: (results) => set({ searchResults: results }),
  setIsSearching: (searching) => set({ isSearching: searching }),
  setSearchProgress: (progress) => set({ searchProgress: progress }),
  setSelectedTagId: (id) => set({ selectedTagId: id, selectedNotebookId: null, activeNotebookId: null }),
  setSettings: (settings) => set({ settings }),
  setVersion: (version) => set({ version }),
  setDataDir: (dir) => set({ dataDir: dir }),
  setCommandPaletteOpen: (open) => set({ isCommandPaletteOpen: open }),
  setMultiSelectMode: (mode) => set({ isMultiSelectMode: mode }),
  setNoteListCollapsed: (collapsed) => set({ isNoteListCollapsed: collapsed }),
  toggleNoteListCollapsed: () => set((state) => ({ isNoteListCollapsed: !state.isNoteListCollapsed })),
  expandNotebook: (id) => set((state) => {
    const next = new Set(state.expandedNotebooks);
    next.add(id);
    return { expandedNotebooks: next };
  }),
  collapseNotebook: (id) => set((state) => {
    const next = new Set(state.expandedNotebooks);
    next.delete(id);
    return { expandedNotebooks: next, activeNotebookId: state.activeNotebookId === id ? null : state.activeNotebookId };
  }),
  toggleNotebookExpand: (id) => set((state) => {
    const next = new Set(state.expandedNotebooks);
    if (state.activeNotebookId === id && next.has(id)) {
      next.delete(id);
      return { expandedNotebooks: next, activeNotebookId: null };
    }
    next.add(id);
    return { expandedNotebooks: next, activeNotebookId: id };
  }),
  reset: () => set(initialState),
}));
