//  https://github.com/JackyZhang8/locknote
//  一个简单、可靠、离线优先的桌面加密笔记软件。
//  A simple, reliable, offline-first encrypted note-taking desktop app.

package main

import (
	"locknote/internal/fsutil"
	"locknote/internal/markdown"
	"locknote/internal/notes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) ExportNoteAsMarkdown(noteID string) (string, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return "", coreErr
	}

	a.UpdateActivity()

	note, err := c.Notes().Get(noteID)
	if err != nil {
		return "", err
	}

	savePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出笔记",
		DefaultFilename: sanitizeFileName(note.Title) + ".md",
		Filters: []runtime.FileFilter{
			{DisplayName: "Markdown 文件", Pattern: "*.md"},
		},
	})
	if err != nil {
		return "", err
	}
	if savePath == "" {
		return "", nil
	}

	content := "# " + note.Title + "\n\n" + note.Content
	exportedContent, err := a.exportMarkdownAttachments(content, filepath.Dir(savePath), time.Now())
	if err != nil {
		return "", err
	}
	err = fsutil.WriteFileAtomic(savePath, []byte(exportedContent), 0600)
	if err != nil {
		return "", err
	}

	return savePath, nil
}

func sanitizeFileName(name string) string {
	var sanitized strings.Builder
	for _, char := range name {
		if unicode.IsControl(char) || strings.ContainsRune(`/\:*?"<>|`, char) {
			sanitized.WriteRune('_')
		} else {
			sanitized.WriteRune(char)
		}
	}
	name = strings.Trim(sanitized.String(), " .")
	runes := []rune(name)
	if len(runes) > 100 {
		name = strings.Trim(string(runes[:100]), " .")
	}
	if name == "" {
		return "note"
	}
	return name
}

var attachmentURLPattern = regexp.MustCompile(`locknote-attachment://([A-Za-z0-9_-]+)`)

func formatAssetsDirName(t time.Time) string {
	return "assets_" + t.Format("200601021504")
}

func collectAttachmentIDs(content string) []string {
	matches := attachmentURLPattern.FindAllStringSubmatch(content, -1)
	seen := map[string]bool{}
	ids := make([]string, 0, len(matches))
	for _, match := range matches {
		if len(match) < 2 || seen[match[1]] {
			continue
		}
		seen[match[1]] = true
		ids = append(ids, match[1])
	}
	return ids
}

func rewriteMarkdownAttachmentLinks(content, assetsDirName string, fileNames map[string]string) string {
	return attachmentURLPattern.ReplaceAllStringFunc(content, func(match string) string {
		parts := attachmentURLPattern.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		fileName, ok := fileNames[parts[1]]
		if !ok {
			return match
		}
		return filepath.ToSlash(filepath.Join(assetsDirName, fileName))
	})
}

func imageExtensionForMIME(mimeType string) string {
	switch strings.ToLower(mimeType) {
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	default:
		return ".img"
	}
}

func sanitizeExportImageName(originalName, mimeType, id string) string {
	name := strings.TrimSpace(filepath.Base(originalName))
	if name == "" || name == "." || name == string(filepath.Separator) {
		prefix := id
		if len(prefix) > 8 {
			prefix = prefix[:8]
		}
		name = "image-" + prefix + imageExtensionForMIME(mimeType)
	}

	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if ext == "" {
		ext = imageExtensionForMIME(mimeType)
	}
	base = strings.TrimSpace(base)
	if base == "" {
		base = "image"
	}

	var b strings.Builder
	lastDash := false
	for _, r := range base {
		isSafe := r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_'
		if isSafe {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	base = strings.Trim(b.String(), "-")
	if base == "" {
		base = "image"
	}
	return base + strings.ToLower(ext)
}

func uniqueExportImageName(originalName, mimeType, id string, used map[string]int) string {
	name := sanitizeExportImageName(originalName, mimeType, id)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	count := used[name]
	if count == 0 {
		used[name] = 1
		return name
	}
	for {
		count++
		next := base + "-" + strconv.Itoa(count) + ext
		if used[next] == 0 {
			used[name] = count
			used[next] = 1
			return next
		}
	}
}

func createUniqueAssetsDir(baseDir string, now time.Time) (string, string, error) {
	baseName := formatAssetsDirName(now)
	for i := 0; ; i++ {
		name := baseName
		if i > 0 {
			name = baseName + "_" + strconv.Itoa(i+1)
		}
		path := filepath.Join(baseDir, name)
		err := os.Mkdir(path, 0700)
		if err == nil {
			return name, path, nil
		}
		if os.IsExist(err) {
			continue
		}
		return "", "", err
	}
}

func (a *App) exportMarkdownAttachments(content, exportDir string, now time.Time) (string, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return "", coreErr
	}

	attachmentIDs := collectAttachmentIDs(content)
	if len(attachmentIDs) == 0 {
		return content, nil
	}

	assetsDirName, assetsDirPath, err := createUniqueAssetsDir(exportDir, now)
	if err != nil {
		return "", err
	}

	fileNames := make(map[string]string, len(attachmentIDs))
	usedNames := map[string]int{}
	for _, id := range attachmentIDs {
		attachment, data, err := c.Attachments().GetData(id)
		if err != nil {
			return "", err
		}
		fileName := uniqueExportImageName(attachment.OriginalName, attachment.MIMEType, attachment.ID, usedNames)
		fileNames[id] = fileName
		if err := fsutil.WriteFileAtomic(filepath.Join(assetsDirPath, fileName), data, 0600); err != nil {
			return "", err
		}
	}

	return rewriteMarkdownAttachmentLinks(content, assetsDirName, fileNames), nil
}

func (a *App) ImportMarkdown() (*notes.Note, error) {
	c, coreErr := a.coreOrErr()
	if coreErr != nil {
		return nil, coreErr
	}

	a.UpdateActivity()

	openPath, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "导入 Markdown 文件",
		Filters: []runtime.FileFilter{
			{DisplayName: "Markdown 文件", Pattern: "*.md"},
		},
	})
	if err != nil {
		return nil, err
	}
	if openPath == "" {
		return nil, nil
	}

	content, err := os.ReadFile(openPath)
	if err != nil {
		return nil, err
	}

	title := markdown.ExtractTitle(openPath, string(content))
	return c.Notes().Create(title, string(content))
}
