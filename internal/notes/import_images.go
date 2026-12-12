package notes

import (
	"errors"
	"locknote/internal/attachments"
	"regexp"
	"strings"
)

const attachmentPrefix = "locknote-attachment://"

var attachmentURI = regexp.MustCompile(attachmentPrefix + `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

func (s *Service) importNote(content NoteContent, root string, key []byte, images *attachments.Service, mapped map[string]string) (err error) {
	created := make(map[string]string)
	linked := make(map[string]bool)
	defer func() {
		if err != nil {
			for oldID, newID := range created {
				delete(mapped, oldID)
				err = errors.Join(err, images.Delete(newID))
			}
		}
	}()
	content.Content = attachmentURI.ReplaceAllStringFunc(content.Content, func(uri string) string {
		if err != nil {
			return uri
		}
		oldID := strings.TrimPrefix(uri, attachmentPrefix)
		if mapped[oldID] == "" {
			var picture *attachments.Attachment
			picture, err = images.ImportImage(root, oldID, key)
			if err != nil {
				return uri
			}
			mapped[oldID] = picture.ID
			created[oldID] = picture.ID
		}
		linked[mapped[oldID]] = true
		return attachmentPrefix + mapped[oldID]
	})
	if err != nil {
		return err
	}
	note, err := s.Create(content.Title, content.Content)
	if err != nil {
		return err
	}
	for id := range linked {
		if err := images.AttachToNote(note.ID, id); err != nil {
			return errors.Join(err, s.Delete(note.ID))
		}
	}
	return nil
}
