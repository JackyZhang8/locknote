package notes

import (
	"encoding/json"
	"locknote/internal/fsutil"
	"os"
	"path/filepath"
)

func (s *Service) MigrateOldNotes() (int, error) {
	s.db.Files.Lock()
	defer s.db.Files.Unlock()
	key, err := s.getMasterKey()
	defer clear(key)
	if err != nil {
		return 0, err
	}

	metas, err := s.db.ListNotes(true)
	if err != nil {
		return 0, err
	}

	migratedCount := 0
	for _, meta := range metas {
		needsUpdate := false
		oldPath := filepath.Join(s.dataDir, meta.CipherPath)

		// Check if file needs to be moved to new directory structure
		newCipherPath := s.buildCipherPath("notes", meta.ID)
		if meta.CipherPath != newCipherPath {
			newFullPath := filepath.Join(s.dataDir, newCipherPath)

			// Only migrate if old file exists and new path is different
			if _, err := os.Stat(oldPath); err == nil {
				if err := os.MkdirAll(filepath.Dir(newFullPath), 0700); err != nil {
					continue
				}

				// Copy file to new location
				ciphertext, err := os.ReadFile(oldPath)
				if err != nil {
					continue
				}

				if err := fsutil.WriteFileAtomic(newFullPath, ciphertext, 0600); err != nil {
					continue
				}

				// Remove old file after successful copy
				os.Remove(oldPath)

				meta.CipherPath = newCipherPath
				needsUpdate = true
			}
		}

		// Check if encrypted_title/preview needs to be populated
		if meta.EncryptedTitle == nil {
			fullPath := filepath.Join(s.dataDir, meta.CipherPath)
			ciphertext, err := os.ReadFile(fullPath)
			if err != nil {
				continue
			}

			plaintext, err := s.crypto.Decrypt(key, ciphertext)
			if err != nil {
				continue
			}

			var noteContent NoteContent
			if err := json.Unmarshal(plaintext, &noteContent); err != nil {
				continue
			}

			encryptedTitle, err := s.crypto.Encrypt(key, []byte(noteContent.Title))
			if err != nil {
				continue
			}

			preview := s.extractPreview(noteContent.Content)
			encryptedPreview, err := s.crypto.Encrypt(key, []byte(preview))
			if err != nil {
				continue
			}

			meta.EncryptedTitle = encryptedTitle
			meta.EncryptedPreview = encryptedPreview
			needsUpdate = true
		}

		if needsUpdate {
			if err := s.db.UpdateNote(meta); err != nil {
				continue
			}
			migratedCount++
		}
	}

	return migratedCount, nil
}
