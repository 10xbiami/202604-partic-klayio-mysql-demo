package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ag-partic-backend/internal/masterdb"
)

func (s *Server) listConnections(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	conns, err := s.store.ListConnections(r.Context(), auth.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type connResponse struct {
		ID            string    `json:"id"`
		ProjectID     string    `json:"project_id,omitempty"`
		EnvironmentID string    `json:"environment_id,omitempty"`
		Name          string    `json:"name"`
		AuthType      string    `json:"auth_type"`
		MySQLHost     string    `json:"mysql_host"`
		MySQLPort     int       `json:"mysql_port"`
		MySQLDatabase string    `json:"mysql_database"`
		CreatedAt     time.Time `json:"created_at"`
	}
	out := make([]connResponse, 0, len(conns))
	for _, c := range conns {
		out = append(out, connResponse{
			ID:            c.ID,
			ProjectID:     c.ProjectID,
			EnvironmentID: c.EnvironmentID,
			Name:          c.Name,
			AuthType:      c.AuthType,
			MySQLHost:     c.MySQLHost,
			MySQLPort:     c.MySQLPort,
			MySQLDatabase: c.MySQLDatabase,
			CreatedAt:     c.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"connections": out})
}

func (s *Server) listEnvironmentConnections(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	projectID := r.PathValue("projectID")
	environmentID := r.PathValue("environmentID")
	if !s.ensureProjectEnvironment(w, r) {
		return
	}
	conns, err := s.store.ListConnectionsByEnvironment(r.Context(), auth.UserID, environmentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if conns == nil {
		conns = []masterdb.Connection{}
	}
	deps, err := s.store.ListEnvironmentDeployments(r.Context(), auth.UserID, environmentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"project_id":     projectID,
		"environment_id": environmentID,
		"connections":    publicConnections(conns, deps),
	})
}

func (s *Server) updateEnvironmentConnection(w http.ResponseWriter, r *http.Request) {
	if !s.ensureProjectEnvironment(w, r) {
		return
	}
	s.updateConnection(w, r)
}

func (s *Server) listEnvironmentConnectionRuns(w http.ResponseWriter, r *http.Request) {
	if !s.ensureProjectEnvironment(w, r) {
		return
	}
	s.listConnectionRuns(w, r)
}

func (s *Server) disconnectEnvironmentConnection(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	if !s.ensureProjectEnvironment(w, r) {
		return
	}
	connectionID := r.PathValue("id")
	environmentID := r.PathValue("environmentID")
	if _, err := s.store.GetConnectionInEnvironment(r.Context(), auth.UserID, environmentID, connectionID); errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "connection not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.DisconnectConnection(r.Context(), auth.UserID, connectionID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) updateConnection(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	connectionID := r.PathValue("id")

	var req struct {
		Name          string `json:"name"`
		KlaviyoAPIKey string `json:"klaviyo_api_key"`
		MySQL         *struct {
			Host     string `json:"host"`
			Port     int    `json:"port"`
			Database string `json:"database"`
			Username string `json:"username"`
			Password string `json:"password"`
		} `json:"mysql"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	var conn *masterdb.Connection
	var err error
	if environmentID := r.PathValue("environmentID"); environmentID != "" {
		conn, err = s.store.GetConnectionInEnvironment(r.Context(), auth.UserID, environmentID, connectionID)
	} else {
		conn, err = s.store.GetConnection(r.Context(), auth.UserID, connectionID)
	}
	if errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "connection not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	name := conn.Name
	if strings.TrimSpace(req.Name) != "" {
		name = strings.TrimSpace(req.Name)
	}
	mysqlHost := conn.MySQLHost
	mysqlPort := conn.MySQLPort
	mysqlDatabase := conn.MySQLDatabase

	if req.MySQL != nil {
		if req.MySQL.Host != "" {
			mysqlHost = req.MySQL.Host
		}
		if req.MySQL.Port != 0 {
			mysqlPort = req.MySQL.Port
		}
		if req.MySQL.Database != "" {
			mysqlDatabase = req.MySQL.Database
		}
		secrets, err := s.secrets.LoadConnection(r.Context(), conn.VaultPath)
		if err != nil {
			writeError(w, http.StatusBadGateway, fmt.Sprintf("vault read failed: %v", err))
			return
		}
		if req.MySQL.Username != "" {
			secrets.MySQLUsername = req.MySQL.Username
		}
		if req.MySQL.Password != "" {
			secrets.MySQLPassword = req.MySQL.Password
		}
		secrets.MySQLHost = mysqlHost
		secrets.MySQLPort = mysqlPort
		secrets.MySQLDatabase = mysqlDatabase
		if err := s.secrets.SaveConnection(r.Context(), conn.VaultPath, secrets); err != nil {
			writeError(w, http.StatusBadGateway, fmt.Sprintf("vault write failed: %v", err))
			return
		}
	}

	if req.KlaviyoAPIKey != "" && conn.AuthType == "api_key" {
		secrets, err := s.secrets.LoadConnection(r.Context(), conn.VaultPath)
		if err != nil {
			writeError(w, http.StatusBadGateway, fmt.Sprintf("vault read failed: %v", err))
			return
		}
		secrets.KlaviyoAPIKey = req.KlaviyoAPIKey
		if err := s.secrets.SaveConnection(r.Context(), conn.VaultPath, secrets); err != nil {
			writeError(w, http.StatusBadGateway, fmt.Sprintf("vault write failed: %v", err))
			return
		}
	}

	if err := s.store.UpdateConnectionMySQL(r.Context(), auth.UserID, connectionID, name, mysqlHost, mysqlPort, mysqlDatabase); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"id":              connectionID,
		"name":            name,
		"mysql_host":      mysqlHost,
		"mysql_port":      mysqlPort,
		"mysql_database":  mysqlDatabase,
		"disconnected_at": nil,
	})
}

func (s *Server) listConnectionRuns(w http.ResponseWriter, r *http.Request) {
	auth := mustAuth(r.Context())
	connectionID := r.PathValue("id")
	var err error
	if environmentID := r.PathValue("environmentID"); environmentID != "" {
		_, err = s.store.GetConnectionInEnvironment(r.Context(), auth.UserID, environmentID, connectionID)
	} else {
		_, err = s.store.GetConnection(r.Context(), auth.UserID, connectionID)
	}
	if errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusNotFound, "connection not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	runs, err := s.store.ListRunsByConnection(r.Context(), auth.UserID, connectionID, 50, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if runs == nil {
		runs = []masterdb.SyncRun{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"runs": runs})
}
func (s *Server) ensureProjectEnvironment(w http.ResponseWriter, r *http.Request) bool {
	projectID := r.PathValue("projectID")
	environmentID := r.PathValue("environmentID")
	return s.ensureProjectEnvironmentIDs(w, r, projectID, environmentID)
}

func (s *Server) ensureProjectEnvironmentIDs(w http.ResponseWriter, r *http.Request, projectID, environmentID string) bool {
	auth := mustAuth(r.Context())
	env, err := s.store.GetEnvironment(r.Context(), auth.UserID, environmentID)
	if errors.Is(err, masterdb.ErrNotFound) || (err == nil && env.ProjectID != projectID) {
		writeError(w, http.StatusNotFound, "environment not found")
		return false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return false
	}
	return true
}

func (s *Server) ensureProjectPipelineEnvironment(w http.ResponseWriter, r *http.Request, projectID, pipelineID, environmentID string) bool {
	auth := mustAuth(r.Context())
	pipeline, err := s.store.GetPipeline(r.Context(), auth.UserID, pipelineID)
	if errors.Is(err, masterdb.ErrNotFound) || (err == nil && pipeline.ProjectID != projectID) {
		writeError(w, http.StatusNotFound, "pipeline not found")
		return false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return false
	}
	return s.ensureProjectEnvironmentIDs(w, r, projectID, environmentID)
}

func (s *Server) resolveEnvironmentConnection(w http.ResponseWriter, r *http.Request, userID, environmentID, connectionID string) (*masterdb.Connection, bool) {
	if connectionID != "" {
		conn, err := s.store.GetConnectionInEnvironment(r.Context(), userID, environmentID, connectionID)
		if errors.Is(err, masterdb.ErrNotFound) {
			writeError(w, http.StatusNotFound, "connection not found in environment")
			return nil, false
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return nil, false
		}
		if conn.DisconnectedAt != nil {
			writeError(w, http.StatusBadRequest, "connection is disconnected")
			return nil, false
		}
		return conn, true
	}
	conns, err := s.store.ListConnectionsByEnvironment(r.Context(), userID, environmentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return nil, false
	}
	active := make([]masterdb.Connection, 0, len(conns))
	for _, conn := range conns {
		if conn.DisconnectedAt == nil {
			active = append(active, conn)
		}
	}
	if len(active) == 0 {
		writeError(w, http.StatusBadRequest, "environment has no connection credentials")
		return nil, false
	}
	if len(active) > 1 {
		writeError(w, http.StatusBadRequest, "connection_id is required because this environment has multiple credentials")
		return nil, false
	}
	return &active[0], true
}

func publicConnections(conns []masterdb.Connection, deps []masterdb.Deployment) []map[string]interface{} {
	depsByConnection := make(map[string][]map[string]interface{})
	for _, dep := range deps {
		depsByConnection[dep.ConnectionID] = append(depsByConnection[dep.ConnectionID], map[string]interface{}{
			"deployment_id": dep.ID,
			"pipeline_id":   dep.PipelineID,
			"version":       dep.Version,
			"name":          dep.Name,
			"created_at":    dep.CreatedAt,
		})
	}
	out := make([]map[string]interface{}, 0, len(conns))
	for _, c := range conns {
		status := "connected"
		if c.DisconnectedAt != nil {
			status = "disconnected"
		}
		deploymentVersions := depsByConnection[c.ID]
		if deploymentVersions == nil {
			deploymentVersions = []map[string]interface{}{}
		}
		out = append(out, map[string]interface{}{
			"id":                  c.ID,
			"project_id":          c.ProjectID,
			"environment_id":      c.EnvironmentID,
			"name":                c.Name,
			"auth_type":           c.AuthType,
			"status":              status,
			"mysql_host":          c.MySQLHost,
			"mysql_port":          c.MySQLPort,
			"mysql_database":      c.MySQLDatabase,
			"created_at":          c.CreatedAt,
			"disconnected_at":     c.DisconnectedAt,
			"deployment_versions": deploymentVersions,
		})
	}
	return out
}
