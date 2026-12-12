package core

import (
	"errors"
	"testing"

	"locknote/internal/apperror"
	"locknote/internal/attachments"
)

func TestLockedServicesShareError(t *testing.T) {
	vault := newTestCore(t)
	_, noteErr := vault.Notes().Create("title", "body")
	_, todoErr := vault.Todos().List()
	_, imageErr := vault.Attachments().CreateImage(attachments.CreateImageInput{})
	for service, err := range map[string]error{"notes": noteErr, "todos": todoErr, "attachments": imageErr} {
		if !errors.Is(err, apperror.ErrNotUnlocked) || err.Error() != "not unlocked" {
			t.Errorf("%s: expected compatible locked error, got %v", service, err)
		}
	}
}
