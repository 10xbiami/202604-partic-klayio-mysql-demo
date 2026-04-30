package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"ag-partic-backend/internal/masterdb"
)

func (s *Server) createWorkspace(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	var req struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	workspace, err := s.store.CreateWorkspace(r.Context(), auth.UserID, req.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, workspace)
}

func (s *Server) listWorkspaces(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	workspaces, err := s.store.ListWorkspaces(r.Context(), auth.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if workspaces == nil {
		workspaces = []masterdb.Workspace{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"workspaces": workspaces})
}

func (s *Server) getWorkspace(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	workspace, err := s.store.GetWorkspace(r.Context(), auth.UserID, r.PathValue("id"))
	if errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "workspace not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, workspace)
}

func (s *Server) createWorkspaceProject(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	var req struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	project, pipeline, err := s.store.CreateProject(r.Context(), auth.UserID, r.PathValue("id"), req.Name)
	if errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "workspace not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"project":          project,
		"default_pipeline": pipeline,
	})
}

func (s *Server) listWorkspaceProjects(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	workspaceID := r.PathValue("id")
	if _, err := s.store.GetWorkspace(r.Context(), auth.UserID, workspaceID); errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "workspace not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	projects, err := s.store.ListProjects(r.Context(), auth.UserID, workspaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if projects == nil {
		projects = []masterdb.Project{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"projects": projects})
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	project, err := s.store.GetProject(r.Context(), auth.UserID, r.PathValue("id"))
	if errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, project)
}

func (s *Server) listProjectPipelines(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	projectID := r.PathValue("id")
	if _, err := s.store.GetProject(r.Context(), auth.UserID, projectID); errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "project not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	pipelines, err := s.store.ListPipelines(r.Context(), auth.UserID, projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if pipelines == nil {
		pipelines = []masterdb.Pipeline{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"pipelines": pipelines})
}

func (s *Server) createProjectEnvironment(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	var req struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	env, err := s.store.CreateEnvironment(r.Context(), auth.UserID, r.PathValue("id"), req.Name)
	if errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") {
			writeError(w, http.StatusConflict, "environment name already exists in project")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, env)
}

func (s *Server) listProjectEnvironments(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	projectID := r.PathValue("id")
	if _, err := s.store.GetProject(r.Context(), auth.UserID, projectID); errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "project not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	envs, err := s.store.ListEnvironments(r.Context(), auth.UserID, projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if envs == nil {
		envs = []masterdb.Environment{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"environments": envs})
}
