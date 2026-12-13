# LockNote v1.1.2 Release Notes

Updated: December 13, 2026

This update focuses on **protecting unsaved edits**, recovering backups, checking vault health, and searching large collections. The changes below are relative to v1.1.1.

## Editing and draft recovery

- LockNote periodically saves encrypted drafts and writes a draft before an immediate save. After an unexpected exit, unsaved edits can be recovered as separate copies on the next unlock without overwriting the originals. A damaged draft no longer blocks recovery of other drafts.
- Autosave checks the note revision before writing. If the original has changed, you can save your local edits as a separate copy instead of overwriting newer content.
- Launching the desktop app again brings the existing window forward. An exclusive vault lock prevents concurrent writes from multiple instances. On wake, the app saves drafts and locks the vault if lock on sleep is enabled.

## Backup and recovery

- Enable daily backups in **Backup & Restore**. While the vault is unlocked, LockNote saves encrypted archives to `auto-backups/` in the data directory. It keeps the latest seven automatic backups and leaves manual backups alone.
- LockNote checks available disk space before writing, extracting, or restoring backups. It reads back the new archive and verifies ciphertext digests and the index before replacing an existing backup.
- Restore rebuilds the note, history, and attachment indexes. If a restore is interrupted, LockNote attempts to roll back from a snapshot on the next launch. Canceling a restore no longer shows a success message.
- Imports from another vault re-encrypt images and preserve shared image references across notes. After a partial import, successfully imported notes appear immediately, along with counts of successful and failed items.

**Backup scope:** Archives contain notes, revision history, and attachments, not settings. Restore only into the same vault. To move notes to a different vault, import with the recovery key.

## Vault health and storage

- A new read-only health check detects database integrity issues, missing or damaged encrypted files, and broken image references. Backups and health checks show the number of files processed.
- The unused-image filter checks revision history, trash, and drafts for references. You can separately remove orphaned thumbnails that have neither an original image nor an attachment record.
- Review unused database space and confirm compaction to reclaim it. Writes pause during compaction, so keep the app open until it finishes.
- History is trimmed to **20 revisions and 128 MiB of encrypted data per note**. The latest revision is always kept, even if it alone exceeds the size limit.
- The latest 50 redacted maintenance events are held in memory for the current session only. You can clear them at any time.

## Performance and reliability

- Search shows results in batches with progress updates. Changing the query cancels previous database and decryption work so stale results cannot replace newer ones.
- Large documents now use fewer preview refreshes, lighter line-number rendering, and bounded undo history. Image lists load thumbnails on demand.
- Database upgrades take a snapshot before running migrations in a transaction. A recovery journal helps resolve interrupted note and history writes after a restart.
- The notes service, desktop APIs, and editor are split into smaller modules. Common errors now have consistent English, Simplified Chinese, and Traditional Chinese messages. New tests cover concurrent saves, interrupted operations, notebooks, tags, and smart views.
