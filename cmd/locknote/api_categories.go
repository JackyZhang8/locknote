//  https://github.com/JackyZhang8/locknote
//  一个简单、可靠、离线优先的桌面加密笔记软件。
//  A simple, reliable, offline-first encrypted note-taking desktop app.

package main

import (
	"locknote/internal/notebooks"
	"locknote/internal/smartviews"
	"locknote/internal/tags"
)

func (a *App) CreateTag(name, color string) (*tags.Tag, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Tags().Create(name, color)
}

func (a *App) UpdateTag(id, name, color string) (*tags.Tag, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Tags().Update(id, name, color)
}

func (a *App) DeleteTag(id string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Tags().Delete(id)
}

func (a *App) ListTags() ([]*tags.Tag, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Tags().List()
}

func (a *App) AddTagToNote(noteID, tagID string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Tags().AddToNote(noteID, tagID)
}

func (a *App) RemoveTagFromNote(noteID, tagID string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Tags().RemoveFromNote(noteID, tagID)
}

// Notebook APIs

func (a *App) CreateNotebook(name, icon string) (*notebooks.Notebook, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Notebooks().Create(name, icon)
}

func (a *App) UpdateNotebook(id, name, icon string) (*notebooks.Notebook, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Notebooks().Update(id, name, icon)
}

func (a *App) DeleteNotebook(id string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Notebooks().Delete(id)
}

func (a *App) ListNotebooks() ([]*notebooks.Notebook, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Notebooks().List()
}

func (a *App) ReorderNotebooks(ids []string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Notebooks().ReorderNotebooks(ids)
}

func (a *App) SetNotebookPinned(id string, pinned bool) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Notebooks().SetPinned(id, pinned)
}

func (a *App) SetNoteNotebook(noteID string, notebookID *string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Notes().SetNotebook(noteID, notebookID)
}

func (a *App) SetNotesNotebook(noteIDs []string, notebookID *string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Notes().SetNotesNotebook(noteIDs, notebookID)
}

func (a *App) BatchAddTagToNotes(noteIDs []string, tagID string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	for _, noteID := range noteIDs {
		if err := c.Tags().AddToNote(noteID, tagID); err != nil {
			return err
		}
	}
	return nil
}

// SmartView APIs

func (a *App) CreateSmartView(name, icon string, filter smartviews.Filter) (*smartviews.SmartView, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.SmartViews().Create(name, icon, filter)
}

func (a *App) UpdateSmartView(id, name, icon string, filter smartviews.Filter) (*smartviews.SmartView, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.SmartViews().Update(id, name, icon, filter)
}

func (a *App) DeleteSmartView(id string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.SmartViews().Delete(id)
}

func (a *App) ListSmartViews() ([]*smartviews.SmartView, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.SmartViews().List()
}

func (a *App) GetSmartView(id string) (*smartviews.SmartView, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.SmartViews().Get(id)
}
