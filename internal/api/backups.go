package api

import (
	"net/http"
	"strconv"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

// Scheduled backups (#9). Admins only; internal/control checks that.
func (s *Server) backupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/backups", s.getBackups)
	mux.HandleFunc("POST /api/backups/test", s.testBackupSettings)
	mux.HandleFunc("POST /api/backups/targets", s.addBackupTarget)
	mux.HandleFunc("GET /api/backups/targets/{id}", s.getBackupTarget)
	mux.HandleFunc("PATCH /api/backups/targets/{id}", s.updateBackupTarget)
	mux.HandleFunc("DELETE /api/backups/targets/{id}", s.removeBackupTarget)
	mux.HandleFunc("POST /api/backups/targets/{id}/test", s.testBackupTarget)
	mux.HandleFunc("PUT /api/backups/targets/{id}/schedule", s.putBackupSchedule)
	mux.HandleFunc("PUT /api/backups/targets/{id}/retention", s.putBackupRetention)
	mux.HandleFunc("POST /api/backups/targets/{id}/run", s.runBackupNow)
	mux.HandleFunc("GET /api/backups/targets/{id}/runs", s.getBackupRuns)
	mux.HandleFunc("GET /api/backups/targets/{id}/snapshots", s.getBackupSnapshots)
	mux.HandleFunc("GET /api/backups/recovery-key", s.getRecoveryKey)
	mux.HandleFunc("POST /api/backups/recovery-key/confirm", s.confirmRecoveryKey)
}

// getRecoveryKey answers the recovery key while no admin confirmed it is
// kept safe; 404 after that.
func (s *Server) getRecoveryKey(w http.ResponseWriter, r *http.Request) {
	key, err := s.Control.RecoveryKey(r.Context(), actorOf(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"recovery_key": key})
}

func (s *Server) confirmRecoveryKey(w http.ResponseWriter, r *http.Request) {
	if err := s.Control.ConfirmRecoveryKey(r.Context(), actorOf(r)); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getBackups(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.BackupStatus(r.Context(), actorOf(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

const backupSettingsExample = `{"type": "s3", "endpoint": "https://fsn1.your-objectstorage.com", "region": "fsn1", "bucket": "my-backups", "access_key_id": "…", "secret_access_key": "…"}`

// testBackupSettings answers 200 with {"ok": false, "error": …} when the
// connection fails: that is a result, not a bad request.
func (s *Server) testBackupSettings(w http.ResponseWriter, r *http.Request) {
	var body control.BackupTargetSettings
	if !decodeJSON(w, r, &body, backupSettingsExample) {
		return
	}
	v, err := s.Control.TestBackupSettings(r.Context(), actorOf(r), body)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// addBackupTarget answers 201 with the target and, while no admin
// confirmed it, the recovery key.
func (s *Server) addBackupTarget(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name      string                       `json:"name"`
		Settings  control.BackupTargetSettings `json:"settings"`
		Schedule  *control.BackupSchedule      `json:"schedule"`
		Retention *control.BackupRetention     `json:"retention"`
		Parts     []string                     `json:"parts"`
		// RestoreOnly with RecoveryKey: a place with backups of another
		// server, only read to restore mailboxes.
		RestoreOnly bool   `json:"restore_only"`
		RecoveryKey string `json:"recovery_key"`
	}
	if !decodeJSON(w, r, &body, `{"name": "Storage Box", "settings": `+backupSettingsExample+`}`) {
		return
	}
	v, err := s.Control.AddBackupTarget(r.Context(), actorOf(r), control.BackupTargetInput{
		Name: body.Name, Settings: body.Settings, Schedule: body.Schedule, Retention: body.Retention, Parts: body.Parts,
		RestoreOnly: body.RestoreOnly, RecoveryKey: body.RecoveryKey,
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) getBackupTarget(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.BackupTarget(r.Context(), actorOf(r), r.PathValue("id"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) updateBackupTarget(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     *string                       `json:"name"`
		Settings *control.BackupTargetSettings `json:"settings"`
		Parts    *[]string                     `json:"parts"`
	}
	if !decodeJSON(w, r, &body, `{"name": "Storage Box"} or {"settings": {"type": "sftp", "password": "…"}} or {"parts": ["server", "mail"]}`) {
		return
	}
	v, err := s.Control.UpdateBackupTarget(r.Context(), actorOf(r), r.PathValue("id"), control.BackupTargetChange{
		Name: body.Name, Settings: body.Settings, Parts: body.Parts,
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) removeBackupTarget(w http.ResponseWriter, r *http.Request) {
	if err := s.Control.RemoveBackupTarget(r.Context(), actorOf(r), r.PathValue("id")); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) testBackupTarget(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.TestBackupTarget(r.Context(), actorOf(r), r.PathValue("id"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) putBackupSchedule(w http.ResponseWriter, r *http.Request) {
	var body control.BackupSchedule
	if !decodeJSON(w, r, &body, `{"times": ["03:00"], "alert_after_days": 3}`) {
		return
	}
	v, err := s.Control.SetBackupSchedule(r.Context(), actorOf(r), r.PathValue("id"), body)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) putBackupRetention(w http.ResponseWriter, r *http.Request) {
	var body control.BackupRetention
	if !decodeJSON(w, r, &body, `{"last": 0, "daily": 7, "weekly": 4, "monthly": 6}`) {
		return
	}
	v, err := s.Control.SetBackupRetention(r.Context(), actorOf(r), r.PathValue("id"), body)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// runBackupNow answers 202: the backup runs in the background; GET
// /api/backups shows it running and its result.
func (s *Server) runBackupNow(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.RunBackupNow(r.Context(), actorOf(r), r.PathValue("id"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, v)
}

func (s *Server) getBackupRuns(w http.ResponseWriter, r *http.Request) {
	limit := 0
	if q := r.URL.Query().Get("limit"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil {
			writeError(w, http.StatusBadRequest, "limit must be a number")
			return
		}
		limit = n
	}
	v, err := s.Control.BackupRuns(r.Context(), actorOf(r), r.PathValue("id"), limit)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": v})
}

func (s *Server) getBackupSnapshots(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.BackupSnapshots(r.Context(), actorOf(r), r.PathValue("id"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": v})
}
