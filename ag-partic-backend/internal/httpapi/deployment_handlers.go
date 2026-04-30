package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"ag-partic-backend/internal/masterdb"
)

func (s *Server) createDeployment(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	var req struct {
		ConnectionID string `json:"connection_id"`
		Name         string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.ConnectionID == "" || req.Name == "" {
		writeError(w, http.StatusBadRequest, "connection_id and name are required")
		return
	}
	if _, err := s.store.GetConnection(r.Context(), auth.UserID, req.ConnectionID); errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "connection not found")
		return
	}
	rawKey, err := masterdb.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "key generation failed")
		return
	}
	dep, err := s.store.CreateDeployment(r.Context(), masterdb.Deployment{
		UserID:       auth.UserID,
		ConnectionID: req.ConnectionID,
		Name:         req.Name,
		APIKeyHash:   masterdb.HashToken(rawKey),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"id":            dep.ID,
		"name":          dep.Name,
		"connection_id": dep.ConnectionID,
		"version":       dep.Version,
		"api_key":       rawKey,
		"created_at":    dep.CreatedAt,
	})
}

func (s *Server) createProjectDeployment(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	projectID := r.PathValue("projectID")
	pipelineID := r.PathValue("pipelineID")
	var req struct {
		EnvironmentID string `json:"environment_id"`
		ConnectionID  string `json:"connection_id"`
		Name          string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || req.EnvironmentID == "" {
		writeError(w, http.StatusBadRequest, "name and environment_id are required")
		return
	}
	if !s.ensureProjectPipelineEnvironment(w, r, projectID, pipelineID, req.EnvironmentID) {
		return
	}
	conn, ok := s.resolveEnvironmentConnection(w, r, auth.UserID, req.EnvironmentID, req.ConnectionID)
	if !ok {
		return
	}
	rawKey, err := masterdb.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "key generation failed")
		return
	}
	dep, err := s.store.CreateDeployment(r.Context(), masterdb.Deployment{
		UserID:        auth.UserID,
		ProjectID:     projectID,
		PipelineID:    pipelineID,
		EnvironmentID: req.EnvironmentID,
		ConnectionID:  conn.ID,
		Name:          req.Name,
		APIKeyHash:    masterdb.HashToken(rawKey),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"id":             dep.ID,
		"name":           dep.Name,
		"project_id":     dep.ProjectID,
		"pipeline_id":    dep.PipelineID,
		"environment_id": dep.EnvironmentID,
		"connection_id":  dep.ConnectionID,
		"version":        dep.Version,
		"api_key":        rawKey,
		"created_at":     dep.CreatedAt,
	})
}

func (s *Server) listDeployments(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	deps, err := s.store.ListDeployments(r.Context(), auth.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if deps == nil {
		deps = []masterdb.Deployment{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"deployments": deps})
}

func (s *Server) listProjectDeployments(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	projectID := r.PathValue("projectID")
	if _, err := s.store.GetProject(r.Context(), auth.UserID, projectID); errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "project not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	deps, err := s.store.ListProjectDeployments(r.Context(), auth.UserID, projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if deps == nil {
		deps = []masterdb.Deployment{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"project_id": projectID, "deployments": deps})
}

func (s *Server) listEnvironmentDeployments(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	projectID := r.PathValue("projectID")
	environmentID := r.PathValue("environmentID")
	if !s.ensureProjectEnvironment(w, r) {
		return
	}
	deps, err := s.store.ListEnvironmentDeployments(r.Context(), auth.UserID, environmentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if deps == nil {
		deps = []masterdb.Deployment{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"project_id": projectID, "environment_id": environmentID, "deployments": deps})
}

func (s *Server) getDeployment(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	dep, err := s.store.GetDeployment(r.Context(), auth.UserID, r.PathValue("id"))
	if errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "deployment not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, dep)
}

func (s *Server) getProjectDeployment(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	projectID := r.PathValue("projectID")
	dep, err := s.store.GetDeployment(r.Context(), auth.UserID, r.PathValue("id"))
	if errors.Is(err, masterdb.ErrNotFound) || (err == nil && dep.ProjectID != projectID) {
		writeError(w, http.StatusNotFound, "deployment not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, dep)
}

func (s *Server) deleteDeployment(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	err := s.store.DeleteDeployment(r.Context(), auth.UserID, r.PathValue("id"))
	if errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "deployment not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteProjectDeployment(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	projectID := r.PathValue("projectID")
	dep, err := s.store.GetDeployment(r.Context(), auth.UserID, r.PathValue("id"))
	if errors.Is(err, masterdb.ErrNotFound) || (err == nil && dep.ProjectID != projectID) {
		writeError(w, http.StatusNotFound, "deployment not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.DeleteDeployment(r.Context(), auth.UserID, dep.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listDeploymentRuns(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	deploymentID := r.PathValue("id")
	if _, err := s.store.GetDeployment(r.Context(), auth.UserID, deploymentID); errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "deployment not found")
		return
	}
	runs, err := s.store.ListRunsByDeployment(r.Context(), auth.UserID, deploymentID, 50, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if runs == nil {
		runs = []masterdb.SyncRun{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"runs": runs})
}

func (s *Server) listProjectDeploymentRuns(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	projectID := r.PathValue("projectID")
	deploymentID := r.PathValue("id")
	dep, err := s.store.GetDeployment(r.Context(), auth.UserID, deploymentID)
	if errors.Is(err, masterdb.ErrNotFound) || (err == nil && dep.ProjectID != projectID) {
		writeError(w, http.StatusNotFound, "deployment not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	runs, err := s.store.ListRunsByDeployment(r.Context(), auth.UserID, deploymentID, 50, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if runs == nil {
		runs = []masterdb.SyncRun{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"project_id": projectID, "runs": runs})
}
