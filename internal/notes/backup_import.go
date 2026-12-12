package notes

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"locknote/internal/apperror"
	"locknote/internal/attachments"
	"os"
	"path/filepath"
	"strings"
)

var (
	maxImportZipFileSize  int64 = 500 * 1024 * 1024
	maxImportZipTotalSize int64 = 4 * 1024 * 1024 * 1024
	maxImportZipEntries         = 100000
)

func (s *Service) ImportFromBackup(backupPath, displayKey string) (int, error) {
	key, err := s.getMasterKey()
	clear(key)
	if err != nil {
		return 0, err
	}

	candidates := s.crypto.DataKeyCandidates(displayKey)
	if len(candidates) == 0 {
		return 0, errors.New("无效的密钥格式")
	}

	tempDir, err := os.MkdirTemp("", "locknote-import-*")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(tempDir)

	if err := s.extractZip(backupPath, tempDir); err != nil {
		return 0, err
	}

	notesDir := filepath.Join(tempDir, "notes")
	if _, err := os.Stat(notesDir); err != nil {
		return 0, errors.New("备份文件格式无效：找不到笔记目录")
	}

	// 备份不包含校验文件，无法判断它是哪个版本的密钥派生的，
	// 因此依次尝试当前版本与历史版本，取第一个能导入的。
	var lastErr error
	for _, importKey := range candidates {
		importedCount, matched, importErr := s.importNotesWithKey(notesDir, importKey)
		if matched {
			s.ClearContentCache()
			return importedCount, importErr
		}
		lastErr = importErr
	}

	return 0, errors.Join(errors.New("无法导入任何笔记，请检查密钥是否正确"), lastErr)
}

func (s *Service) importNotesWithKey(notesDir string, importKey []byte) (int, bool, error) {
	images := attachments.NewService(s.db, s.dataDir)
	s.mu.RLock()
	images.SetMasterKey(s.masterKey)
	s.mu.RUnlock()
	defer images.SetMasterKey(nil)
	mapped := make(map[string]string)
	importedCount, failed := 0, 0
	matched := false
	var reasons []string
	failure := func(path string, err error) error {
		failed++
		if len(reasons) < 5 {
			reasons = append(reasons, filepath.Base(path)+": "+err.Error())
		}
		return nil
	}
	err := filepath.Walk(notesDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return failure(path, walkErr)
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".enc") {
			return nil
		}

		ciphertext, err := os.ReadFile(path)
		if err != nil {
			return failure(path, err)
		}

		plaintext, err := s.crypto.Decrypt(importKey, ciphertext)
		if err != nil {
			return failure(path, fmt.Errorf("解密失败: %w", err))
		}
		matched = true

		var noteContent NoteContent
		if err := json.Unmarshal(plaintext, &noteContent); err != nil {
			return failure(path, err)
		}

		if err := s.importNote(noteContent, filepath.Dir(notesDir), importKey, images, mapped); err != nil {
			return failure(path, err)
		}
		importedCount++
		return nil
	})
	if failed > 0 {
		err = fmt.Errorf("共 %d 项，已导入 %d 篇，失败 %d 项：%s", importedCount+failed, importedCount, failed, strings.Join(reasons, "; "))
	}
	return importedCount, matched, err
}

func (s *Service) extractZip(zipPath, destDir string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer reader.Close()

	if len(reader.File) > maxImportZipEntries {
		return apperror.Wrap(apperror.CodeBackupLimit, fmt.Errorf("zip contains too many entries (%d)", len(reader.File)))
	}
	root := filepath.Clean(destDir)
	var totalSize int64
	for _, file := range reader.File {
		if filepath.IsAbs(file.Name) {
			continue
		}
		cleanDestPath := filepath.Clean(filepath.Join(root, filepath.FromSlash(file.Name)))
		relative, err := filepath.Rel(root, cleanDestPath)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
			continue
		}

		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(cleanDestPath, 0700); err != nil {
				return err
			}
			continue
		}

		if maxImportZipFileSize < 0 || file.UncompressedSize64 > uint64(maxImportZipFileSize) {
			return apperror.Wrap(apperror.CodeBackupLimit, errors.New("file in zip exceeds size limit"))
		}
		remaining := maxImportZipTotalSize - totalSize
		limit := maxImportZipFileSize + 1
		if remaining < limit {
			limit = remaining + 1
		}
		if limit < 0 {
			limit = 0
		}

		if err := os.MkdirAll(filepath.Dir(cleanDestPath), 0700); err != nil {
			return err
		}

		destFile, err := os.OpenFile(cleanDestPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
		if err != nil {
			return err
		}

		srcFile, err := file.Open()
		if err != nil {
			destFile.Close()
			return err
		}

		copied, copyErr := io.Copy(destFile, io.LimitReader(srcFile, limit))
		sourceCloseErr := srcFile.Close()
		destCloseErr := destFile.Close()
		if copyErr != nil {
			return copyErr
		}
		if sourceCloseErr != nil {
			return sourceCloseErr
		}
		if destCloseErr != nil {
			return destCloseErr
		}
		if copied > maxImportZipFileSize {
			return apperror.Wrap(apperror.CodeBackupLimit, errors.New("file in zip exceeds size limit"))
		}
		totalSize += copied
		if totalSize > maxImportZipTotalSize {
			return apperror.Wrap(apperror.CodeBackupLimit, errors.New("zip exceeds total size limit"))
		}
	}

	return nil
}
