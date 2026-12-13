//  https://github.com/JackyZhang8/locknote
//  一个简单、可靠、离线优先的桌面加密笔记软件。
//  A simple, reliable, offline-first encrypted note-taking desktop app.

package main

import (
	"locknote/internal/notes"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) CreateNote(title, content string) (*notes.Note, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Notes().Create(title, content)
}

func (a *App) GetNote(id string) (*notes.Note, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Notes().Get(id)
}

func (a *App) SaveDraft(id, title, content string) error {
	core, err := a.coreOrErr()
	if err != nil {
		return err
	}
	return core.Notes().SaveDraft(id, title, content)
}

func (a *App) ListDraftIDs() ([]string, error) {
	core, err := a.coreOrErr()
	if err != nil {
		return nil, err
	}
	return core.Notes().DraftIDs()
}

func (a *App) RecoverDraft(id string) error {
	core, err := a.coreOrErr()
	if err != nil {
		return err
	}
	return core.Notes().RecoverDraft(id)
}

func (a *App) SaveConflictCopy(id, title, content string) error {
	vault, err := a.coreOrErr()
	if err != nil {
		return err
	}
	return vault.Notes().SaveConflictCopy(id, title, content)
}

func (a *App) UpdateNote(id, title, content, revision string) (*notes.Note, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Notes().UpdateIfCurrent(id, title, content, revision)
}

func (a *App) SetNotePinned(id string, pinned bool) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Notes().SetPinned(id, pinned)
}

func (a *App) SoftDeleteNote(id string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Notes().SoftDelete(id)
}

func (a *App) RestoreNote(id string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Notes().Restore(id)
}

func (a *App) DeleteNote(id string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Notes().Delete(id)
}

func (a *App) ListNotes() ([]*notes.Note, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Notes().List()
}

// ListNotesWithStatus 返回笔记列表，并附带无法解密的笔记数量。
func (a *App) ListNotesWithStatus() (*notes.ListResult, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Notes().ListWithStatus()
}

func (a *App) ListNotesPaginated(limit, offset int) (*notes.ListResult, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Notes().ListPaginated(limit, offset)
}

func (a *App) CancelSearch(id string) {
	if vault := a.getCoreIfReady(); vault != nil {
		vault.Notes().CancelSearch(id)
	}
}

func (a *App) SearchNotes(query, id string) ([]*notes.Note, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Notes().SearchRequest(query, id, func(done, total int, batch []*notes.Note) {
		if done < total && c.IsUnlocked() {
			runtime.EventsEmit(a.ctx, "search:batch", id, done, total, batch)
		}
	})
}

func (a *App) MigrateOldNotes() (int, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return 0, coreErr
	}

	a.UpdateActivity()
	return c.Notes().MigrateOldNotes()
}

func (a *App) ListDeletedNotes() ([]*notes.Note, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Notes().ListDeleted()
}

func (a *App) GetNoteHistory(noteID string) ([]*notes.Note, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Notes().GetHistory(noteID)
}

func (a *App) RestoreNoteFromHistory(noteID, historyID string) (*notes.Note, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Notes().RestoreFromHistory(noteID, historyID)
}

func (a *App) BatchDeleteNotes(noteIDs []string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Notes().BatchSoftDelete(noteIDs)
}

func (a *App) ReorderNotes(ids []string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Notes().ReorderNotes(ids)
}
