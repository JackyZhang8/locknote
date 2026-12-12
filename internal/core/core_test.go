package core

import (
	"locknote/internal/backup"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCloseClearsSession(t *testing.T) {
	vault := newTestCore(t)
	if _, err := vault.SetupPassword("original-pass", "", "ABCDEFGHJKMNPQRS"); err != nil {
		t.Fatal(err)
	}
	vault.SetAutoLockRequest(func() {})
	vault.Close()
	vault.Close()
	if vault.IsUnlocked() || vault.dataKey != nil || vault.lockTimer != nil || vault.autoLockRequest != nil {
		t.Fatal("closed vault retained session resources")
	}
}

func TestMaintenanceProgress(t *testing.T) {
	vault := newTestCore(t)
	if _, err := vault.SetupPassword("original-pass", "", "ABCDEFGHJKMNPQRS"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, err := vault.Notes().Create("sample", "body"); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	progress := func(done int) {
		count++
		if done != count {
			t.Fatal(done, count)
		}
	}
	if err := vault.Backup().CreateBackupWithProgress(filepath.Join(t.TempDir(), "test.zip"), progress); err != nil || count != 3 {
		t.Fatal(err, count)
	}
	count = 0
	if _, err := vault.Notes().CheckHealthWithProgress(progress); err != nil || count != 3 {
		t.Fatal(err, count)
	}
}

func TestUnusedImagesProtectHistoryAndDrafts(t *testing.T) {
	vault := newTestCore(t)
	if _, err := vault.SetupPassword("original-pass", "", "ABCDEFGHJKMNPQRS"); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for range 3 {
		image, err := vault.Attachments().CreateImageFromDataURL("", "sample.png", testImageURL)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, image.ID)
	}
	note, err := vault.Notes().Create("sample", "locknote-attachment://"+ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vault.Notes().Update(note.ID, "sample", "changed"); err != nil {
		t.Fatal(err)
	}
	if err := vault.Notes().SaveDraft(note.ID, "sample", "locknote-attachment://"+ids[1]); err != nil {
		t.Fatal(err)
	}
	unused, err := vault.Notes().UnusedImages()
	if err != nil || len(unused) != 1 || unused[0] != ids[2] {
		t.Fatal(unused, err)
	}
	meta, err := vault.db.GetNote(note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(vault.dataDir, meta.CipherPath)); err != nil {
		t.Fatal(err)
	}
	if _, err := vault.Notes().UnusedImages(); err == nil {
		t.Fatal("accepted an incomplete reference scan")
	}
}

func TestBackupRejectsMissingOrSubstitutedContent(t *testing.T) {
	vault := newTestCore(t)
	if _, err := vault.SetupPassword("original-pass", "", "ABCDEFGHJKMNPQRS"); err != nil {
		t.Fatal(err)
	}
	note, err := vault.Notes().Create("one", "one")
	if err != nil {
		t.Fatal(err)
	}
	meta, err := vault.db.GetNote(note.ID)
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "archive.zip")
	if err := vault.Backup().CreateBackup(archive); err != nil {
		t.Fatal(err)
	}
	temp, err := vault.Backup().ExtractBackupToTemp(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer vault.Backup().CleanupTempDir(temp)
	other, err := vault.cryptoService.Encrypt(vault.dataKey, []byte(`{"title":"two","content":"two"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(temp, meta.CipherPath), other, 0600); err != nil {
		t.Fatal(err)
	}
	if err := vault.Notes().RestoreBackupIndex(temp, vault.dataKey); err == nil {
		t.Error("accepted substituted ciphertext")
	}
	if err := os.Remove(filepath.Join(vault.dataDir, meta.CipherPath)); err != nil {
		t.Fatal(err)
	}
	if err := vault.Backup().CreateBackup(archive); err == nil {
		t.Error("published incomplete archive")
	}
}

func TestLegacyRestoreAndFailedIndexRollback(t *testing.T) {
	vault := newTestCore(t)
	if _, err := vault.SetupPassword("original-pass", "", "ABCDEFGHJKMNPQRS"); err != nil {
		t.Fatal(err)
	}
	note, err := vault.Notes().Create("legacy", "old")
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "legacy.zip")
	if err := backup.NewService(vault.dataDir).CreateBackup(archive); err != nil {
		t.Fatal(err)
	}
	if err := vault.Notes().Delete(note.ID); err != nil {
		t.Fatal(err)
	}
	if err := vault.RestoreBackup(archive); err != nil {
		t.Fatal(err)
	}
	if _, err := vault.Notes().Update(note.ID, "current", "current"); err != nil {
		t.Fatal(err)
	}
	temp, err := vault.Backup().ExtractBackupToTemp(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer vault.Backup().CleanupTempDir(temp)
	invalid, err := vault.cryptoService.Encrypt(vault.dataKey, []byte("invalid"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(temp, "notes", "invalid.enc"), invalid, 0600); err != nil {
		t.Fatal(err)
	}
	if err := backup.NewService(temp).CreateBackup(archive); err != nil {
		t.Fatal(err)
	}
	if err := vault.RestoreBackup(archive); err == nil {
		t.Fatal("accepted corrupt backup")
	}
	vault.Notes().ClearContentCache()
	if current, err := vault.Notes().Get(note.ID); err != nil || current.Content != "current" {
		t.Fatalf("current: %+v %v", current, err)
	}
}

const testImageURL = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func TestImportSharedImageAcrossVaults(t *testing.T) {
	source, target := newTestCore(t), newTestCore(t)
	setup, err := source.SetupPassword("original-pass", "", "ABCDEFGHJKMNPQRS")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := target.SetupPassword("target-pass", "", "23456789ABCDEFGH"); err != nil {
		t.Fatal(err)
	}
	picture, err := source.Attachments().CreateImageFromDataURL("", "sample.png", testImageURL)
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"one", "two"} {
		if _, err := source.Notes().Create(title, "![image](locknote-attachment://"+picture.ID+")"); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "images.zip")
	if err := source.Backup().CreateBackup(path); err != nil {
		t.Fatal(err)
	}
	if count, err := target.Notes().ImportFromBackup(path, setup.DataKey); err != nil || count != 2 {
		t.Fatalf("count %d: %v", count, err)
	}
	images, err := target.Attachments().ListImages()
	if err != nil || len(images) != 1 || images[0].ReferenceCount != 2 || images[0].ID == picture.ID {
		t.Fatalf("images: %+v %v", images, err)
	}
	if data, err := target.Attachments().GetDataURL(images[0].ID); err != nil || data != testImageURL {
		t.Fatalf("image: %v", err)
	}
	notes, err := target.Notes().List()
	if err != nil || len(notes) != 2 {
		t.Fatal(err)
	}
	for _, note := range notes {
		full, err := target.Notes().Get(note.ID)
		if err != nil || !strings.Contains(full.Content, images[0].ID) {
			t.Fatalf("note: %+v %v", full, err)
		}
	}
}

func newTestCore(t *testing.T) *Core {
	t.Helper()
	c, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("create core: %v", err)
	}
	t.Cleanup(c.Close)
	return c
}

func TestRestoreRebuildsDeletedRecords(t *testing.T) {
	vault := newTestCore(t)
	if _, err := vault.SetupPassword("original-pass", "", "ABCDEFGHJKMNPQRS"); err != nil {
		t.Fatal(err)
	}
	note, err := vault.Notes().Create("first", "original")
	if err != nil {
		t.Fatal(err)
	}
	picture, err := vault.Attachments().CreateImageFromDataURL(note.ID, "sample.png", testImageURL)
	if err != nil {
		t.Fatal(err)
	}
	body := "![image](locknote-attachment://" + picture.ID + ")"
	if _, err := vault.Notes().Update(note.ID, "saved", body); err != nil {
		t.Fatal(err)
	}
	other, err := vault.Notes().Create("before", "before")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "backup.zip")
	if err := vault.Backup().CreateBackup(path); err != nil {
		t.Fatal(err)
	}
	if err := vault.Notes().Delete(note.ID); err != nil {
		t.Fatal(err)
	}
	if err := vault.Attachments().Delete(picture.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := vault.Notes().Update(other.ID, "after", "after"); err != nil {
		t.Fatal(err)
	}
	if _, err := vault.Notes().Create("new", "new"); err != nil {
		t.Fatal(err)
	}
	if err := vault.RestoreBackup(path); err != nil {
		t.Fatal(err)
	}
	listed, err := vault.Notes().List()
	if err != nil || len(listed) != 3 {
		t.Fatalf("restored %d: %v", len(listed), err)
	}
	for _, entry := range listed {
		if entry.ID == other.ID && entry.Title != "before" {
			t.Fatal("stale title")
		}
	}
	if restored, err := vault.Notes().Get(note.ID); err != nil || restored.Content != body {
		t.Fatalf("restored: %+v %v", restored, err)
	}
	if history, err := vault.Notes().GetHistory(note.ID); err != nil || len(history) != 1 {
		t.Fatalf("history: %+v %v", history, err)
	}
	if data, err := vault.Attachments().GetDataURL(picture.ID); err != nil || data != testImageURL {
		t.Fatalf("picture: %v", err)
	}
}

func TestSetupPasswordCannotOverwriteExistingVault(t *testing.T) {
	c := newTestCore(t)
	result, err := c.SetupPassword("original-pass", "", "ABCDEFGHJKMNPQRS")
	if err != nil {
		t.Fatalf("setup password: %v", err)
	}
	firstRun, err := c.IsFirstRun()
	if err != nil || firstRun {
		t.Fatalf("IsFirstRun() = %v, %v; want false, nil", firstRun, err)
	}
	if _, err := c.SetupPassword("replacement-pass", "", "23456789ABCDEFGH"); err == nil {
		t.Fatal("expected second setup to be rejected")
	}
	c.Lock()
	unlocked, err := c.Unlock("original-pass")
	if err != nil || !unlocked {
		t.Fatalf("original password unlock = %v, %v; want true, nil", unlocked, err)
	}
	if _, err := c.cryptoService.ParseDisplayKeyV2(result.DataKey); err != nil {
		t.Fatalf("setup returned invalid recovery key: %v", err)
	}
}

func TestSetupPasswordRejectsInvalidDisplayKeyWithoutVerifier(t *testing.T) {
	c := newTestCore(t)
	if _, err := c.SetupPassword("valid-pass", "", "1234"); err == nil {
		t.Fatal("expected invalid display key to be rejected")
	}
	firstRun, err := c.IsFirstRun()
	if err != nil || !firstRun {
		t.Fatalf("IsFirstRun() = %v, %v; want true, nil", firstRun, err)
	}
	if _, err := os.Stat(c.dataKeyVerifierFilePath()); !os.IsNotExist(err) {
		t.Fatalf("verifier file stat error = %v, want not-exist", err)
	}
}

func TestSetupPasswordVerifierWriteFailureLeavesVaultUninitialized(t *testing.T) {
	c := newTestCore(t)
	if err := os.Mkdir(c.dataKeyVerifierFilePath(), 0700); err != nil {
		t.Fatalf("create verifier directory: %v", err)
	}
	if _, err := c.SetupPassword("valid-pass", "", "ABCDEFGHJKMNPQRS"); err == nil {
		t.Fatal("expected verifier write failure")
	}
	firstRun, err := c.IsFirstRun()
	if err != nil || !firstRun {
		t.Fatalf("IsFirstRun() = %v, %v; want true, nil", firstRun, err)
	}
}

func TestUnlockChangePasswordResetAndLock(t *testing.T) {
	c := newTestCore(t)
	setup, err := c.SetupPassword("original-pass", "", "ABCDEFGHJKMNPQRS")
	if err != nil {
		t.Fatalf("setup password: %v", err)
	}
	c.Lock()
	if unlocked, err := c.Unlock("wrong-pass"); err != nil || unlocked {
		t.Fatalf("wrong password unlock = %v, %v; want false, nil", unlocked, err)
	}
	if err := c.ChangePassword("original-pass", "changed-pass", "new hint"); err != nil {
		t.Fatalf("change password: %v", err)
	}
	c.Lock()
	if unlocked, err := c.Unlock("changed-pass"); err != nil || !unlocked {
		t.Fatalf("changed password unlock = %v, %v; want true, nil", unlocked, err)
	}
	c.Lock()
	if err := c.ResetPasswordWithDataKey(setup.DataKey, "reset-pass", "reset hint"); err != nil {
		t.Fatalf("reset password: %v", err)
	}
	c.Lock()
	if unlocked, err := c.Unlock("reset-pass"); err != nil || !unlocked {
		t.Fatalf("reset password unlock = %v, %v; want true, nil", unlocked, err)
	}
	c.Lock()
	if c.IsUnlocked() {
		t.Fatal("core remained unlocked after Lock")
	}
}

func TestSetupPasswordVerifierPathIsInDataDirectory(t *testing.T) {
	c := newTestCore(t)
	if filepath.Dir(c.dataKeyVerifierFilePath()) != c.dataDir {
		t.Fatalf("verifier path %q is not in data directory %q", c.dataKeyVerifierFilePath(), c.dataDir)
	}
}

func TestVerifyDataKeyNormalizesInput(t *testing.T) {
	c := newTestCore(t)
	const key = "ABCDEFGHJKMNPQRS"
	if _, err := c.SetupPassword("valid-pass", "", key); err != nil {
		t.Fatalf("setup password: %v", err)
	}

	for _, variant := range []string{"abcdefghjkmnpqrs", "ABCD-EFGH-JKMN-PQRS", " abcdefgh jkmn pqrs "} {
		ok, err := c.VerifyDataKey(variant)
		if err != nil || !ok {
			t.Fatalf("VerifyDataKey(%q) = %v, %v; want true, nil", variant, ok, err)
		}
	}

	if ok, err := c.VerifyDataKey("ABCDEFGHJKMNPQRT"); err != nil || ok {
		t.Fatalf("wrong key verification = %v, %v; want false, nil", ok, err)
	}
}

// TestVerifyDataKeyFallsBackToLegacyDerivation 模拟 1.1.0 之前创建的密码库：
// 校验文件由历史派生方式（单次 SHA-256）加密，验证逻辑应仍能识别。
func TestVerifyDataKeyFallsBackToLegacyDerivation(t *testing.T) {
	c := newTestCore(t)
	const key = "ABCDEFGHJKMNPQRS"
	if _, err := c.SetupPassword("valid-pass", "", key); err != nil {
		t.Fatalf("setup password: %v", err)
	}

	legacyKey := c.cryptoService.DeriveDataKey(key)
	ciphertext, err := c.cryptoService.Encrypt(legacyKey, []byte(dataKeyVerifierPlaintext))
	if err != nil {
		t.Fatalf("encrypt legacy verifier: %v", err)
	}
	if err := os.WriteFile(c.dataKeyVerifierFilePath(), ciphertext, 0600); err != nil {
		t.Fatalf("write legacy verifier: %v", err)
	}

	ok, err := c.VerifyDataKey(key)
	if err != nil || !ok {
		t.Fatalf("legacy verifier verification = %v, %v; want true, nil", ok, err)
	}
}

func TestSetupPasswordRejectsShortRecoveryKey(t *testing.T) {
	c := newTestCore(t)
	if _, err := c.SetupPassword("valid-pass", "", "ABCDE"); err == nil {
		t.Fatal("expected 5-character recovery key to be rejected")
	}
	firstRun, err := c.IsFirstRun()
	if err != nil || !firstRun {
		t.Fatalf("IsFirstRun() = %v, %v; want true, nil", firstRun, err)
	}
}
