//  https://github.com/JackyZhang8/locknote
//  一个简单、可靠、离线优先的桌面加密笔记软件。
//  A simple, reliable, offline-first encrypted note-taking desktop app.

package main

import (
	"errors"
	"locknote/internal/attachments"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func parseImageDataURL(dataURL string) (string, []byte, error) {
	return attachments.ParseImageDataURL(dataURL)
}

func imageMIMEFromFile(path string, data []byte) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	default:
		detected := http.DetectContentType(data)
		if strings.HasPrefix(detected, "image/") {
			return detected
		}
		return ""
	}
}

func (a *App) ImportImage(noteID string) (*attachments.Attachment, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()

	openPath, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "插入图片",
		Filters: []runtime.FileFilter{
			{DisplayName: "图片文件", Pattern: "*.png;*.jpg;*.jpeg;*.webp;*.gif"},
		},
	})
	if err != nil {
		return nil, err
	}
	if openPath == "" {
		return nil, nil
	}

	data, err := os.ReadFile(openPath)
	if err != nil {
		return nil, err
	}
	mimeType := imageMIMEFromFile(openPath, data)
	if mimeType == "" {
		return nil, errors.New("不支持的图片格式")
	}
	return c.Attachments().CreateImage(attachments.CreateImageInput{
		OriginalName: filepath.Base(openPath),
		MIMEType:     mimeType,
		Data:         data,
		NoteID:       noteID,
	})
}

func (a *App) CreateImageFromDataURL(noteID, originalName, dataURL string) (*attachments.Attachment, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Attachments().CreateImageFromDataURL(noteID, originalName, dataURL)
}

func (a *App) GetAttachmentDataURL(id string) (string, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return "", coreErr
	}

	a.UpdateActivity()
	return c.Attachments().GetDataURL(id)
}

func (a *App) GetAttachmentThumbnailDataURL(id string) (string, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return "", coreErr
	}

	a.UpdateActivity()
	return c.Attachments().GetThumbnailDataURL(id)
}

func (a *App) ListAttachments() ([]*attachments.Attachment, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Attachments().ListImages()
}

func (a *App) ListDeletedAttachments() ([]*attachments.Attachment, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()
	return c.Attachments().ListDeletedImages()
}

func (a *App) SoftDeleteAttachment(id string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Attachments().SoftDelete(id)
}

func (a *App) RestoreAttachment(id string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Attachments().Restore(id)
}

func (a *App) DeleteAttachment(id string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Attachments().Delete(id)
}

func (a *App) SetAttachmentFavorite(id string, favorite bool) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Attachments().SetFavorite(id, favorite)
}

func (a *App) AttachAttachmentToNote(noteID, attachmentID string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Attachments().AttachToNote(noteID, attachmentID)
}

func (a *App) DetachAttachmentFromNote(noteID, attachmentID string) error {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return coreErr
	}

	a.UpdateActivity()
	return c.Attachments().DetachFromNote(noteID, attachmentID)
}
