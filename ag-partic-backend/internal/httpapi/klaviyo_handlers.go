package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ag-partic-backend/internal/klaviyooauth"
	"ag-partic-backend/internal/masterdb"
	"ag-partic-backend/internal/vaultstore"
)

func (s *Server) connectKlaviyo(w http.ResponseWriter, r *http.Request) {
	s.connectKlaviyoScoped(w, r, "", "")
}

func (s *Server) connectKlaviyoEnvironment(w http.ResponseWriter, r *http.Request) {
	if !s.ensureProjectEnvironment(w, r) {
		return
	}
	s.connectKlaviyoScoped(w, r, r.PathValue("projectID"), r.PathValue("environmentID"))
}

func (s *Server) connectKlaviyoScoped(w http.ResponseWriter, r *http.Request, projectID, environmentID string) {
	auth := mustAuth(r.Context())
	var req struct {
		Name          string `json:"name"`
		KlaviyoAPIKey string `json:"klaviyo_api_key"`
		MySQL         struct {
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
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		req.Name = "default"
	}
	if req.MySQL.Port == 0 {
		req.MySQL.Port = 3306
	}
	if req.KlaviyoAPIKey == "" || req.MySQL.Host == "" || req.MySQL.Database == "" || req.MySQL.Username == "" || req.MySQL.Password == "" {
		writeError(w, http.StatusBadRequest, "klaviyo_api_key and mysql host/database/username/password are required")
		return
	}

	connectionID := masterdb.NewID()
	vaultPath := vaultstore.ConnectionPath(auth.UserID, connectionID)
	if err := s.secrets.SaveConnection(r.Context(), vaultPath, vaultstore.ConnectionSecrets{
		AuthType:      "api_key",
		KlaviyoAPIKey: req.KlaviyoAPIKey,
		MySQLHost:     req.MySQL.Host,
		MySQLPort:     req.MySQL.Port,
		MySQLDatabase: req.MySQL.Database,
		MySQLUsername: req.MySQL.Username,
		MySQLPassword: req.MySQL.Password,
	}); err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("vault write failed: %v", err))
		return
	}

	conn, err := s.store.CreateConnection(r.Context(), masterdb.Connection{
		ID:            connectionID,
		UserID:        auth.UserID,
		ProjectID:     projectID,
		EnvironmentID: environmentID,
		Name:          req.Name,
		VaultPath:     vaultPath,
		AuthType:      "api_key",
		MySQLHost:     req.MySQL.Host,
		MySQLPort:     req.MySQL.Port,
		MySQLDatabase: req.MySQL.Database,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"connection_id":  conn.ID,
		"name":           conn.Name,
		"project_id":     conn.ProjectID,
		"environment_id": conn.EnvironmentID,
		"mysql_host":     conn.MySQLHost,
		"mysql_port":     conn.MySQLPort,
		"mysql_database": conn.MySQLDatabase,
	})
}

func (s *Server) startKlaviyoOAuth(w http.ResponseWriter, r *http.Request) {
	s.startKlaviyoOAuthScoped(w, r, "", "")
}

func (s *Server) startKlaviyoOAuthEnvironment(w http.ResponseWriter, r *http.Request) {
	if !s.ensureProjectEnvironment(w, r) {
		return
	}
	s.startKlaviyoOAuthScoped(w, r, r.PathValue("projectID"), r.PathValue("environmentID"))
}

func (s *Server) startKlaviyoOAuthScoped(w http.ResponseWriter, r *http.Request, projectID, environmentID string) {
	auth := mustAuth(r.Context())
	if s.cfg.KlaviyoOAuthClientID == "" || s.cfg.KlaviyoOAuthClientSecret == "" {
		writeError(w, http.StatusInternalServerError, "klaviyo oauth client id/secret is not configured")
		return
	}

	var req struct {
		Name                string `json:"name"`
		Scope               string `json:"scope"`
		FrontendRedirectURL string `json:"frontend_redirect_url"`
		MySQL               struct {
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
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		req.Name = "default-oauth"
	}
	if req.Scope == "" {
		req.Scope = s.cfg.KlaviyoOAuthScopes
	}
	req.Scope = normalizeKlaviyoScopes(req.Scope)
	if req.MySQL.Port == 0 {
		req.MySQL.Port = 3306
	}
	if req.MySQL.Host == "" || req.MySQL.Database == "" || req.MySQL.Username == "" || req.MySQL.Password == "" {
		writeError(w, http.StatusBadRequest, "mysql host/database/username/password are required")
		return
	}
	if req.FrontendRedirectURL != "" {
		if _, err := url.ParseRequestURI(req.FrontendRedirectURL); err != nil {
			writeError(w, http.StatusBadRequest, "frontend_redirect_url must be a valid absolute or root-relative URL")
			return
		}
	}

	codeVerifier, codeChallenge, err := klaviyooauth.NewPKCE()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "pkce generation failed")
		return
	}
	state, err := masterdb.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "state generation failed")
		return
	}

	connectionID := masterdb.NewID()
	vaultPath := vaultstore.ConnectionPath(auth.UserID, connectionID)
	if err := s.secrets.SaveConnection(r.Context(), vaultPath, vaultstore.ConnectionSecrets{
		AuthType:      "oauth",
		MySQLHost:     req.MySQL.Host,
		MySQLPort:     req.MySQL.Port,
		MySQLDatabase: req.MySQL.Database,
		MySQLUsername: req.MySQL.Username,
		MySQLPassword: req.MySQL.Password,
	}); err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("vault write failed: %v", err))
		return
	}

	oauthCfg := s.oauthConfig()
	oauthCfg.Scopes = req.Scope
	authURL, err := klaviyooauth.AuthorizationURL(oauthCfg, state, codeChallenge)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if err := s.store.CreateOAuthState(r.Context(), masterdb.OAuthState{
		State:               state,
		UserID:              auth.UserID,
		ProjectID:           projectID,
		EnvironmentID:       environmentID,
		ConnectionID:        connectionID,
		Name:                req.Name,
		VaultPath:           vaultPath,
		CodeVerifier:        codeVerifier,
		RedirectURI:         s.cfg.KlaviyoOAuthRedirectURI,
		FrontendRedirectURL: req.FrontendRedirectURL,
		MySQLHost:           req.MySQL.Host,
		MySQLPort:           req.MySQL.Port,
		MySQLDatabase:       req.MySQL.Database,
		ExpiresAt:           time.Now().Add(10 * time.Minute),
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"authorization_url":     authURL,
		"state":                 state,
		"connection_id":         connectionID,
		"project_id":            projectID,
		"environment_id":        environmentID,
		"redirect_uri":          s.cfg.KlaviyoOAuthRedirectURI,
		"frontend_redirect_url": req.FrontendRedirectURL,
		"expires_at":            time.Now().Add(10 * time.Minute).UTC().Format(time.RFC3339),
	})
}

func (s *Server) klaviyoOAuthCallback(w http.ResponseWriter, r *http.Request) {
	if errValue := r.URL.Query().Get("error"); errValue != "" {
		stateValue := r.URL.Query().Get("state")
		if stateValue != "" {
			if pending, err := s.store.GetOAuthState(r.Context(), stateValue); err == nil && pending.FrontendRedirectURL != "" {
				redirectOAuthResult(w, r, pending.FrontendRedirectURL, map[string]string{
					"status": "failed",
					"error":  errValue + ": " + r.URL.Query().Get("error_description"),
				})
				return
			}
		}
		writeError(w, http.StatusBadRequest, errValue+": "+r.URL.Query().Get("error_description"))
		return
	}
	code := r.URL.Query().Get("code")
	stateValue := r.URL.Query().Get("state")
	if code == "" || stateValue == "" {
		writeError(w, http.StatusBadRequest, "code and state are required")
		return
	}

	pending, err := s.store.GetOAuthState(r.Context(), stateValue)
	if errors.Is(err, masterdb.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "oauth state is invalid or expired")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	oauthCfg := s.oauthConfig()
	oauthCfg.RedirectURI = pending.RedirectURI
	tokens, err := klaviyooauth.ExchangeCode(r.Context(), http.DefaultClient, oauthCfg, code, pending.CodeVerifier)
	if err != nil {
		if pending.FrontendRedirectURL != "" {
			redirectOAuthResult(w, r, pending.FrontendRedirectURL, map[string]string{
				"status": "failed",
				"error":  err.Error(),
			})
			return
		}
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	secrets, err := s.secrets.LoadConnection(r.Context(), pending.VaultPath)
	if err != nil {
		if pending.FrontendRedirectURL != "" {
			redirectOAuthResult(w, r, pending.FrontendRedirectURL, map[string]string{
				"status": "failed",
				"error":  "vault read failed: " + err.Error(),
			})
			return
		}
		writeError(w, http.StatusBadGateway, fmt.Sprintf("vault read failed: %v", err))
		return
	}
	secrets.AuthType = "oauth"
	secrets.AccessToken = tokens.AccessToken
	secrets.RefreshToken = tokens.RefreshToken
	secrets.TokenType = tokens.TokenType
	secrets.Scope = tokens.Scope
	secrets.ExpiresAt = tokens.ExpiresAt
	if err := s.secrets.SaveConnection(r.Context(), pending.VaultPath, secrets); err != nil {
		if pending.FrontendRedirectURL != "" {
			redirectOAuthResult(w, r, pending.FrontendRedirectURL, map[string]string{
				"status": "failed",
				"error":  "vault write failed: " + err.Error(),
			})
			return
		}
		writeError(w, http.StatusBadGateway, fmt.Sprintf("vault write failed: %v", err))
		return
	}

	conn, err := s.store.CreateConnection(r.Context(), masterdb.Connection{
		ID:            pending.ConnectionID,
		UserID:        pending.UserID,
		ProjectID:     pending.ProjectID,
		EnvironmentID: pending.EnvironmentID,
		Name:          pending.Name,
		VaultPath:     pending.VaultPath,
		AuthType:      "oauth",
		MySQLHost:     pending.MySQLHost,
		MySQLPort:     pending.MySQLPort,
		MySQLDatabase: pending.MySQLDatabase,
	})
	if err != nil {
		if pending.FrontendRedirectURL != "" {
			redirectOAuthResult(w, r, pending.FrontendRedirectURL, map[string]string{
				"status": "failed",
				"error":  err.Error(),
			})
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.store.DeleteOAuthState(r.Context(), pending.State)

	if pending.FrontendRedirectURL != "" {
		redirectOAuthResult(w, r, pending.FrontendRedirectURL, map[string]string{
			"status":         "connected",
			"connection_id":  conn.ID,
			"project_id":     conn.ProjectID,
			"environment_id": conn.EnvironmentID,
			"auth_type":      conn.AuthType,
			"name":           conn.Name,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"connection_id":  conn.ID,
		"project_id":     conn.ProjectID,
		"environment_id": conn.EnvironmentID,
		"name":           conn.Name,
		"auth_type":      conn.AuthType,
		"mysql_host":     conn.MySQLHost,
		"mysql_port":     conn.MySQLPort,
		"mysql_database": conn.MySQLDatabase,
		"scope":          tokens.Scope,
		"expires_at":     time.Unix(tokens.ExpiresAt, 0).UTC().Format(time.RFC3339),
	})
}
func (s *Server) oauthConfig() klaviyooauth.Config {
	return klaviyooauth.Config{
		AuthorizeURL: s.cfg.KlaviyoOAuthAuthorizeURL,
		TokenURL:     s.cfg.KlaviyoOAuthTokenURL,
		ClientID:     s.cfg.KlaviyoOAuthClientID,
		ClientSecret: s.cfg.KlaviyoOAuthClientSecret,
		RedirectURI:  s.cfg.KlaviyoOAuthRedirectURI,
		Scopes:       s.cfg.KlaviyoOAuthScopes,
	}
}

func normalizeKlaviyoScopes(scopes string) string {
	seen := make(map[string]bool)
	ordered := make([]string, 0)
	for _, scope := range strings.Fields(scopes) {
		if scope == "" || seen[scope] {
			continue
		}
		seen[scope] = true
		ordered = append(ordered, scope)
	}
	for _, required := range []string{"accounts:read", "profiles:read"} {
		if !seen[required] {
			ordered = append([]string{required}, ordered...)
			seen[required] = true
		}
	}
	return strings.Join(ordered, " ")
}

func redirectOAuthResult(w http.ResponseWriter, r *http.Request, redirectURL string, values map[string]string) {
	parsed, err := url.Parse(redirectURL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "invalid frontend redirect url")
		return
	}
	query := parsed.Query()
	for key, value := range values {
		query.Set(key, value)
	}
	parsed.RawQuery = query.Encode()
	http.Redirect(w, r, parsed.String(), http.StatusFound)
}
