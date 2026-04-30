package httpapi

import (
	"net/http"

	"ag-patric-backend/internal/config"
	"ag-patric-backend/internal/masterdb"
	"ag-patric-backend/internal/vaultstore"
)

type Server struct {
	cfg     *config.Config
	store   *masterdb.Store
	secrets *vaultstore.Store
}

func NewServer(cfg *config.Config, store *masterdb.Store, secrets *vaultstore.Store) *Server {
	return &Server{cfg: cfg, store: store, secrets: secrets}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("POST /api/users", s.createUser)
	mux.HandleFunc("POST /api/login", s.login)
	mux.Handle("POST /api/logout", s.auth(http.HandlerFunc(s.logout)))
	mux.Handle("GET /api/workspaces", s.auth(http.HandlerFunc(s.listWorkspaces)))
	mux.Handle("POST /api/workspaces", s.auth(http.HandlerFunc(s.createWorkspace)))
	mux.Handle("GET /api/workspaces/{id}", s.auth(http.HandlerFunc(s.getWorkspace)))
	mux.Handle("GET /api/workspaces/{id}/projects", s.auth(http.HandlerFunc(s.listWorkspaceProjects)))
	mux.Handle("POST /api/workspaces/{id}/projects", s.auth(http.HandlerFunc(s.createWorkspaceProject)))
	mux.Handle("GET /api/projects/{id}", s.auth(http.HandlerFunc(s.getProject)))
	mux.Handle("GET /api/projects/{id}/pipelines", s.auth(http.HandlerFunc(s.listProjectPipelines)))
	mux.Handle("GET /api/projects/{id}/environments", s.auth(http.HandlerFunc(s.listProjectEnvironments)))
	mux.Handle("POST /api/projects/{id}/environments", s.auth(http.HandlerFunc(s.createProjectEnvironment)))
	mux.Handle("GET /api/projects/{projectID}/runs", s.auth(http.HandlerFunc(s.listProjectRuns)))
	mux.Handle("GET /api/projects/{projectID}/runs/{id}", s.auth(http.HandlerFunc(s.getProjectRun)))
	mux.Handle("GET /api/projects/{projectID}/environments/{environmentID}/connections", s.auth(http.HandlerFunc(s.listEnvironmentConnections)))
	mux.Handle("GET /api/projects/{projectID}/environments/{environmentID}/deployments", s.auth(http.HandlerFunc(s.listEnvironmentDeployments)))
	mux.Handle("GET /api/projects/{projectID}/environments/{environmentID}/runs", s.auth(http.HandlerFunc(s.listEnvironmentRuns)))
	mux.Handle("POST /api/projects/{projectID}/environments/{environmentID}/klaviyo/connect", s.auth(http.HandlerFunc(s.connectKlaviyoEnvironment)))
	mux.Handle("POST /api/projects/{projectID}/environments/{environmentID}/klaviyo/oauth/start", s.auth(http.HandlerFunc(s.startKlaviyoOAuthEnvironment)))
	mux.Handle("PATCH /api/projects/{projectID}/environments/{environmentID}/connections/{id}", s.auth(http.HandlerFunc(s.updateEnvironmentConnection)))
	mux.Handle("DELETE /api/projects/{projectID}/environments/{environmentID}/connections/{id}", s.auth(http.HandlerFunc(s.disconnectEnvironmentConnection)))
	mux.Handle("GET /api/projects/{projectID}/environments/{environmentID}/connections/{id}/runs", s.auth(http.HandlerFunc(s.listEnvironmentConnectionRuns)))
	mux.Handle("POST /api/projects/{projectID}/pipelines/{pipelineID}/execute", s.auth(http.HandlerFunc(s.executeProjectPipeline)))
	mux.Handle("POST /api/projects/{projectID}/pipelines/{pipelineID}/deployments", s.auth(http.HandlerFunc(s.createProjectDeployment)))
	mux.Handle("GET /api/projects/{projectID}/deployments", s.auth(http.HandlerFunc(s.listProjectDeployments)))
	mux.Handle("GET /api/projects/{projectID}/deployments/{id}", s.auth(http.HandlerFunc(s.getProjectDeployment)))
	mux.Handle("DELETE /api/projects/{projectID}/deployments/{id}", s.auth(http.HandlerFunc(s.deleteProjectDeployment)))
	mux.Handle("GET /api/projects/{projectID}/deployments/{id}/runs", s.auth(http.HandlerFunc(s.listProjectDeploymentRuns)))
	mux.Handle("POST /api/klaviyo/connect", s.auth(http.HandlerFunc(s.connectKlaviyo)))
	mux.Handle("POST /api/klaviyo/oauth/start", s.auth(http.HandlerFunc(s.startKlaviyoOAuth)))
	mux.HandleFunc("GET /api/klaviyo/oauth/callback", s.klaviyoOAuthCallback)
	mux.Handle("GET /api/connections", s.auth(http.HandlerFunc(s.listConnections)))
	mux.Handle("PATCH /api/connections/{id}", s.auth(http.HandlerFunc(s.updateConnection)))
	mux.Handle("GET /api/connections/{id}/runs", s.auth(http.HandlerFunc(s.listConnectionRuns)))
	mux.Handle("POST /api/execute", s.auth(http.HandlerFunc(s.execute)))
	mux.Handle("GET /api/runs/{id}", s.auth(http.HandlerFunc(s.getRun)))
	mux.Handle("POST /api/deployments", s.auth(http.HandlerFunc(s.createDeployment)))
	mux.Handle("GET /api/deployments", s.auth(http.HandlerFunc(s.listDeployments)))
	mux.Handle("GET /api/deployments/{id}", s.auth(http.HandlerFunc(s.getDeployment)))
	mux.Handle("DELETE /api/deployments/{id}", s.auth(http.HandlerFunc(s.deleteDeployment)))
	mux.Handle("GET /api/deployments/{id}/runs", s.auth(http.HandlerFunc(s.listDeploymentRuns)))
	mux.HandleFunc("POST /api/public/trigger", s.publicTrigger)
	return withCORS(withJSONContent(mux))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
