// https://github.com/JackyZhang8/locknote
// 一个简单、可靠、离线优先的桌面加密笔记软件。
// A simple, reliable, offline-first encrypted note-taking desktop app.
// core 包提供与平台无关的核心业务逻辑，可被桌面端和移动端复用。
package core

import (
	"fmt"
	"locknote/internal/apperror"
	"locknote/internal/attachments"
	"locknote/internal/backup"
	"locknote/internal/crypto"
	"locknote/internal/database"
	"locknote/internal/fsutil"
	"locknote/internal/notebooks"
	"locknote/internal/notes"
	"locknote/internal/smartviews"
	"locknote/internal/tags"
	"locknote/internal/todos"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const dataKeyVerifierPlaintext = "LOCKNOTE_DATAKEY_VERIFY_V1"
const minPasswordLength = 6

var errPasswordTooShort = apperror.ErrPasswordTooShort
var ErrVaultBusy = apperror.ErrVaultBusy

// LockCallback 是锁定时的回调函数类型，用于通知上层（如桌面端发送事件）
type LockCallback func()

// Core 是 LockNote 的核心业务逻辑层，与平台无关
type Core struct {
	vaultLock         *os.File
	db                *database.DB
	cryptoService     *crypto.Service
	noteService       *notes.Service
	tagService        *tags.Service
	notebookService   *notebooks.Service
	todoService       *todos.Service
	attachmentService *attachments.Service
	smartViewService  *smartviews.Service
	backupService     *backup.Service
	dataDir           string

	setupMu               sync.Mutex
	dailyMu               sync.Mutex
	settingsMu            sync.Mutex
	autoLockMinutes       int
	autoLockMinutesLoaded bool
	autoLockSettingsErr   error
	isUnlocked            bool
	dataKey               []byte
	mu                    sync.RWMutex
	lastActivity          time.Time
	lockTimer             *time.Timer
	lockCallback          LockCallback
	autoLockRequest       func()
}

// SetupResult 是初始化密码后的返回结果
type SetupResult struct {
	DataKey string `json:"dataKey"`
}

// New 创建一个新的 Core 实例
// dataDir: 数据目录路径（由上层根据平台决定）
func New(dataDir string) (*Core, error) {
	// 确保目录存在
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, apperror.Wrap(apperror.CodeVaultInit, fmt.Errorf("failed to create data dir: %w", err))
	}
	guard, err := os.OpenFile(filepath.Join(dataDir, ".locknote.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, apperror.Wrap(apperror.CodeVaultInit, err)
	}
	defer func() {
		if guard != nil {
			guard.Close()
		}
	}()
	if err := lockVault(guard); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "notes"), 0700); err != nil {
		return nil, apperror.Wrap(apperror.CodeVaultInit, fmt.Errorf("failed to create notes dir: %w", err))
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "attachments"), 0700); err != nil {
		return nil, apperror.Wrap(apperror.CodeVaultInit, fmt.Errorf("failed to create attachments dir: %w", err))
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "history"), 0700); err != nil {
		return nil, apperror.Wrap(apperror.CodeVaultInit, fmt.Errorf("failed to create history dir: %w", err))
	}

	// 处理旧版数据库迁移
	legacyDBPath := filepath.Join(dataDir, "notebase.db")
	dbPath := filepath.Join(dataDir, "locknote.db")
	if _, err := os.Stat(legacyDBPath); err == nil {
		if _, err := os.Stat(dbPath); os.IsNotExist(err) {
			_ = os.Rename(legacyDBPath, dbPath)
		}
	}

	db, err := database.New(dbPath)
	if err != nil {
		return nil, apperror.Wrap(apperror.CodeVaultInit, fmt.Errorf("failed to open database: %w", err))
	}

	c := &Core{
		vaultLock:         guard,
		db:                db,
		cryptoService:     crypto.NewService(),
		noteService:       notes.NewService(db, dataDir),
		tagService:        tags.NewService(db),
		notebookService:   notebooks.NewService(db),
		todoService:       todos.NewService(db),
		attachmentService: attachments.NewService(db, dataDir),
		smartViewService:  smartviews.NewService(db),
		dataDir:           dataDir,
		lastActivity:      time.Now(),
	}

	c.backupService = backup.NewIndexedService(dataDir, c.noteService, db)
	guard = nil
	return c, nil
}

// Close 关闭 Core，释放资源
func (c *Core) Close() {
	c.setupMu.Lock()
	defer c.setupMu.Unlock()
	if c.db != nil {
		c.db.Files.Lock()
		defer c.db.Files.Unlock()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clearSessionLocked()
	c.lockCallback = nil
	c.autoLockRequest = nil
	if c.db != nil {
		c.db.Close()
	}
	if c.vaultLock != nil {
		c.vaultLock.Close()
		c.vaultLock = nil
	}
}

// SetLockCallback 设置锁定时的回调函数
func (c *Core) SetLockCallback(cb LockCallback) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lockCallback = cb
}

func (c *Core) SetAutoLockRequest(request func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.autoLockRequest = request
}

// GetDataDir 返回数据目录路径
func (c *Core) GetDataDir() string {
	return c.dataDir
}

// ============ 安全与解锁相关 ============

// IsFirstRun 检查是否是首次运行（未设置主密码）
func (c *Core) IsFirstRun() (bool, error) {
	hasMasterPassword, err := c.db.HasMasterPassword()
	if err != nil {
		return false, err
	}
	return !hasMasterPassword, nil
}

func (c *Core) dataKeyVerifierFilePath() string {
	return filepath.Join(c.dataDir, "data_key_verifier")
}

func (c *Core) writeDataKeyVerifierFile(dataKey []byte) error {
	ciphertext, err := c.cryptoService.Encrypt(dataKey, []byte(dataKeyVerifierPlaintext))
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(c.dataKeyVerifierFilePath(), ciphertext, 0600)
}

func (c *Core) verifyDataKeyWithFile(dataKey []byte) (bool, error) {
	ciphertext, err := os.ReadFile(c.dataKeyVerifierFilePath())
	if err != nil {
		if os.IsNotExist(err) {
			return false, apperror.New(apperror.CodeKeyVerification, "verification file missing")
		}
		return false, err
	}

	plaintext, err := c.cryptoService.Decrypt(dataKey, ciphertext)
	if err != nil {
		return false, nil
	}
	return string(plaintext) == dataKeyVerifierPlaintext, nil
}

// SetupPassword 初始化主密码（首次运行时调用）
func (c *Core) SetupPassword(password, hint, displayKey string) (*SetupResult, error) {
	c.setupMu.Lock()
	defer c.setupMu.Unlock()

	hasMasterPassword, err := c.db.HasMasterPassword()
	if err != nil {
		return nil, apperror.Wrap(apperror.CodeVaultState, fmt.Errorf("无法读取密码库状态: %w", err))
	}
	if hasMasterPassword {
		return nil, apperror.New(apperror.CodeVaultExists, "密码库已存在，请使用解锁或恢复密钥重置")
	}
	if len([]rune(password)) < minPasswordLength {
		return nil, errPasswordTooShort
	}
	dataKey, err := c.cryptoService.ParseDisplayKeyV2(displayKey)
	if err != nil {
		return nil, apperror.New(apperror.CodeInvalidKeyFormat, "恢复密钥格式不正确，应为 16 位字母数字")
	}

	salt, err := c.cryptoService.GenerateSalt()
	if err != nil {
		return nil, err
	}

	passwordKey := c.cryptoService.DeriveKey(password, salt)

	encryptedDataKey, err := c.cryptoService.Encrypt(passwordKey, dataKey)
	if err != nil {
		return nil, err
	}

	verifier, err := c.cryptoService.Encrypt(passwordKey, []byte("LOCKNOTE_VERIFY"))
	if err != nil {
		return nil, err
	}

	if err := c.writeDataKeyVerifierFile(dataKey); err != nil {
		return nil, err
	}
	if err := c.db.InsertMasterPassword(salt, verifier, hint, encryptedDataKey); err != nil {
		_ = os.Remove(c.dataKeyVerifierFilePath())
		return nil, err
	}

	c.mu.Lock()
	c.dataKey = dataKey
	c.isUnlocked = true
	c.noteService.SetMasterKey(dataKey)
	c.todoService.SetMasterKey(dataKey)
	c.attachmentService.SetMasterKey(dataKey)
	c.lastActivity = time.Now()
	c.mu.Unlock()

	// startLockTimer 内部会获取锁，必须在释放锁后调用
	c.startLockTimer()

	return &SetupResult{
		DataKey: displayKey,
	}, nil
}

// VerifyDataKey 验证恢复密钥是否正确
func (c *Core) VerifyDataKey(displayKey string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	_, ok, err := c.resolveDataKey(displayKey)
	if err != nil {
		return false, err
	}
	return ok, nil
}

// resolveDataKey 依次用当前版本与历史版本的派生方式校验恢复密钥，
// 返回第一个与校验文件匹配的 dataKey。历史版本仅用于兼容旧密码库。
func (c *Core) resolveDataKey(displayKey string) ([]byte, bool, error) {
	for _, candidate := range c.cryptoService.DataKeyCandidates(displayKey) {
		ok, err := c.verifyDataKeyWithFile(candidate)
		if err != nil {
			return nil, false, err
		}
		if ok {
			return candidate, true, nil
		}
	}
	return nil, false, nil
}

// Unlock 使用密码解锁
func (c *Core) Unlock(password string) (bool, error) {
	c.setupMu.Lock()
	defer c.setupMu.Unlock()
	mp, err := c.db.GetMasterPassword()
	if err != nil {
		return false, err
	}
	passwordKey := c.cryptoService.DeriveKey(password, mp.Salt)

	_, err = c.cryptoService.Decrypt(passwordKey, mp.Verifier)
	if err != nil {
		return false, nil
	}

	dataKey, err := c.cryptoService.Decrypt(passwordKey, mp.EncryptedDataKey)
	if err != nil {
		return false, nil
	}

	c.mu.Lock()
	c.dataKey = dataKey
	c.isUnlocked = true
	c.noteService.SetMasterKey(dataKey)
	c.todoService.SetMasterKey(dataKey)
	c.attachmentService.SetMasterKey(dataKey)
	c.lastActivity = time.Now()
	c.mu.Unlock()

	// startLockTimer 内部会获取锁，必须在释放锁后调用
	c.startLockTimer()

	return true, nil
}

// Lock 锁定应用，清除内存中的密钥
func (c *Core) Lock() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clearSessionLocked()
}

func (c *Core) clearSessionLocked() {
	c.isUnlocked = false
	if c.dataKey != nil {
		for i := range c.dataKey {
			c.dataKey[i] = 0
		}
		c.dataKey = nil
	}
	c.noteService.SetMasterKey(nil)
	c.todoService.SetMasterKey(nil)
	c.attachmentService.SetMasterKey(nil)
	if c.lockTimer != nil {
		c.lockTimer.Stop()
		c.lockTimer = nil
	}
}

// IsUnlocked 检查是否已解锁
func (c *Core) IsUnlocked() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.isUnlocked
}

// GetPasswordHint 获取密码提示
func (c *Core) GetPasswordHint() (string, error) {
	mp, err := c.db.GetMasterPassword()
	if err != nil {
		return "", err
	}
	return mp.Hint, nil
}

// ChangePassword 修改密码（需要旧密码）
func (c *Core) ChangePassword(oldPassword, newPassword, newHint string) error {
	if len([]rune(newPassword)) < minPasswordLength {
		return errPasswordTooShort
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	mp, err := c.db.GetMasterPassword()
	if err != nil {
		return err
	}

	oldPasswordKey := c.cryptoService.DeriveKey(oldPassword, mp.Salt)
	_, err = c.cryptoService.Decrypt(oldPasswordKey, mp.Verifier)
	if err != nil {
		return apperror.New(apperror.CodeWrongOldPassword, "旧密码不正确")
	}

	dataKey, err := c.cryptoService.Decrypt(oldPasswordKey, mp.EncryptedDataKey)
	if err != nil {
		return err
	}

	ok, verifyErr := c.verifyDataKeyWithFile(dataKey)
	if verifyErr != nil {
		return apperror.Wrap(apperror.CodeKeyVerification, fmt.Errorf("data key verification failed: %w", verifyErr))
	}
	if !ok {
		return apperror.New(apperror.CodeKeyVerification, "decrypted data key does not match verifier")
	}

	newSalt, err := c.cryptoService.GenerateSalt()
	if err != nil {
		return err
	}

	newPasswordKey := c.cryptoService.DeriveKey(newPassword, newSalt)

	newEncryptedDataKey, err := c.cryptoService.Encrypt(newPasswordKey, dataKey)
	if err != nil {
		return err
	}

	newVerifier, err := c.cryptoService.Encrypt(newPasswordKey, []byte("LOCKNOTE_VERIFY"))
	if err != nil {
		return err
	}

	err = c.db.UpdateMasterPassword(newSalt, newVerifier, newHint, newEncryptedDataKey)
	if err != nil {
		return err
	}

	c.dataKey = dataKey
	return nil
}

// ResetPasswordWithDataKey 使用恢复密钥重置密码
func (c *Core) ResetPasswordWithDataKey(displayKey, newPassword, newHint string) error {
	if len([]rune(newPassword)) < minPasswordLength {
		return errPasswordTooShort
	}

	c.mu.Lock()

	dataKey, ok, err := c.resolveDataKey(displayKey)
	if err != nil {
		c.mu.Unlock()
		return err
	}
	if !ok {
		c.mu.Unlock()
		return apperror.New(apperror.CodeWrongKey, "密钥不正确")
	}

	newSalt, err := c.cryptoService.GenerateSalt()
	if err != nil {
		c.mu.Unlock()
		return err
	}

	newPasswordKey := c.cryptoService.DeriveKey(newPassword, newSalt)

	newEncryptedDataKey, err := c.cryptoService.Encrypt(newPasswordKey, dataKey)
	if err != nil {
		c.mu.Unlock()
		return err
	}

	newVerifier, err := c.cryptoService.Encrypt(newPasswordKey, []byte("LOCKNOTE_VERIFY"))
	if err != nil {
		c.mu.Unlock()
		return err
	}

	err = c.db.UpdateMasterPassword(newSalt, newVerifier, newHint, newEncryptedDataKey)
	if err != nil {
		c.mu.Unlock()
		return err
	}

	c.dataKey = dataKey
	c.isUnlocked = true
	c.noteService.SetMasterKey(dataKey)
	c.todoService.SetMasterKey(dataKey)
	c.attachmentService.SetMasterKey(dataKey)
	c.mu.Unlock()

	// startLockTimer 内部会获取锁，必须在释放锁后调用
	c.startLockTimer()

	return nil
}

// UpdateActivity 更新最后活动时间（用于自动锁定计时）
func (c *Core) UpdateActivity() {
	c.mu.Lock()
	c.lastActivity = time.Now()
	c.mu.Unlock()
	c.startLockTimer()
}

func (c *Core) startLockTimer() {
	c.settingsMu.Lock()
	if !c.autoLockMinutesLoaded {
		settings, err := c.db.GetSettings()
		c.autoLockMinutesLoaded = true
		if err != nil {
			c.autoLockSettingsErr = err
		} else {
			c.autoLockMinutes = settings.AutoLockMinutes
		}
	}
	autoLockMinutes := c.autoLockMinutes
	settingsErr := c.autoLockSettingsErr
	c.settingsMu.Unlock()
	if settingsErr != nil {
		log.Printf("failed to read auto-lock setting: %v", settingsErr)
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.lockTimer != nil {
		c.lockTimer.Stop()
		c.lockTimer = nil
	}

	if autoLockMinutes <= 0 || !c.isUnlocked {
		return
	}

	autoLockDuration := time.Duration(autoLockMinutes) * time.Minute

	c.lockTimer = time.AfterFunc(autoLockDuration, func() {
		c.mu.RLock()
		elapsed := time.Since(c.lastActivity)
		unlocked := c.isUnlocked
		cb := c.lockCallback
		request := c.autoLockRequest
		c.mu.RUnlock()

		if !unlocked {
			return
		}

		if elapsed >= autoLockDuration {
			if request != nil {
				request()
				c.startLockTimer()
				return
			}
			c.Lock()
			if cb != nil {
				cb()
			}
		} else {
			c.startLockTimer()
		}
	})
}

// GenerateDataKey 生成一个新的恢复密钥（用于首次设置时）
func (c *Core) GenerateDataKey() (string, error) {
	return c.cryptoService.GenerateDataKey()
}

// ============ 笔记相关（代理到 noteService）============

// Notes 返回笔记服务（供上层直接调用笔记相关方法）
func (c *Core) Notes() *notes.Service {
	return c.noteService
}

// ============ 标签相关（代理到 tagService）============

// Tags 返回标签服务
func (c *Core) Tags() *tags.Service {
	return c.tagService
}

// ============ 笔记本相关（代理到 notebookService）============

// Notebooks 返回笔记本服务
func (c *Core) Notebooks() *notebooks.Service {
	return c.notebookService
}

// ============ 待办相关（代理到 todoService）============

// Todos 返回待办服务
func (c *Core) Todos() *todos.Service {
	return c.todoService
}

// Attachments 返回附件服务
func (c *Core) Attachments() *attachments.Service {
	return c.attachmentService
}

// ============ 智能视图相关（代理到 smartViewService）============

// SmartViews 返回智能视图服务
func (c *Core) SmartViews() *smartviews.Service {
	return c.smartViewService
}

// ============ 备份相关（代理到 backupService）============

// Backup 返回备份服务
func (c *Core) Backup() *backup.Service {
	return c.backupService
}

func (c *Core) MaintainDatabase(compact bool) (int64, error) {
	if !c.IsUnlocked() {
		return 0, os.ErrPermission
	}
	if compact {
		if err := c.db.Compact(c.backupService.CheckDataSpace); err != nil {
			return 0, err
		}
	}
	return c.db.FreePageBytes()
}

func (c *Core) RestoreBackup(path string) error {
	c.mu.RLock()
	key := append([]byte(nil), c.dataKey...)
	defer clear(key)
	c.mu.RUnlock()
	if key == nil {
		return apperror.ErrUnlockRequired
	}
	if err := c.backupService.RestoreBackup(path, c.cryptoService, key); err != nil {
		return err
	}
	c.noteService.ClearContentCache()
	return nil
}

// ============ 设置相关 ============

// GetSettings 获取设置
func (c *Core) GetSettings() (*database.Settings, error) {
	return c.db.GetSettings()
}

// UpdateSettings 更新设置
func (c *Core) UpdateSettings(s *database.Settings) error {
	err := c.db.UpdateSettings(s)
	if err != nil {
		return err
	}
	c.settingsMu.Lock()
	c.autoLockMinutes = s.AutoLockMinutes
	c.autoLockMinutesLoaded = true
	c.autoLockSettingsErr = nil
	c.settingsMu.Unlock()
	// 设置更新后重启计时器，使新的 autoLockMinutes 立即生效
	c.startLockTimer()
	return nil
}
