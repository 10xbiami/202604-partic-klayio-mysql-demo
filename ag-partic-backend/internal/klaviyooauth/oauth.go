package klaviyooauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Config struct {
	AuthorizeURL string
	TokenURL     string
	ClientID     string
	ClientSecret string
	RedirectURI  string
	Scopes       string
}

type TokenSet struct {
	AccessToken  string
	RefreshToken string
	TokenType    string
	Scope        string
	ExpiresAt    int64
}

func NewPKCE() (string, string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", "", err
	}
	verifier := base64.RawURLEncoding.EncodeToString(bytes)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

func AuthorizationURL(cfg Config, state, codeChallenge string) (string, error) {
	if cfg.ClientID == "" {
		return "", fmt.Errorf("klaviyo oauth client id is not configured")
	}
	if cfg.RedirectURI == "" {
		return "", fmt.Errorf("klaviyo oauth redirect uri is not configured")
	}
	parsed, err := url.Parse(cfg.AuthorizeURL)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set("response_type", "code")
	query.Set("client_id", cfg.ClientID)
	query.Set("redirect_uri", cfg.RedirectURI)
	query.Set("scope", cfg.Scopes)
	query.Set("state", state)
	query.Set("code_challenge_method", "S256")
	query.Set("code_challenge", codeChallenge)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func ExchangeCode(ctx context.Context, httpClient *http.Client, cfg Config, code, codeVerifier string) (TokenSet, error) {
	values := url.Values{}
	values.Set("grant_type", "authorization_code")
	values.Set("code", code)
	values.Set("code_verifier", codeVerifier)
	values.Set("redirect_uri", cfg.RedirectURI)
	return tokenRequest(ctx, httpClient, cfg, values)
}

func Refresh(ctx context.Context, httpClient *http.Client, cfg Config, refreshToken string) (TokenSet, error) {
	values := url.Values{}
	values.Set("grant_type", "refresh_token")
	values.Set("refresh_token", refreshToken)
	return tokenRequest(ctx, httpClient, cfg, values)
}

func tokenRequest(ctx context.Context, httpClient *http.Client, cfg Config, values url.Values) (TokenSet, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return TokenSet{}, fmt.Errorf("klaviyo oauth client id/secret is not configured")
	}
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.TokenURL, strings.NewReader(values.Encode()))
	if err != nil {
		return TokenSet{}, err
	}
	req.SetBasicAuth(cfg.ClientID, cfg.ClientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return TokenSet{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var errBody struct {
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&errBody)
		if errBody.Error != "" {
			return TokenSet{}, fmt.Errorf("klaviyo oauth token request failed: %s %s", errBody.Error, errBody.ErrorDescription)
		}
		return TokenSet{}, fmt.Errorf("klaviyo oauth token request failed: status %d", resp.StatusCode)
	}

	var body struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int64  `json:"expires_in"`
		Scope        string `json:"scope"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return TokenSet{}, err
	}
	if body.AccessToken == "" {
		return TokenSet{}, fmt.Errorf("klaviyo oauth token response missing access_token")
	}
	if body.TokenType == "" {
		body.TokenType = "bearer"
	}
	return TokenSet{
		AccessToken:  body.AccessToken,
		RefreshToken: body.RefreshToken,
		TokenType:    body.TokenType,
		Scope:        body.Scope,
		ExpiresAt:    time.Now().UTC().Unix() + body.ExpiresIn,
	}, nil
}
