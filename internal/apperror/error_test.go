package apperror

import (
	"errors"
	"fmt"
	"testing"
)

func TestCodesPreserveCausesAndLegacyText(t *testing.T) {
	cause := errors.New("private/file.enc")
	err := Wrap(CodeBackupVerify, fmt.Errorf("备份写后校验失败: %w", cause))
	if err.Error() != "备份写后校验失败: private/file.enc" || !errors.Is(err, cause) {
		t.Fatal("wrapping changed the original error")
	}
	joined := errors.Join(errors.New("other"), err, ErrEditConflict)
	if CodeOf(joined) != "BACKUP_VERIFY_FAILED" || PublicMessage(joined) != "备份写后校验失败" {
		t.Fatal("joined error did not use the first safe message")
	}
	if Wrap(CodeBackupVerify, nil) != nil || CodeOf(nil) != "" || CodeOf(cause) != "" {
		t.Fatal("nil or unknown error acquired a code")
	}
}

func TestLegacySentinels(t *testing.T) {
	if ErrEditConflict.Error() != "EDIT_CONFLICT" || ErrNotUnlocked.Error() != "not unlocked" {
		t.Fatal("changed legacy sentinel text")
	}
	err := fmt.Errorf("save: %w", ErrEditConflict)
	if !errors.Is(err, ErrEditConflict) || CodeOf(err) != "EDIT_CONFLICT" || PublicMessage(err) != "EDIT_CONFLICT" {
		t.Fatal("lost conflict sentinel")
	}
}
