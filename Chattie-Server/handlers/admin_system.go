package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"chattie-backend/middlewares"
	"chattie-backend/services"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type AdminSystemHandler struct {
	DB      *sql.DB
	Metrics *middlewares.HTTPMetrics
	Storage *services.UploadService
	Backup  *services.SystemBackupService
}

func NewAdminSystemHandler(db *sql.DB, metrics *middlewares.HTTPMetrics, storage *services.UploadService, backup *services.SystemBackupService) *AdminSystemHandler {
	return &AdminSystemHandler{DB: db, Metrics: metrics, Storage: storage, Backup: backup}
}

func (h *AdminSystemHandler) GetSystemInfo(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	response := map[string]interface{}{
		"generated_at":   time.Now().UTC(),
		"uptime_seconds": int64(time.Since(h.Metrics.Snapshot().StartedAt).Seconds()),
		"requests":       h.Metrics.Snapshot(),
		"process": map[string]interface{}{
			"goroutines": runtime.NumGoroutine(),
		},
		"database": map[string]interface{}{
			"healthy": false,
			"pool":    databasePoolStats(h.DB),
		},
		"backups": map[string]interface{}{
			"backup_ready":                h.Backup != nil && h.Backup.BackupReady(ctx),
			"restore_ready":               h.Backup != nil && h.Backup.RestoreReady(ctx),
			"pg_dump_available":           commandAvailable("pg_dump"),
			"pg_restore_available":        commandAvailable("pg_restore"),
			"database_bucket_ready":       strings.TrimSpace(os.Getenv("BACKUP_BUCKET_NAME")) != "",
			"database_bucket_private_ack": strings.EqualFold(strings.TrimSpace(os.Getenv("BACKUP_BUCKETS_PRIVATE")), "true"),
			"backup_admin_ready":          strings.TrimSpace(os.Getenv("BACKUP_DATABASE_ADMIN_URL")) != "",
			"media_bucket_ready":          strings.TrimSpace(os.Getenv("BACKUP_MEDIA_BUCKET")) != "",
			"media_bucket_private_ack":    strings.EqualFold(strings.TrimSpace(os.Getenv("BACKUP_BUCKETS_PRIVATE")), "true"),
			"restore_media_ready":         strings.TrimSpace(os.Getenv("RESTORE_MEDIA_BUCKET")) != "",
			"restore_media_private_ack":   strings.EqualFold(strings.TrimSpace(os.Getenv("RESTORE_MEDIA_BUCKET_PRIVATE")), "true"),
			"job_table_ready":             h.Backup != nil && h.Backup.JobsTableReady(ctx),
			"storage_ready":               h.Storage != nil && h.Storage.Client != nil,
			"restore_admin_ready":         strings.TrimSpace(os.Getenv("RESTORE_DATABASE_ADMIN_URL")) != "",
		},
		"trusted_proxy_configured": strings.TrimSpace(os.Getenv("TRUSTED_PROXY_CIDRS")) != "",
		"trusted_country_code":     middlewares.CountryCodeFromContext(r.Context()),
	}

	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	response["process"].(map[string]interface{})["memory_bytes"] = memory.Alloc

	if err := h.DB.PingContext(ctx); err != nil {
		log.Printf("Admin system information database health check failed: %v", err)
		response["database"].(map[string]interface{})["error"] = "Database health check failed"
	} else {
		response["database"].(map[string]interface{})["healthy"] = true
		var size int64
		if err := h.DB.QueryRowContext(ctx, `SELECT pg_database_size(current_database())`).Scan(&size); err != nil {
			log.Printf("Admin system information database size query failed: %v", err)
			response["database"].(map[string]interface{})["size_error"] = "Database size unavailable"
		} else {
			response["database"].(map[string]interface{})["size_bytes"] = size
		}
		var activeConnections int
		if err := h.DB.QueryRowContext(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()`).Scan(&activeConnections); err != nil {
			log.Printf("Admin system information connection count query failed: %v", err)
		} else {
			response["database"].(map[string]interface{})["active_connections"] = activeConnections
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("Failed to encode admin system information: %v", err)
	}
}

func databasePoolStats(db *sql.DB) map[string]interface{} {
	stats := db.Stats()
	return map[string]interface{}{
		"open":       stats.OpenConnections,
		"max_open":   stats.MaxOpenConnections,
		"in_use":     stats.InUse,
		"idle":       stats.Idle,
		"wait_count": stats.WaitCount,
		"wait_ms":    stats.WaitDuration.Milliseconds(),
	}
}

func commandAvailable(command string) bool {
	_, err := exec.LookPath(command)
	return err == nil
}

func (h *AdminSystemHandler) ListBackups(w http.ResponseWriter, r *http.Request) {
	if h.Backup == nil {
		sendAdminError(w, http.StatusServiceUnavailable, "Backups are not configured")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	snapshots, err := h.Backup.ListSnapshots(ctx)
	if err != nil {
		log.Printf("Could not list database backup snapshots: %v", err)
		sendAdminError(w, http.StatusServiceUnavailable, "Backups are not configured or could not be listed")
		return
	}
	sendAdminJSON(w, http.StatusOK, snapshots)
}

func (h *AdminSystemHandler) CreateBackup(w http.ResponseWriter, r *http.Request) {
	if h.Backup == nil {
		sendAdminError(w, http.StatusServiceUnavailable, "Database and media backup is not ready")
		return
	}
	job, err := h.Backup.StartBackup()
	if err != nil {
		if errors.Is(err, services.ErrSystemBackupInProgress) {
			sendAdminError(w, http.StatusConflict, err.Error())
			return
		}
		log.Printf("Could not start system backup: %v", err)
		sendAdminError(w, http.StatusServiceUnavailable, "Database and media backup is not ready")
		return
	}
	sendAdminJSON(w, http.StatusAccepted, job)
}

func (h *AdminSystemHandler) CreateRestore(w http.ResponseWriter, r *http.Request) {
	if h.Backup == nil {
		sendAdminError(w, http.StatusServiceUnavailable, "Restore is not configured")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var request struct {
		DatabaseKey  string `json:"database_key"`
		DatabaseName string `json:"database_name"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		sendAdminError(w, http.StatusBadRequest, "Invalid restore request")
		return
	}
	job, err := h.Backup.StartRestore(strings.TrimSpace(request.DatabaseKey), strings.TrimSpace(request.DatabaseName))
	if err != nil {
		if errors.Is(err, services.ErrSystemBackupInProgress) {
			sendAdminError(w, http.StatusConflict, err.Error())
			return
		}
		if errors.Is(err, services.ErrInvalidRestoreTarget) {
			sendAdminError(w, http.StatusBadRequest, err.Error())
			return
		}
		if errors.Is(err, services.ErrRestoreMediaBucketNotEmpty) {
			sendAdminError(w, http.StatusConflict, err.Error())
			return
		}
		if errors.Is(err, services.ErrSystemBackupNotFound) {
			sendAdminError(w, http.StatusNotFound, "Selected backup snapshot was not found")
			return
		}
		log.Printf("Could not start system restore: %v", err)
		sendAdminError(w, http.StatusServiceUnavailable, "Restore is not configured or the selected backup is unavailable")
		return
	}
	sendAdminJSON(w, http.StatusAccepted, job)
}

func (h *AdminSystemHandler) GetBackupJob(w http.ResponseWriter, r *http.Request) {
	if h.Backup == nil {
		sendAdminError(w, http.StatusServiceUnavailable, "Backup jobs are unavailable")
		return
	}
	jobID := chi.URLParam(r, "jobID")
	if _, err := uuid.Parse(jobID); err != nil {
		sendAdminError(w, http.StatusBadRequest, "Invalid backup job ID")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	job, ok, err := h.Backup.GetJob(ctx, jobID)
	if err != nil {
		log.Printf("Could not load system backup job %s: %v", jobID, err)
		sendAdminError(w, http.StatusInternalServerError, "Backup job status is unavailable")
		return
	}
	if !ok {
		sendAdminError(w, http.StatusNotFound, "Backup job not found")
		return
	}
	sendAdminJSON(w, http.StatusOK, job)
}

func (h *AdminSystemHandler) GetActiveBackupJob(w http.ResponseWriter, r *http.Request) {
	if h.Backup == nil {
		sendAdminError(w, http.StatusServiceUnavailable, "Backup jobs are unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	job, ok, err := h.Backup.GetActiveJob(ctx)
	if err != nil {
		log.Printf("Could not load active system backup job: %v", err)
		sendAdminError(w, http.StatusInternalServerError, "Backup job status is unavailable")
		return
	}
	if !ok {
		sendAdminJSON(w, http.StatusOK, nil)
		return
	}
	sendAdminJSON(w, http.StatusOK, job)
}
