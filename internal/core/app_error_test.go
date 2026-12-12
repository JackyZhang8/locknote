package core

import (
	"errors"
	"locknote/internal/apperror"
	"testing"
)

func TestSetupErrorCompatibility(t *testing.T) {
	vault := newTestCore(t)
	_, err := vault.SetupPassword("short", "", "")
	if !errors.Is(err, errPasswordTooShort) || apperror.CodeOf(err) != "PASSWORD_TOO_SHORT" || err.Error() != "密码长度不能少于6个字符" {
		t.Fatal("password validation lost its code, sentinel or original message")
	}
	_, err = vault.SetupPassword("long enough", "", "private")
	if apperror.CodeOf(err) != "INVALID_KEY_FORMAT" || apperror.PublicMessage(err) != "恢复密钥格式不正确，应为 16 位字母数字" {
		t.Fatal("recovery key validation should use a fixed public message")
	}
}
