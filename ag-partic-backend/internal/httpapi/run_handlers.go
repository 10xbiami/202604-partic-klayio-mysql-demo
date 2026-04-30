package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ag-patric-backend/internal/masterdb"
	"ag-patric-backend/internal/workflows"
	"go.temporal.io/sdk/client"
)

func (s *Server) execute(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	var req struct {
		ConnectionID string `json:"connection_id"`
		SyncType     string `json:"sync_type"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.ConnectionID == "" {
		writeError(w, http.StatusBadRequest, "connection_id is required")
		return
	}
	if req.SyncType == "" {
		req.SyncType = "full"
	}
	if req.SyncType != "full" && req.SyncType != "incremental" {
		writeError(w, http.StatusBadRequest, "sync_type must be 'full' or 'incremental'")
		return
	}
	if _, err := s.store.GetConnection(r.Context(), auth.UserID, req.ConnectionID); err != nil {
		writeError(w, http.StatusNotFound, "connection not found")
		return
	}
	s.startSync(w, r, auth.UserID, "", "", "", req.ConnectionID, "", req.SyncType)
}

func (s *Server) executeProjectPipeline(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	var req struct {
		EnvironmentID string `json:"environment_id"`
		DeploymentID  string `json:"deployment_id"`
		SyncType      string `json:"sync_type"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	projectID := r.PathValue("projectID")
	pipelineID := r.PathValue("pipelineID")
	if req.EnvironmentID == "" && req.DeploymentID == "" {
		writeError(w, http.StatusBadRequest, "environment_id is required")
		return
	}
	dep, ok := s.resolvePipelineDeployment(w, r, auth.UserID, projectID, pipelineID, req.EnvironmentID, req.DeploymentID)
	if !ok {
		return
	}
	if req.SyncType == "" {
		req.SyncType = "full"
	}
	if req.SyncType != "full" && req.SyncType != "incremental" {
		writeError(w, http.StatusBadRequest, "sync_type must be 'full' or 'incremental'")
		return
	}
	s.startSync(w, r, auth.UserID, dep.ProjectID, dep.PipelineID, dep.EnvironmentID, dep.ConnectionID, dep.ID, req.SyncType)
}

func (s *Server) startSync(w http.ResponseWriter, r *http.Request, userID, projectID, pipelineID, environmentID, connectionID, deploymentID, syncType string) {
	if syncType == "" {
		syncType = "full"
	}
	if syncType != "full" && syncType != "incremental" {
		writeError(w, http.StatusBadRequest, "sync_type must be 'full' or 'incremental'")
		return
	}
	conn, err := s.store.GetConnection(r.Context(), userID, connectionID)
	if errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "connection not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if conn.DisconnectedAt != nil {
		writeError(w, http.StatusBadRequest, "connection is disconnected")
		return
	}
	sinceTimestamp := ""
	if syncType == "incremental" {
		if last, err := s.store.GetLastSuccessfulRun(r.Context(), userID, connectionID); err == nil && last.CompletedAt != nil {
			sinceTimestamp = last.CompletedAt.UTC().Format(time.RFC3339)
		} else {
			syncType = "full"
		}
	}
	workflowID := "klaviyo-sync-" + masterdb.NewID()
	run, err := s.store.CreateScopedRun(r.Context(), userID, projectID, pipelineID, environmentID, connectionID, workflowID, syncType, deploymentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	temporalClient, err := client.Dial(client.Options{
		HostPort:  s.cfg.TemporalAddress,
		Namespace: s.cfg.TemporalNamespace,
	})
	if err != nil {
		_ = s.store.MarkRunFailed(r.Context(), run.ID, err.Error())
		writeError(w, http.StatusBadGateway, fmt.Sprintf("temporal unavailable: %v", err))
		return
	}
	defer temporalClient.Close()

	execution, err := temporalClient.ExecuteWorkflow(r.Context(), client.StartWorkflowOptions{
		ID:        workflowID,
		TaskQueue: s.cfg.TemporalTaskQueue,
	}, workflows.KlaviyoSyncWorkflow, workflows.SyncRequest{
		UserID:         userID,
		ProjectID:      projectID,
		PipelineID:     pipelineID,
		EnvironmentID:  environmentID,
		ConnectionID:   connectionID,
		RunID:          run.ID,
		DeploymentID:   deploymentID,
		SyncType:       syncType,
		SinceTimestamp: sinceTimestamp,
	})
	if err != nil {
		_ = s.store.MarkRunFailed(r.Context(), run.ID, err.Error())
		writeError(w, http.StatusBadGateway, fmt.Sprintf("workflow start failed: %v", err))
		return
	}
	_ = s.store.SetRunTemporalRunID(r.Context(), run.ID, execution.GetRunID())

	writeJSON(w, http.StatusAccepted, map[string]string{
		"run_id":          run.ID,
		"status":          "queued",
		"sync_type":       syncType,
		"project_id":      projectID,
		"pipeline_id":     pipelineID,
		"environment_id":  environmentID,
		"connection_id":   connectionID,
		"deployment_id":   deploymentID,
		"workflow_id":     execution.GetID(),
		"temporal_run_id": execution.GetRunID(),
	})
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	run, err := s.store.GetRun(r.Context(), auth.UserID, r.PathValue("id"))
	if errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "run not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) getProjectRun(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	projectID := r.PathValue("projectID")
	if _, err := s.store.GetProject(r.Context(), auth.UserID, projectID); errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "project not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	run, err := s.store.GetRun(r.Context(), auth.UserID, r.PathValue("id"))
	if errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "run not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if run.ProjectID != projectID {
		writeError(w, http.StatusNotFound, "run not found")
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) listProjectRuns(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	projectID := r.PathValue("projectID")
	if _, err := s.store.GetProject(r.Context(), auth.UserID, projectID); errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "project not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	runs, err := s.store.ListRunsByProject(r.Context(), auth.UserID, projectID, 50, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if runs == nil {
		runs = []masterdb.SyncRun{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"project_id": projectID, "runs": runs})
}

func (s *Server) listEnvironmentRuns(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	projectID := r.PathValue("projectID")
	environmentID := r.PathValue("environmentID")
	if !s.ensureProjectEnvironment(w, r) {
		return
	}
	runs, err := s.store.ListRunsByEnvironment(r.Context(), auth.UserID, environmentID, 50, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if runs == nil {
		runs = []masterdb.SyncRun{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"project_id": projectID, "environment_id": environmentID, "runs": runs})
}

func (s *Server) resolvePipelineDeployment(w http.ResponseWriter, r *http.Request, userID, projectID, pipelineID, environmentID, deploymentID string) (*masterdb.Deployment, bool) {
	if deploymentID != "" {
		dep, err := s.store.GetDeployment(r.Context(), userID, deploymentID)
		if errors.Is(err, masterdb.ErrNotFound) || (err == nil && (dep.ProjectID != projectID || dep.PipelineID != pipelineID)) {
			writeError(w, http.StatusNotFound, "deployment not found")
			return nil, false
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return nil, false
		}
		if environmentID != "" && dep.EnvironmentID != environmentID {
			writeError(w, http.StatusBadRequest, "deployment does not belong to environment")
			return nil, false
		}
		if !s.ensureProjectPipelineEnvironment(w, r, projectID, pipelineID, dep.EnvironmentID) {
			return nil, false
		}
		return dep, true
	}
	if !s.ensureProjectPipelineEnvironment(w, r, projectID, pipelineID, environmentID) {
		return nil, false
	}
	deps, err := s.store.ListPipelineEnvironmentDeployments(r.Context(), userID, pipelineID, environmentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return nil, false
	}
	if len(deps) == 0 {
		writeError(w, http.StatusBadRequest, "pipeline must be deployed to this environment before it can run")
		return nil, false
	}
	if len(deps) > 1 {
		writeError(w, http.StatusBadRequest, "deployment_id is required because this pipeline has multiple deployed versions in the environment")
		return nil, false
	}
	return &deps[0], true
}
func (s *Server) publicTrigger(w http.ResponseWriter, r *http.Request) {
	rawKey := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if rawKey == "" {
		writeError(w, http.StatusUnauthorized, "X-API-Key header required")
		return
	}
	dep, err := s.store.GetDeploymentByAPIKeyHash(r.Context(), masterdb.HashToken(rawKey))
	if errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "invalid api key")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	var req struct {
		SyncType string `json:"sync_type"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	r.Body.Close()
	if req.SyncType == "" {
		req.SyncType = "full"
	}
	if req.SyncType != "full" && req.SyncType != "incremental" {
		writeError(w, http.StatusBadRequest, "sync_type must be 'full' or 'incremental'")
		return
	}
	s.startSync(w, r, dep.UserID, dep.ProjectID, dep.PipelineID, dep.EnvironmentID, dep.ConnectionID, dep.ID, req.SyncType)
}
