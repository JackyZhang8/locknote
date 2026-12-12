package database

import "database/sql"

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
