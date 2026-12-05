package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrSystemBackupUnavailable    = errors.New("database backup is not configured")
	ErrSystemBackupInProgress     = errors.New("another backup or restore is already running")
	ErrSystemBackupNotFound       = errors.New("backup job or snapshot not found")
	ErrInvalidRestoreTarget       = errors.New("restore target must be a new database named restore_<name>")
	ErrRestoreMediaBucketNotEmpty = errors.New("restore media bucket must be empty")
)

type SystemBackupJob struct {
	ID            string     `json:"id"`
	Kind          string     `json:"kind"`
	Status        string     `json:"status"`
	Message       string     `json:"message"`
	DatabaseKey   string     `json:"database_key,omitempty"`
	BackupDBName  string     `json:"backup_database_name,omitempty"`
	MediaObjects  int        `json:"media_objects,omitempty"`
	RestoreDBName string     `json:"restore_database_name,omitempty"`
	StartedAt     time.Time  `json:"started_at"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
}

type SystemBackupSnapshot struct {
	ID           string    `json:"id"`
	DatabaseKey  string    `json:"database_key"`
	BackupDBName string    `json:"backup_database_name"`
	MediaObjects int       `json:"media_objects"`
	CreatedAt    time.Time `json:"created_at"`
	DatabaseSize int64     `json:"database_size"`
}

type backupManifest struct {
	ID           string    `json:"id"`
	DatabaseKey  string    `json:"database_key"`
	BackupDBName string    `json:"backup_database_name"`
	MediaPrefix  string    `json:"media_prefix"`
	MediaObjects int       `json:"media_objects"`
	CreatedAt    time.Time `json:"created_at"`
	DatabaseSize int64     `json:"database_size"`
}

type SystemBackupService struct {
	DB                 *sql.DB
	Storage            *UploadService
	sourceDatabaseURL  string
	backupAdminURL     string
	restoreAdminURL    string
	databaseBucket     string
	mediaBucket        string
	restoreMediaBucket string
}

func NewSystemBackupService(db *sql.DB, storage *UploadService, sourceDatabaseURL string) *SystemBackupService {
	return &SystemBackupService{
		DB:                 db,
		Storage:            storage,
		sourceDatabaseURL:  strings.TrimSpace(sourceDatabaseURL),
		backupAdminURL:     strings.TrimSpace(os.Getenv("BACKUP_DATABASE_ADMIN_URL")),
		restoreAdminURL:    strings.TrimSpace(os.Getenv("RESTORE_DATABASE_ADMIN_URL")),
		databaseBucket:     strings.TrimSpace(os.Getenv("BACKUP_BUCKET_NAME")),
		mediaBucket:        strings.TrimSpace(os.Getenv("BACKUP_MEDIA_BUCKET")),
		restoreMediaBucket: strings.TrimSpace(os.Getenv("RESTORE_MEDIA_BUCKET")),
	}
}

func (s *SystemBackupService) Ready() bool {
	return s != nil && s.Storage != nil && s.Storage.Client != nil &&
		s.DB != nil && s.sourceDatabaseURL != "" && s.databaseBucket != "" && s.mediaBucket != "" &&
		s.Storage.Bucket != "" && s.databaseBucket != s.Storage.Bucket &&
		s.mediaBucket != s.Storage.Bucket && s.mediaBucket != s.databaseBucket &&
		strings.EqualFold(strings.TrimSpace(os.Getenv("BACKUP_BUCKETS_PRIVATE")), "true")
}

func (s *SystemBackupService) BackupReady(ctx context.Context) bool {
	if !s.Ready() {
		return false
	}
	_, sourceErr := databaseNameFromURL(s.sourceDatabaseURL)
	_, targetErr := databaseNameFromURL(s.backupAdminURL)
	return sourceErr == nil && targetErr == nil && commandPresent("pg_dump") &&
		commandPresent("pg_restore") && s.jobTableReady(ctx)
}

func (s *SystemBackupService) RestoreReady(ctx context.Context) bool {
	if !s.Ready() {
		return false
	}
	_, targetErr := databaseNameFromURL(s.restoreAdminURL)
	return targetErr == nil && s.restoreMediaBucket != "" &&
		s.restoreMediaBucket != s.Storage.Bucket && s.restoreMediaBucket != s.mediaBucket &&
		s.restoreMediaBucket != s.databaseBucket &&
		strings.EqualFold(strings.TrimSpace(os.Getenv("RESTORE_MEDIA_BUCKET_PRIVATE")), "true") &&
		commandPresent("pg_restore") && s.jobTableReady(ctx)
}

func (s *SystemBackupService) JobsTableReady(ctx context.Context) bool {
	if s == nil || s.DB == nil {
		return false
	}
	var exists bool
	if err := s.DB.QueryRowContext(ctx, `SELECT to_regclass('public.admin_system_backup_jobs') IS NOT NULL`).Scan(&exists); err != nil {
		return false
	}
	return exists
}

func (s *SystemBackupService) jobTableReady(ctx context.Context) bool {
	return s.JobsTableReady(ctx)
}

func (s *SystemBackupService) ListSnapshots(ctx context.Context) ([]SystemBackupSnapshot, error) {
	if !s.Ready() {
		return nil, ErrSystemBackupUnavailable
	}
	paginator := s3.NewListObjectsV2Paginator(s.Storage.Client, &s3.ListObjectsV2Input{
		Bucket: aws.String(s.databaseBucket),
		Prefix: aws.String("snapshots/"),
	})
	snapshots := make([]SystemBackupSnapshot, 0)
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("list backup snapshots: %w", err)
		}
		for _, object := range page.Contents {
			if object.Key == nil || !strings.HasSuffix(*object.Key, "/manifest.json") {
				continue
			}
			output, err := s.Storage.Client.GetObject(ctx, &s3.GetObjectInput{
				Bucket: aws.String(s.databaseBucket),
				Key:    object.Key,
			})
			if err != nil {
				return nil, fmt.Errorf("read backup snapshot manifest: %w", err)
			}
			var manifest backupManifest
			decodeErr := json.NewDecoder(io.LimitReader(output.Body, 1<<20)).Decode(&manifest)
			closeErr := output.Body.Close()
			if decodeErr != nil {
				return nil, fmt.Errorf("decode backup snapshot manifest: %w", decodeErr)
			}
			if closeErr != nil {
				return nil, fmt.Errorf("close backup snapshot manifest: %w", closeErr)
			}
			snapshots = append(snapshots, SystemBackupSnapshot{
				ID: manifest.ID, DatabaseKey: manifest.DatabaseKey, BackupDBName: manifest.BackupDBName,
				MediaObjects: manifest.MediaObjects, CreatedAt: manifest.CreatedAt,
				DatabaseSize: manifest.DatabaseSize,
			})
		}
	}
	sort.Slice(snapshots, func(i, j int) bool {
		return snapshots[i].CreatedAt.After(snapshots[j].CreatedAt)
	})
	return snapshots, nil
}

func (s *SystemBackupService) StartBackup() (SystemBackupJob, error) {
	checkCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if !s.BackupReady(checkCtx) {
		return SystemBackupJob{}, ErrSystemBackupUnavailable
	}
	job := SystemBackupJob{
		ID: uuid.NewString(), Kind: "backup", Status: "running",
		Message: "Database and media backup is running", StartedAt: time.Now().UTC(),
	}
	job.BackupDBName = "backup_" + strings.ReplaceAll(job.ID, "-", "")
	if err := s.startJob(job); err != nil {
		return SystemBackupJob{}, err
	}
	go s.runBackup(job.ID)
	return job, nil
}

func (s *SystemBackupService) StartRestore(databaseKey, databaseName string) (SystemBackupJob, error) {
	checkCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if !s.RestoreReady(checkCtx) {
		return SystemBackupJob{}, ErrSystemBackupUnavailable
	}
	if !validRestoreDatabaseName(databaseName) {
		return SystemBackupJob{}, ErrInvalidRestoreTarget
	}
	if _, err := s.readManifest(checkCtx, databaseKey); err != nil {
		return SystemBackupJob{}, err
	}
	if err := s.requireEmptyBucket(checkCtx, s.restoreMediaBucket); err != nil {
		if errors.Is(err, ErrRestoreMediaBucketNotEmpty) {
			return SystemBackupJob{}, err
		}
		return SystemBackupJob{}, fmt.Errorf("check restore media bucket: %w", err)
	}
	job := SystemBackupJob{
		ID: uuid.NewString(), Kind: "restore", Status: "running",
		Message: "Restore is preparing a new database and media bucket", DatabaseKey: databaseKey,
		RestoreDBName: databaseName, StartedAt: time.Now().UTC(),
	}
	if err := s.startJob(job); err != nil {
		return SystemBackupJob{}, err
	}
	go s.runRestore(job.ID)
	return job, nil
}

func (s *SystemBackupService) GetJob(ctx context.Context, jobID string) (SystemBackupJob, bool, error) {
	var job SystemBackupJob
	var completedAt sql.NullTime
	var databaseKey, backupDBName, restoreDBName sql.NullString
	err := s.DB.QueryRowContext(ctx, `
		SELECT job_id::text, kind, status, message, database_key,
		       backup_database_name, media_objects, restore_database_name, started_at, completed_at
		FROM admin_system_backup_jobs
		WHERE job_id = $1
	`, jobID).Scan(
		&job.ID, &job.Kind, &job.Status, &job.Message, &databaseKey, &backupDBName,
		&job.MediaObjects, &restoreDBName, &job.StartedAt, &completedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SystemBackupJob{}, false, nil
	}
	if err != nil {
		return SystemBackupJob{}, false, fmt.Errorf("read system backup job: %w", err)
	}
	if completedAt.Valid {
		job.CompletedAt = &completedAt.Time
	}
	if databaseKey.Valid {
		job.DatabaseKey = databaseKey.String
	}
	if backupDBName.Valid {
		job.BackupDBName = backupDBName.String
	}
	if restoreDBName.Valid {
		job.RestoreDBName = restoreDBName.String
	}
	return job, true, nil
}

func (s *SystemBackupService) GetActiveJob(ctx context.Context) (SystemBackupJob, bool, error) {
	if _, err := s.DB.ExecContext(ctx, `
		UPDATE admin_system_backup_jobs
		SET status = 'failed', message = 'Operation expired after server restart', completed_at = CURRENT_TIMESTAMP
		WHERE status = 'running' AND started_at < CURRENT_TIMESTAMP - INTERVAL '2 hours'
	`); err != nil {
		return SystemBackupJob{}, false, fmt.Errorf("expire abandoned system backup jobs: %w", err)
	}
	var jobID string
	err := s.DB.QueryRowContext(ctx, `
		SELECT job_id::text
		FROM admin_system_backup_jobs
		WHERE status = 'running'
		ORDER BY started_at DESC
		LIMIT 1
	`).Scan(&jobID)
	if errors.Is(err, sql.ErrNoRows) {
		return SystemBackupJob{}, false, nil
	}
	if err != nil {
		return SystemBackupJob{}, false, fmt.Errorf("read active system backup job: %w", err)
	}
	return s.GetJob(ctx, jobID)
}

func (s *SystemBackupService) startJob(job SystemBackupJob) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := s.DB.ExecContext(ctx, `
		UPDATE admin_system_backup_jobs
		SET status = 'failed', message = 'Operation expired after server restart', completed_at = CURRENT_TIMESTAMP
		WHERE status = 'running' AND started_at < CURRENT_TIMESTAMP - INTERVAL '2 hours'
	`); err != nil {
		return fmt.Errorf("expire abandoned system backup jobs: %w", err)
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO admin_system_backup_jobs (
			job_id, kind, status, message, database_key, backup_database_name,
			restore_database_name, started_at
		) VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), $8)
	`, job.ID, job.Kind, job.Status, job.Message, job.DatabaseKey, job.BackupDBName,
		job.RestoreDBName, job.StartedAt)
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == "23505" {
		return ErrSystemBackupInProgress
	}
	if err != nil {
		return fmt.Errorf("create system backup job: %w", err)
	}
	return nil
}

func (s *SystemBackupService) updateJob(jobID, status, message, databaseKey, backupDatabaseName string, mediaObjects int) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := s.DB.ExecContext(ctx, `
		UPDATE admin_system_backup_jobs
		SET status = $2, message = $3,
		    database_key = COALESCE(NULLIF($4, ''), database_key),
		    backup_database_name = COALESCE(NULLIF($5, ''), backup_database_name),
		    media_objects = $6,
		    completed_at = CASE WHEN $2 IN ('completed', 'failed') THEN CURRENT_TIMESTAMP ELSE NULL END
		WHERE job_id = $1
	`, jobID, status, message, databaseKey, backupDatabaseName, mediaObjects)
	if err != nil {
		log.Printf("Could not update system backup job %s: %v", jobID, err)
	}
}

func (s *SystemBackupService) runBackup(jobID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Minute)
	defer cancel()
	backupID := jobID
	databaseKey := "snapshots/" + backupID + "/database.dump"
	databaseName, err := databaseNameFromURL(s.sourceDatabaseURL)
	if err != nil {
		s.failJob(jobID, "The source database URL is invalid")
		return
	}
	tempFile, err := os.CreateTemp("", "chattie-db-backup-*.dump")
	if err != nil {
		s.failJob(jobID, "Could not create a temporary backup file")
		return
	}
	tempPath := tempFile.Name()
	if err := tempFile.Close(); err != nil {
		_ = os.Remove(tempPath)
		s.failJob(jobID, "Could not prepare a temporary backup file")
		return
	}
	defer os.Remove(tempPath)

	if err := runPostgresTool(ctx, "pg_dump", s.sourceDatabaseURL, databaseName,
		"--format=custom", "--no-owner", "--file="+tempPath); err != nil {
		s.failJob(jobID, "Database export failed")
		return
	}
	file, err := os.Open(tempPath)
	if err != nil {
		s.failJob(jobID, "Could not read the generated database export")
		return
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		s.failJob(jobID, "Could not inspect the generated database export")
		return
	}
	if err := file.Close(); err != nil {
		s.failJob(jobID, "Could not close the generated database export")
		return
	}
	backupDatabaseName := "backup_" + strings.ReplaceAll(backupID, "-", "")
	backupURL, err := databaseURLWithName(s.backupAdminURL, backupDatabaseName)
	if err != nil {
		s.failJob(jobID, "Could not prepare the separate Aiven backup database")
		return
	}
	if err := createNewDatabase(ctx, s.backupAdminURL, backupDatabaseName); err != nil {
		s.failJob(jobID, "Could not create a new separate Aiven backup database")
		return
	}
	s.updateJob(jobID, "running", "Database dump created; restoring it to the separate Aiven backup database", "", backupDatabaseName, 0)
	if err := runPostgresTool(ctx, "pg_restore", backupURL, backupDatabaseName,
		"--no-owner", "--no-acl", "--exit-on-error", "--dbname="+backupDatabaseName, tempPath); err != nil {
		s.failJob(jobID, "Database dump was created but the separate Aiven backup database restore failed")
		return
	}
	file, err = os.Open(tempPath)
	if err != nil {
		s.failJob(jobID, "Could not read the generated database export")
		return
	}
	_, uploadErr := s.Storage.Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.databaseBucket),
		Key:    aws.String(databaseKey),
		Body:   file,
		Metadata: map[string]string{
			"snapshot-id": backupID,
			"created-at":  time.Now().UTC().Format(time.RFC3339),
		},
	})
	closeErr := file.Close()
	if uploadErr != nil || closeErr != nil {
		s.failJob(jobID, "Could not store the database export in the backup bucket")
		return
	}

	mediaPrefix := "snapshots/" + backupID + "/"
	mediaCount, err := s.copyMediaSnapshot(ctx, s.Storage.Bucket, s.mediaBucket, "", mediaPrefix)
	if err != nil {
		s.failJob(jobID, "Database export succeeded but media backup failed; this snapshot is incomplete")
		return
	}
	manifest := backupManifest{
		ID: backupID, DatabaseKey: databaseKey, BackupDBName: backupDatabaseName, MediaPrefix: mediaPrefix,
		MediaObjects: mediaCount, CreatedAt: time.Now().UTC(), DatabaseSize: info.Size(),
	}
	manifestBytes, err := json.Marshal(manifest)
	if err != nil {
		s.failJob(jobID, "Could not create the backup manifest")
		return
	}
	_, err = s.Storage.Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.databaseBucket),
		Key:         aws.String("snapshots/" + backupID + "/manifest.json"),
		Body:        strings.NewReader(string(manifestBytes)),
		ContentType: aws.String("application/json"),
	})
	if err != nil {
		s.failJob(jobID, "Backup data was copied but the snapshot manifest could not be saved")
		return
	}
	s.updateJob(jobID, "completed", "Database dump, separate Aiven database, and uploaded-media backup completed", databaseKey, backupDatabaseName, mediaCount)
}

func (s *SystemBackupService) runRestore(jobID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Minute)
	defer cancel()
	job, ok, err := s.GetJob(ctx, jobID)
	if err != nil || !ok {
		return
	}
	manifest, err := s.readManifest(ctx, job.DatabaseKey)
	if err != nil {
		s.failJob(jobID, "The selected backup snapshot is unavailable or incomplete")
		return
	}
	sourceDatabaseName, err := databaseNameFromURL(s.sourceDatabaseURL)
	if err != nil || strings.EqualFold(sourceDatabaseName, job.RestoreDBName) {
		s.failJob(jobID, "Restore target must be a separate database from production")
		return
	}
	if s.restoreMediaBucket == s.Storage.Bucket || s.restoreMediaBucket == s.mediaBucket || s.restoreMediaBucket == s.databaseBucket {
		s.failJob(jobID, "Restore media bucket must be separate from production and backup buckets")
		return
	}
	if err := s.requireEmptyBucket(ctx, s.restoreMediaBucket); err != nil {
		s.failJob(jobID, "Restore media bucket must be empty and available")
		return
	}

	dumpFile, err := os.CreateTemp("", "chattie-db-restore-*.dump")
	if err != nil {
		s.failJob(jobID, "Could not create a temporary restore file")
		return
	}
	tempPath := dumpFile.Name()
	defer os.Remove(tempPath)
	object, err := s.Storage.Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.databaseBucket), Key: aws.String(manifest.DatabaseKey),
	})
	if err != nil {
		_ = dumpFile.Close()
		s.failJob(jobID, "Could not download the selected database backup")
		return
	}
	_, copyErr := io.Copy(dumpFile, object.Body)
	bodyCloseErr := object.Body.Close()
	fileCloseErr := dumpFile.Close()
	if copyErr != nil || bodyCloseErr != nil || fileCloseErr != nil {
		s.failJob(jobID, "Could not prepare the selected database backup")
		return
	}

	connection, err := pgx.Connect(ctx, s.restoreAdminURL)
	if err != nil {
		s.failJob(jobID, "Could not connect to the configured restore database service")
		return
	}
	_, err = connection.Exec(ctx, "CREATE DATABASE "+(pgx.Identifier{job.RestoreDBName}).Sanitize())
	closeErr := connection.Close(ctx)
	if err != nil || closeErr != nil {
		s.failJob(jobID, "Could not create the new restore database; existing databases were not modified")
		return
	}

	restoreURL, err := databaseURLWithName(s.restoreAdminURL, job.RestoreDBName)
	if err != nil {
		s.failJob(jobID, "Could not prepare the new restore database connection")
		return
	}
	if err := runPostgresTool(ctx, "pg_restore", restoreURL, job.RestoreDBName,
		"--no-owner", "--no-acl", "--exit-on-error", "--dbname="+job.RestoreDBName, tempPath); err != nil {
		s.failJob(jobID, "Database restore failed; the newly created database may be incomplete")
		return
	}
	restored, err := s.copyMediaSnapshot(ctx, s.mediaBucket, s.restoreMediaBucket, manifest.MediaPrefix, "")
	if err != nil || restored != manifest.MediaObjects {
		s.failJob(jobID, "Database restored but media restore was incomplete; review the new database before use")
		return
	}
	s.updateJob(jobID, "completed", "Database and uploaded media restored to the new isolated targets", "", "", restored)
}

func (s *SystemBackupService) copyMediaSnapshot(ctx context.Context, sourceBucket, destinationBucket, sourcePrefix, destinationPrefix string) (int, error) {
	paginator := s3.NewListObjectsV2Paginator(s.Storage.Client, &s3.ListObjectsV2Input{
		Bucket: aws.String(sourceBucket),
		Prefix: aws.String(sourcePrefix),
	})
	count := 0
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return count, fmt.Errorf("list source media: %w", err)
		}
		for _, object := range page.Contents {
			if object.Key == nil {
				continue
			}
			key := *object.Key
			destinationKey := destinationPrefix + strings.TrimPrefix(key, sourcePrefix)
			_, err := s.Storage.Client.CopyObject(ctx, &s3.CopyObjectInput{
				Bucket:     aws.String(destinationBucket),
				Key:        aws.String(destinationKey),
				CopySource: aws.String(escapeCopySource(sourceBucket, key)),
			})
			if err != nil {
				return count, fmt.Errorf("copy media object: %w", err)
			}
			count++
		}
	}
	return count, nil
}

func (s *SystemBackupService) requireEmptyBucket(ctx context.Context, bucket string) error {
	page, err := s.Storage.Client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket), MaxKeys: aws.Int32(1),
	})
	if err != nil {
		return err
	}
	if len(page.Contents) > 0 {
		return ErrRestoreMediaBucketNotEmpty
	}
	return nil
}

func (s *SystemBackupService) readManifest(ctx context.Context, databaseKey string) (backupManifest, error) {
	var manifest backupManifest
	clean := path.Clean(databaseKey)
	if clean != databaseKey || !strings.HasPrefix(clean, "snapshots/") || !strings.HasSuffix(clean, "/database.dump") {
		return manifest, ErrSystemBackupNotFound
	}
	parts := strings.Split(clean, "/")
	if len(parts) != 3 {
		return manifest, ErrSystemBackupNotFound
	}
	if _, err := uuid.Parse(parts[1]); err != nil {
		return manifest, ErrSystemBackupNotFound
	}
	output, err := s.Storage.Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.databaseBucket),
		Key:    aws.String("snapshots/" + parts[1] + "/manifest.json"),
	})
	if err != nil {
		return manifest, ErrSystemBackupNotFound
	}
	decodeErr := json.NewDecoder(io.LimitReader(output.Body, 1<<20)).Decode(&manifest)
	closeErr := output.Body.Close()
	if decodeErr != nil || closeErr != nil || manifest.ID != parts[1] || manifest.DatabaseKey != databaseKey {
		return backupManifest{}, ErrSystemBackupNotFound
	}
	return manifest, nil
}

func (s *SystemBackupService) failJob(jobID, message string) {
	s.updateJob(jobID, "failed", message, "", "", 0)
}

func createNewDatabase(ctx context.Context, adminURL, databaseName string) error {
	if !regexp.MustCompile(`^[a-z][a-z0-9_]{2,62}$`).MatchString(databaseName) {
		return ErrInvalidRestoreTarget
	}
	connection, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return fmt.Errorf("connect to database admin endpoint: %w", err)
	}
	_, createErr := connection.Exec(ctx, "CREATE DATABASE "+(pgx.Identifier{databaseName}).Sanitize())
	closeErr := connection.Close(ctx)
	if createErr != nil {
		return fmt.Errorf("create database: %w", createErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close database admin connection: %w", closeErr)
	}
	return nil
}

func validRestoreDatabaseName(name string) bool {
	matched, _ := regexp.MatchString(`^restore_[a-z0-9_]{3,48}$`, name)
	return matched
}

func databaseNameFromURL(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return "", errors.New("invalid PostgreSQL URL")
	}
	name := strings.TrimPrefix(parsed.Path, "/")
	if name == "" || strings.Contains(name, "/") {
		return "", errors.New("database name is missing")
	}
	return name, nil
}

func databaseURLWithName(raw, name string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	parsed.Path = "/" + name
	return parsed.String(), nil
}

func runPostgresTool(ctx context.Context, tool, rawURL, databaseName string, args ...string) error {
	if !commandPresent(tool) {
		return fmt.Errorf("%s is not installed", tool)
	}
	env, err := postgresEnvironment(rawURL, databaseName)
	if err != nil {
		return err
	}
	command := exec.CommandContext(ctx, tool, args...)
	command.Env = env
	output, err := command.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if len(message) > 1000 {
			message = message[:1000]
		}
		return fmt.Errorf("%s failed: %s: %w", tool, message, err)
	}
	return nil
}

func postgresEnvironment(rawURL, databaseName string) ([]string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") || parsed.Hostname() == "" {
		return nil, errors.New("invalid PostgreSQL connection URL")
	}
	values := map[string]string{
		"PGHOST":     parsed.Hostname(),
		"PGPORT":     parsed.Port(),
		"PGDATABASE": databaseName,
	}
	if values["PGPORT"] == "" {
		values["PGPORT"] = "5432"
	}
	if parsed.User != nil {
		values["PGUSER"] = parsed.User.Username()
		password, ok := parsed.User.Password()
		if ok {
			values["PGPASSWORD"] = password
		}
	}
	query := parsed.Query()
	for _, key := range []string{"sslmode", "sslrootcert", "sslcert", "sslkey", "gssencmode", "target_session_attrs"} {
		if value := query.Get(key); value != "" {
			envKey := "PG" + strings.ToUpper(strings.ReplaceAll(key, "_", ""))
			values[envKey] = value
		}
	}
	merged := make(map[string]string)
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			merged[key] = value
		}
	}
	for key, value := range values {
		merged[key] = value
	}
	env := make([]string, 0, len(merged))
	for key, value := range merged {
		env = append(env, key+"="+value)
	}
	return env, nil
}

func commandPresent(command string) bool {
	_, err := exec.LookPath(command)
	return err == nil
}

func escapeCopySource(bucket, key string) string {
	segments := strings.Split(key, "/")
	for i := range segments {
		segments[i] = url.PathEscape(segments[i])
	}
	return url.PathEscape(bucket) + "/" + strings.Join(segments, "/")
}
