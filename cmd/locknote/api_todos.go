//  https://github.com/JackyZhang8/locknote
//  一个简单、可靠、离线优先的桌面加密笔记软件。
//  A simple, reliable, offline-first encrypted note-taking desktop app.

package main

import (
	"locknote/internal/todos"
	"time"
)

func parseOptionalDate(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		return &parsed, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func (a *App) ListTodos() ([]*todos.Todo, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Todos().List()
}

func (a *App) GetTodo(id string) (*todos.Todo, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Todos().Get(id)
}

func (a *App) CreateTodo(title, priority, dueAt string) (*todos.Todo, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()

	parsedDueAt, err := parseOptionalDate(dueAt)
	if err != nil {
		return nil, err
	}

	input := todos.CreateTodoInput{
		Title:    title,
		Priority: priority,
		DueAt:    parsedDueAt,
	}
	return c.Todos().Create(input)
}

func (a *App) UpdateTodo(id, title, priority, dueAt string) (*todos.Todo, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()

	parsedDueAt, err := parseOptionalDate(dueAt)
	if err != nil {
		return nil, err
	}

	return c.Todos().Update(todos.UpdateTodoInput{
		ID:       id,
		Title:    title,
		Priority: priority,
		DueAt:    parsedDueAt,
	})
}

func (a *App) SetTodoCompleted(id string, completed bool) (*todos.Todo, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Todos().SetCompleted(id, completed)
}

func (a *App) DeleteTodo(id string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Todos().Delete(id)
}

func (a *App) CreateTodoSubtask(todoID, title string) (*todos.Subtask, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Todos().CreateSubtask(todoID, title)
}

func (a *App) UpdateTodoSubtask(id, title string) (*todos.Subtask, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Todos().UpdateSubtask(id, title)
}

func (a *App) SetTodoSubtaskCompleted(id string, completed bool) (*todos.Subtask, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Todos().SetSubtaskCompleted(id, completed)
}

func (a *App) DeleteTodoSubtask(id string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Todos().DeleteSubtask(id)
}
