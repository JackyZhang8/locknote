package database

type Draft struct {
	ID   string
	Body []byte
}

func (d *DB) SaveDraft(id, noteID string, body []byte) error {
	_, err := d.db.Exec(`INSERT INTO note_drafts(id,note_id,body) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET body=excluded.body`, id, noteID, body)
	return err
}

func (d *DB) DraftIDs() ([]string, error) {
	rows, err := d.db.Query(`SELECT id FROM note_drafts ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (d *DB) Drafts() ([]Draft, error) {
	rows, err := d.db.Query(`SELECT id,body FROM note_drafts ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var drafts []Draft
	for rows.Next() {
		var draft Draft
		if err := rows.Scan(&draft.ID, &draft.Body); err != nil {
			return nil, err
		}
		drafts = append(drafts, draft)
	}
	return drafts, rows.Err()
}

func (d *DB) DraftBody(id string) ([]byte, error) {
	var body []byte
	err := d.db.QueryRow(`SELECT body FROM note_drafts WHERE id=?`, id).Scan(&body)
	return body, err
}
