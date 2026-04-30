package activities

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ag-patric-backend/internal/klaviyooauth"
	"ag-patric-backend/internal/vaultstore"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
)

func (a *Activities) FetchProfilePage(ctx context.Context, userID, connectionID, cursor, sinceTimestamp string) (FetchPageResult, error) {
	activity.RecordHeartbeat(ctx, "fetching klaviyo page")
	conn, err := a.loadConnection(ctx, userID, connectionID)
	if err != nil {
		return FetchPageResult{}, err
	}

	params := url.Values{}
	params.Set("page[size]", fmt.Sprintf("%d", a.cfg.KlaviyoPageSize))
	params.Set("fields[profile]", "email,phone_number,first_name,last_name,external_id,location,properties,created,updated")
	if cursor != "" {
		params.Set("page[cursor]", cursor)
	}
	if sinceTimestamp != "" {
		params.Set("filter", "greater-than(updated,"+sinceTimestamp+")")
	}
	reqURL := strings.TrimRight(a.cfg.KlaviyoBaseURL, "/") + "/profiles?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return FetchPageResult{}, err
	}
	authHeader, err := a.klaviyoAuthorization(ctx, conn)
	if err != nil {
		return FetchPageResult{}, err
	}
	req.Header.Set("Authorization", authHeader)
	req.Header.Set("revision", a.cfg.KlaviyoRevision)
	req.Header.Set("Accept", "application/json")

	resp, err := a.http.Do(req)
	if err != nil {
		return FetchPageResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return FetchPageResult{}, temporal.NewNonRetryableApplicationError("invalid klaviyo credentials", "KlaviyoAuth", nil)
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return FetchPageResult{}, fmt.Errorf("klaviyo temporary status %d", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return FetchPageResult{}, temporal.NewNonRetryableApplicationError(fmt.Sprintf("klaviyo status %d", resp.StatusCode), "KlaviyoBadRequest", nil)
	}

	var body struct {
		Data  []KlaviyoProfile `json:"data"`
		Links struct {
			Next *string `json:"next"`
		} `json:"links"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return FetchPageResult{}, err
	}

	result := FetchPageResult{Profiles: body.Data}
	if body.Links.Next != nil {
		result.NextCursor = extractCursor(*body.Links.Next)
	}
	return result, nil
}

func (a *Activities) FetchKlaviyoProfileCount(ctx context.Context, userID, connectionID, sinceTimestamp string) (int64, error) {
	activity.RecordHeartbeat(ctx, "fetching klaviyo profile count")
	conn, err := a.loadConnection(ctx, userID, connectionID)
	if err != nil {
		return 0, err
	}

	params := url.Values{}
	params.Set("page[size]", "1")
	if sinceTimestamp != "" {
		params.Set("filter", "greater-than(updated,"+sinceTimestamp+")")
	}
	reqURL := strings.TrimRight(a.cfg.KlaviyoBaseURL, "/") + "/profiles?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return 0, err
	}
	authHeader, err := a.klaviyoAuthorization(ctx, conn)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", authHeader)
	req.Header.Set("revision", a.cfg.KlaviyoRevision)
	req.Header.Set("Accept", "application/json")

	resp, err := a.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, nil
	}

	var body struct {
		Meta struct {
			Total *int64 `json:"total"`
		} `json:"meta"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, nil
	}
	if body.Meta.Total == nil {
		return 0, nil
	}
	return *body.Meta.Total, nil
}
func (a *Activities) klaviyoAuthorization(ctx context.Context, conn vaultstore.ConnectionSecrets) (string, error) {
	switch conn.AuthType {
	case "", "api_key":
		if conn.KlaviyoAPIKey == "" {
			return "", temporal.NewNonRetryableApplicationError("missing klaviyo api key", "KlaviyoAuth", nil)
		}
		return "Klaviyo-API-Key " + conn.KlaviyoAPIKey, nil
	case "oauth":
		accessToken, err := a.validOAuthAccessToken(ctx, conn)
		if err != nil {
			return "", err
		}
		return "Bearer " + accessToken, nil
	default:
		return "", temporal.NewNonRetryableApplicationError("unsupported klaviyo auth type", "KlaviyoAuth", nil)
	}
}

func (a *Activities) validOAuthAccessToken(ctx context.Context, conn vaultstore.ConnectionSecrets) (string, error) {
	if conn.AccessToken != "" && time.Now().UTC().Unix() < conn.ExpiresAt-60 {
		return conn.AccessToken, nil
	}
	if conn.RefreshToken == "" {
		return "", temporal.NewNonRetryableApplicationError("missing klaviyo oauth refresh token", "KlaviyoAuth", nil)
	}
	tokens, err := klaviyooauth.Refresh(ctx, a.http, klaviyooauth.Config{
		TokenURL:     a.cfg.KlaviyoOAuthTokenURL,
		ClientID:     a.cfg.KlaviyoOAuthClientID,
		ClientSecret: a.cfg.KlaviyoOAuthClientSecret,
		RedirectURI:  a.cfg.KlaviyoOAuthRedirectURI,
		Scopes:       a.cfg.KlaviyoOAuthScopes,
	}, conn.RefreshToken)
	if err != nil {
		return "", temporal.NewNonRetryableApplicationError(err.Error(), "KlaviyoAuth", nil)
	}
	if tokens.RefreshToken == "" {
		tokens.RefreshToken = conn.RefreshToken
	}
	conn.AuthType = "oauth"
	conn.AccessToken = tokens.AccessToken
	conn.RefreshToken = tokens.RefreshToken
	conn.TokenType = tokens.TokenType
	conn.Scope = tokens.Scope
	conn.ExpiresAt = tokens.ExpiresAt
	if err := a.secrets.SaveConnection(ctx, conn.VaultPath, conn); err != nil {
		return "", err
	}
	return tokens.AccessToken, nil
}
func extractCursor(nextURL string) string {
	parsed, err := url.Parse(nextURL)
	if err != nil {
		return ""
	}
	return parsed.Query().Get("page[cursor]")
}
