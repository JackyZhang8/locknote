package database

import "time"

type BackupIndex struct {
	Version int
	Digests map[string]string
	Notes   map[string]*NoteMeta
	Images  map[string]*AttachmentMeta
	History []*NoteHistory
	Links   map[string][]string
}

func (d *DB) RestoreIndex(index BackupIndex) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, note := range index.Notes {
		_, err = tx.Exec(`INSERT INTO notes(id,cipher_path,created_at,updated_at,pinned,deleted_at,encrypted_title,encrypted_preview)
   VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET cipher_path=excluded.cipher_path,updated_at=excluded.updated_at,
   deleted_at=excluded.deleted_at,encrypted_title=excluded.encrypted_title,encrypted_preview=excluded.encrypted_preview`,
			note.ID, note.CipherPath, note.CreatedAt, note.UpdatedAt, boolToInt(note.Pinned), note.DeletedAt, note.EncryptedTitle, note.EncryptedPreview)
		if err != nil {
			return err
		}
	}
	for _, item := range index.History {
		_, err = tx.Exec(`INSERT INTO note_history(id,note_id,cipher_path,created_at) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET cipher_path=excluded.cipher_path`, item.ID, item.NoteID, item.CipherPath, item.CreatedAt)
		if err != nil {
			return err
		}
	}
	for _, picture := range index.Images {
		_, err = tx.Exec(`INSERT INTO attachments(id,original_name,mime_type,size,width,height,cipher_path,sha256,favorite,created_at,updated_at,deleted_at)
   VALUES(?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET cipher_path=excluded.cipher_path,deleted_at=excluded.deleted_at,
   size=excluded.size,sha256=excluded.sha256,mime_type=excluded.mime_type,width=excluded.width,height=excluded.height`,
			picture.ID, picture.OriginalName, picture.MIMEType, picture.Size, picture.Width, picture.Height, picture.CipherPath, picture.SHA256, boolToInt(picture.Favorite), picture.CreatedAt, picture.UpdatedAt, picture.DeletedAt)
		if err != nil {
			return err
		}
	}
	for noteID, ids := range index.Links {
		if _, err := tx.Exec(`DELETE FROM note_attachments WHERE note_id=?`, noteID); err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO note_attachments(note_id,attachment_id,created_at) SELECT ?,id,? FROM attachments WHERE id=?`, noteID, time.Now(), id); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(`DELETE FROM restore_undo`); err != nil {
		return err
	}
	return tx.Commit()
}
