# Pre-migration database backups

Before each SQLite schema step, ERIDION writes a full copy of the private database to the profile's `backups` folder. The file name is `pre-migration-v<from>-<UTC timestamp>.sqlite`. The writer is `go/internal/history/migrations.go`. The migration stops if the backup fails, and the original database stays untouched.

## Accumulation

One full copy is written per migrated schema version. An upgrade across several versions writes several copies. Each copy contains the full private journal history, plans and discoveries. ERIDION never deletes them. The G4G independent audit (AUD-11) recorded this, and the policy below was chosen without adding automatic deletion. Automatic cleanup would destroy a rollback point and needs a maintainer decision first.

Restore staging (`restore.go`) also writes `unexplained-stage-*` evidence into the same folder. The same policy applies to those files.

## Retention policy (manual, owner-performed)

1. Keep every backup until the upgraded build has passed its physical gameplay acceptance. The previous build must have been confirmed unnecessary for rollback.
2. After acceptance, keep at least the newest pre-migration copy for each schema version that may still be rolled back to. Also keep the newest copy taken before the current schema version.
3. Remove older copies only while ERIDION is closed. Remove them only from the private profile's `backups` folder, which the launcher's history controls show as `backupFolder`. Never delete `daedalus.sqlite`, its `-wal` or `-shm` files, or any file outside `backups`.
4. Before deleting, move the copies to an encrypted archive if a long-term rollback point is wanted. They contain private commander history.

## Possible future change (requires maintainer approval)

A later milestone could show the backup count and total size in the launcher's history panel, and offer an explicit owner action to delete all but the newest N pre-migration copies, with a preview. It must not run automatically, and must not touch restore evidence or the live database.
