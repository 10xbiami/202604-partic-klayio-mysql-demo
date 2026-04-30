package vaultstore

import (
	"context"
	"fmt"

	vault "github.com/hashicorp/vault/api"
)

type Store struct {
	client *vault.Client
}

type ConnectionSecrets struct {
	VaultPath     string
	AuthType      string
	KlaviyoAPIKey string
	AccessToken   string
	RefreshToken  string
	TokenType     string
	Scope         string
	ExpiresAt     int64
	MySQLHost     string
	MySQLPort     int
	MySQLDatabase string
	MySQLUsername string
	MySQLPassword string
}

func New(addr, token string) (*Store, error) {
	client, err := vault.NewClient(&vault.Config{Address: addr})
	if err != nil {
		return nil, err
	}
	client.SetToken(token)
	return &Store{client: client}, nil
}

func ConnectionPath(userID, connectionID string) string {
	return fmt.Sprintf("connections/%s/%s", userID, connectionID)
}

func (s *Store) SaveConnection(ctx context.Context, path string, secrets ConnectionSecrets) error {
	_, err := s.client.KVv2("secret").Put(ctx, path, map[string]interface{}{
		"auth_type":       secrets.AuthType,
		"klaviyo_api_key": secrets.KlaviyoAPIKey,
		"access_token":    secrets.AccessToken,
		"refresh_token":   secrets.RefreshToken,
		"token_type":      secrets.TokenType,
		"scope":           secrets.Scope,
		"expires_at":      secrets.ExpiresAt,
		"mysql_host":      secrets.MySQLHost,
		"mysql_port":      secrets.MySQLPort,
		"mysql_database":  secrets.MySQLDatabase,
		"mysql_username":  secrets.MySQLUsername,
		"mysql_password":  secrets.MySQLPassword,
	})
	return err
}

func (s *Store) LoadConnection(ctx context.Context, path string) (ConnectionSecrets, error) {
	secret, err := s.client.KVv2("secret").Get(ctx, path)
	if err != nil {
		return ConnectionSecrets{}, err
	}
	return ConnectionSecrets{
		AuthType:      stringValue(secret.Data["auth_type"]),
		KlaviyoAPIKey: stringValue(secret.Data["klaviyo_api_key"]),
		AccessToken:   stringValue(secret.Data["access_token"]),
		RefreshToken:  stringValue(secret.Data["refresh_token"]),
		TokenType:     stringValue(secret.Data["token_type"]),
		Scope:         stringValue(secret.Data["scope"]),
		ExpiresAt:     int64Value(secret.Data["expires_at"]),
		MySQLHost:     stringValue(secret.Data["mysql_host"]),
		MySQLPort:     intValue(secret.Data["mysql_port"]),
		MySQLDatabase: stringValue(secret.Data["mysql_database"]),
		MySQLUsername: stringValue(secret.Data["mysql_username"]),
		MySQLPassword: stringValue(secret.Data["mysql_password"]),
	}, nil
}

func stringValue(value interface{}) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func int64Value(value interface{}) int64 {
	switch typed := value.(type) {
	case int:
		return int64(typed)
	case int64:
		return typed
	case float64:
		return int64(typed)
	case jsonNumber:
		n, _ := typed.Int64()
		return n
	default:
		var n int64
		_, _ = fmt.Sscanf(fmt.Sprint(value), "%d", &n)
		return n
	}
}

func intValue(value interface{}) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case jsonNumber:
		n, _ := typed.Int64()
		return int(n)
	default:
		var n int
		_, _ = fmt.Sscanf(fmt.Sprint(value), "%d", &n)
		return n
	}
}

type jsonNumber interface {
	Int64() (int64, error)
}
