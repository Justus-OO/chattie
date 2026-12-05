# System backups and restores

The admin system page exposes backend/database health and starts asynchronous database-and-media backup jobs. Before enabling it in production:

1. Apply `migrations/058_admin_system_backup_jobs.sql`.
2. Build the API from the repository root Dockerfile; its runtime image includes PostgreSQL 18 `pg_dump` and `pg_restore` on `PATH`. If using another image, install compatible PostgreSQL client tools there.
3. Configure `BACKUP_DATABASE_ADMIN_URL` with an Aiven PostgreSQL account permitted to create databases. Each backup is restored into a new `backup_<id>` database; existing databases are never overwritten.
4. Configure `BACKUP_BUCKET_NAME` as a private B2 bucket for database dumps and manifests.
5. Configure `BACKUP_MEDIA_BUCKET` as a separate private B2 bucket for versioned uploaded-media copies.
6. Configure `RESTORE_DATABASE_ADMIN_URL` with an Aiven PostgreSQL account permitted to create databases. Restore creates a new database named `restore_<name>`; it will not overwrite an existing database or change `DATABASE_URL`.
7. Configure `RESTORE_MEDIA_BUCKET` as a separate, empty B2 bucket for restored media. The restore refuses a non-empty bucket.
8. After verifying the B2 bucket privacy settings in the B2 console, set `BACKUP_BUCKETS_PRIVATE=true` and `RESTORE_MEDIA_BUCKET_PRIVATE=true`. These values are operator acknowledgements; the S3-compatible API does not expose a reliable public/private check to this service.

All B2 backup/restore buckets must be different from the production media bucket and from each other. The B2 application key must be permitted to list/read production media, write/read backup objects, copy media objects, and write restored media. Database dumps and media backups contain private user data; keep these buckets private and restrict credentials to the API service.

Only one backup or restore job runs at a time across API instances. Job status is stored in PostgreSQL, while temporary dump files are removed from the API host after each operation. Restores create isolated targets; they do not switch application traffic to the restored database. Review and verify the restored database and media before using them in another deployment. Backups are retained in B2 until an administrator deletes them.
