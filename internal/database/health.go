package database

import (
	"database/sql"
	"errors"
)

func (d *DB) FreePageBytes() (int64, error) {
	var size int64
	err := d.db.QueryRow(`SELECT freelist_count * page_size FROM pragma_freelist_count, pragma_page_size`).Scan(&size)
	return size, err
}

func (d *DB) Compact(checkSpace func(int64) error) error {
	d.Files.Lock()
	defer d.Files.Unlock()
	free, err := d.FreePageBytes()
	if err != nil || free == 0 {
		return err
	}
	ok, err := d.CheckIntegrity()
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("数据库完整性检查失败，已取消压缩")
	}
	var size int64
	if err := d.db.QueryRow(`SELECT page_count * page_size FROM pragma_page_count, pragma_page_size`).Scan(&size); err != nil {
		return err
	}
	if err := checkSpace(2 * size); err != nil {
		return err
	}
	if _, err := d.db.Exec(`VACUUM`); err != nil {
		return err
	}
	_, err = d.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}

func (d *DB) CheckIntegrity() (bool, error) {
	var result string
	if err := d.db.QueryRow(`PRAGMA quick_check(1)`).Scan(&result); err != nil {
		return false, err
	}
	var violation int
	err := d.db.QueryRow(`SELECT 1 FROM pragma_foreign_key_check LIMIT 1`).Scan(&violation)
	if err == sql.ErrNoRows {
		return result == "ok", nil
	}
	return false, err
}

func (d *DB) VisitContent(visit func(kind, id, path, digest string) error) error {
	rows, err := d.db.Query(`SELECT 'note',id,cipher_path,'' FROM notes
 UNION ALL SELECT 'history',id,cipher_path,'' FROM note_history
 UNION ALL SELECT 'image',id,cipher_path,coalesce(sha256,'') FROM attachments`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, id, path, digest string
		if err := rows.Scan(&kind, &id, &path, &digest); err != nil {
			return err
		}
		if err := visit(kind, id, path, digest); err != nil {
			return err
		}
	}
	return rows.Err()
}
