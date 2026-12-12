package apperror

import "errors"

const (
	CodeAppNotReady      = "APP_NOT_READY"
	CodeNotUnlocked      = "NOT_UNLOCKED"
	CodeEditConflict     = "EDIT_CONFLICT"
	CodeVaultBusy        = "VAULT_BUSY"
	CodeVaultExists      = "VAULT_EXISTS"
	CodeVaultInit        = "VAULT_INIT_FAILED"
	CodeVaultState       = "VAULT_STATE_FAILED"
	CodePasswordTooShort = "PASSWORD_TOO_SHORT"
	CodeWrongOldPassword = "WRONG_OLD_PASSWORD"
	CodeInvalidKeyFormat = "INVALID_KEY_FORMAT"
	CodeWrongKey         = "WRONG_KEY"
	CodeKeyVerification  = "KEY_VERIFICATION_FAILED"
	CodeLowSpace         = "LOW_SPACE"
	CodeBackupDirectory  = "INVALID_BACKUP_DIRECTORY"
	CodeBackupLimit      = "BACKUP_LIMIT_EXCEEDED"
	CodeBackupChanged    = "BACKUP_FILE_CHANGED"
	CodeBackupVerify     = "BACKUP_VERIFY_FAILED"
	CodeBackupEmpty      = "BACKUP_EMPTY"
	CodeBackupWrongVault = "BACKUP_WRONG_VAULT"
	CodeRollbackFailed   = "ROLLBACK_FAILED"
)

var (
	ErrNotUnlocked      = New(CodeNotUnlocked, "not unlocked")
	ErrUnlockRequired   = New(CodeNotUnlocked, "请先解锁")
	ErrEditConflict     = New(CodeEditConflict, "EDIT_CONFLICT")
	ErrAppNotReady      = New(CodeAppNotReady, "应用尚未就绪，请稍候重试")
	ErrVaultBusy        = New(CodeVaultBusy, "该密码库已由其他实例打开，请先关闭该实例")
	ErrPasswordTooShort = New(CodePasswordTooShort, "密码长度不能少于6个字符")
	ErrLowSpace         = New(CodeLowSpace, "磁盘可用空间不足，请释放空间后重试")
)

type codedError struct {
	code    string
	message string
	cause   error
}

func (err *codedError) Error() string { return err.cause.Error() }
func (err *codedError) Unwrap() error { return err.cause }
func (err *codedError) Is(target error) bool {
	other, ok := target.(*codedError)
	return ok && err.code != "" && err.code == other.code
}

func New(code, publicMessage string) error {
	return &codedError{code, publicMessage, errors.New(publicMessage)}
}

var publicMessages = map[string]string{
	CodeVaultInit:       "密码库初始化失败",
	CodeVaultState:      "无法读取密码库状态",
	CodeKeyVerification: "data key verification failed",
	CodeBackupChanged:   "备份期间文件发生变化",
	CodeBackupVerify:    "备份写后校验失败",
	CodeRollbackFailed:  "回滚失败，已保留快照，重启后重试",
	CodeBackupLimit:     "备份超过恢复容量限制",
}

func Wrap(code string, cause error) error {
	if cause == nil {
		return nil
	}
	message := publicMessages[code]
	if message == "" {
		message = code
	}
	return &codedError{code, message, cause}
}

func CodeOf(err error) string {
	var coded *codedError
	if errors.As(err, &coded) {
		return coded.code
	}
	return ""
}

func PublicMessage(err error) string {
	if err == nil {
		return ""
	}
	var coded *codedError
	if !errors.As(err, &coded) {
		return err.Error()
	}
	return coded.message
}
