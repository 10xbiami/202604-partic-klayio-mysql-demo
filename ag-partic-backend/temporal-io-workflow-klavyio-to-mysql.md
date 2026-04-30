# Temporal.io Klaviyo-to-MySQL Profile Sync (Go)

## Context

Greenfield Go project that durably migrates all Klaviyo profile data into MySQL using Temporal.io. Fully portable — only Docker required on the host. Go compiles to a static binary; the Docker image is ~15MB.

---

## Project Structure

```
/
├── cmd/
│   ├── worker/main.go          # starts Temporal worker
│   ├── client/main.go          # triggers workflow
│   └── setup-oauth/main.go     # headless one-time OAuth setup
├── internal/
│   ├── config/config.go
│   ├── auth/oauth.go
│   ├── activities/
│   │   ├── klaviyo.go
│   │   └── mysql.go
│   └── workflows/
│       └── klaviyo_sync.go
├── vault/
│   ├── config/vault.hcl
│   ├── policies/worker.hcl     # worker policy — read-only, no list, no admin
│   ├── data/                   # bind mount — Vault encrypted storage (git-ignored)
│   └── scripts/init.sh         # auto-init + unseal + create worker token → .env
├── mysql/
│   └── data/                   # bind mount — MySQL data files (git-ignored)
├── migrations/
│   ├── 001_create_profiles.sql
│   └── 002_create_sync_runs.sql
├── go.mod
├── Dockerfile
├── .dockerignore
├── docker-compose.yml
├── .env.example        ← committed (Vault address + Temporal/Klaviyo tuning, no secrets)
├── .env                ← git-ignored (vault-init appends VAULT_TOKEN + VAULT_UNSEAL_KEY here)
└── .gitignore          #   root token is NEVER in .env — printed once, stored offline
```

---

## Tech Stack

| Need | Library | Why |
|------|---------|-----|
| Temporal | `go.temporal.io/sdk` | Native SDK, Temporal is written in Go |
| HTTP | `net/http` (stdlib) | No dependency needed; custom retry wrapper |
| Rate limiting | `golang.org/x/time/rate` | Built-in token bucket, no custom code |
| MySQL | `github.com/go-sql-driver/mysql` + `database/sql` | Official driver, connection pool built into `database/sql` |
| Env config | `github.com/joho/godotenv` | `.env` loading; config read via `os.Getenv` |
| Logging | `go.uber.org/zap` | Structured, compatible with Temporal worker logs |

---

## `go.mod`

```
module klaviyo-temporal-sync

go 1.22

require (
    go.temporal.io/sdk             v1.27.0
    github.com/go-sql-driver/mysql v1.8.1
    golang.org/x/time              v0.5.0
    github.com/joho/godotenv       v1.5.1
    go.uber.org/zap                v1.27.0
    github.com/hashicorp/vault/api v1.14.0
)
```

---

## `internal/config/config.go`

Config is split into two layers:

| Layer | Source | Contains |
|-------|--------|----------|
| Structural | `.env` file / env vars | Ports, hosts, queue names, page sizes — safe to inspect |
| Secrets | Vault `secret/klaviyo-sync/credentials` | Client ID/secret, MySQL password |

`VAULT_TOKEN` is the only value set in the shell (never in `.env`).

```go
package config

import (
    "context"
    "fmt"
    "os"
    "strconv"

    vault "github.com/hashicorp/vault/api"
)

type Config struct {
    // Structural — from .env (safe to share, no connection details)
    KlaviyoBaseURL         string
    KlaviyoOAuthTokenURL   string
    KlaviyoOAuthAuthURL    string
    KlaviyoPageSize        int
    KlaviyoConcurrentFetch int
    KlaviyoRateLimit       float64
    KlaviyoRateBuffer      float64
    KlaviyoRedirectURI     string
    MySQLPoolSize          int
    MySQLBatchSize         int
    TemporalAddress        string
    TemporalNamespace      string
    TemporalTaskQueue      string
    VaultAddr              string

    // Secrets — from Vault secret/klaviyo-sync/credentials (populated by LoadSecrets)
    KlaviyoClientID     string
    KlaviyoClientSecret string
    MySQLHost           string   // moved to Vault — client cannot see DB location
    MySQLPort           string
    MySQLUser           string
    MySQLDatabase       string
    MySQLPassword       string
}

// LoadStructural reads all non-sensitive config from .env.
// Every value is overridable via environment variable — no hardcoded tuning.
func LoadStructural() *Config {
    return &Config{
        KlaviyoBaseURL:         getEnv("KLAVIYO_BASE_URL",          "https://a.klaviyo.com/api"),
        KlaviyoOAuthTokenURL:   getEnv("KLAVIYO_OAUTH_TOKEN_URL",   "https://a.klaviyo.com/oauth/token"),
        KlaviyoOAuthAuthURL:    getEnv("KLAVIYO_OAUTH_AUTH_URL",    "https://a.klaviyo.com/oauth/authorize"),
        KlaviyoPageSize:        intEnv("KLAVIYO_PAGE_SIZE",          100),
        KlaviyoConcurrentFetch: intEnv("KLAVIYO_CONCURRENT_FETCHES", 5),
        KlaviyoRateLimit:       floatEnv("KLAVIYO_RATE_LIMIT",       75.0),
        KlaviyoRateBuffer:      floatEnv("KLAVIYO_RATE_BUFFER",      0.8),
        KlaviyoRedirectURI:     getEnv("KLAVIYO_REDIRECT_URI",      "http://localhost:3000/oauth/callback"),
        MySQLPoolSize:          intEnv("MYSQL_POOL_SIZE",            10),
        MySQLBatchSize:         intEnv("MYSQL_BATCH_SIZE",           100),
        TemporalAddress:        getEnv("TEMPORAL_ADDRESS",           "temporal:7233"),
        TemporalNamespace:      getEnv("TEMPORAL_NAMESPACE",         "default"),
        TemporalTaskQueue:      getEnv("TEMPORAL_TASK_QUEUE",        "klaviyo-sync"),
        VaultAddr:              getEnv("VAULT_ADDR",                 "http://vault:8200"),
    }
}

// LoadSecrets fetches all sensitive values from Vault, including full MySQL connection details.
func (cfg *Config) LoadSecrets(ctx context.Context) error {
    client, err := vault.NewClient(&vault.Config{Address: cfg.VaultAddr})
    if err != nil { return fmt.Errorf("vault client: %w", err) }
    client.SetToken(os.Getenv("VAULT_TOKEN"))  // auto-written to .env by vault-init

    secret, err := client.KVv2("secret").Get(ctx, "klaviyo-sync/credentials")
    if err != nil { return fmt.Errorf("vault read credentials: %w", err) }

    cfg.KlaviyoClientID     = mustStr(secret.Data, "klaviyo_client_id")
    cfg.KlaviyoClientSecret = mustStr(secret.Data, "klaviyo_client_secret")
    cfg.MySQLHost           = mustStr(secret.Data, "mysql_host")
    cfg.MySQLPort           = mustStr(secret.Data, "mysql_port")
    cfg.MySQLUser           = mustStr(secret.Data, "mysql_user")
    cfg.MySQLDatabase       = mustStr(secret.Data, "mysql_database")
    cfg.MySQLPassword       = mustStr(secret.Data, "mysql_password")
    return nil
}

// NewVaultClient returns a ready-to-use Vault client (used by auth/oauth.go too).
func NewVaultClient(addr string) (*vault.Client, error) {
    client, err := vault.NewClient(&vault.Config{Address: addr})
    if err != nil { return nil, err }
    client.SetToken(os.Getenv("VAULT_TOKEN"))
    return client, nil
}

func mustStr(data map[string]interface{}, key string) string {
    if v, ok := data[key].(string); ok { return v }
    panic(fmt.Sprintf("vault secret missing key: %s", key))
}
func getEnv(key, fallback string) string {
    if v := os.Getenv(key); v != "" { return v }
    return fallback
}
func intEnv(key string, fallback int) int {
    if v := os.Getenv(key); v != "" {
        if n, err := strconv.Atoi(v); err == nil { return n }
    }
    return fallback
}
func floatEnv(key string, fallback float64) float64 {
    if v := os.Getenv(key); v != "" {
        if f, err := strconv.ParseFloat(v, 64); err == nil { return f }
    }
    return fallback
}
```

**Worker startup sequence in `cmd/worker/main.go`:**

```go
_ = godotenv.Load()   // loads .env — VAULT_TOKEN is now present after vault-init writes it

cfg := config.LoadStructural()
if err := cfg.LoadSecrets(context.Background()); err != nil {
    log.Fatalf("failed to load secrets from Vault: %v", err)
}
// cfg now has KlaviyoClientID, KlaviyoClientSecret, MySQLPassword populated

if err := runMigrations(db); err != nil {
    log.Fatalf("migrations failed: %v", err)
}
```

---

## `internal/auth/oauth.go`

OAuth tokens are stored in Vault at `secret/klaviyo-sync/tokens` — no file on disk.

```go
package auth

import (
    "context"
    "errors"
    "fmt"
    "net/http"
    "net/url"
    "strconv"
    "strings"
    "time"

    vault "github.com/hashicorp/vault/api"
)

const vaultTokenPath = "klaviyo-sync/tokens"

type TokenSet struct {
    AccessToken  string
    RefreshToken string
    ExpiresAt    int64 // Unix timestamp
}

var ErrRefreshTokenExpired = errors.New(
    "refresh token expired or revoked (90-day inactivity); re-run: docker compose run --rm worker /setup-oauth")

// LoadTokens reads OAuth tokens from Vault. Returns nil if not yet set up.
func LoadTokens(ctx context.Context, vc *vault.Client) (*TokenSet, error) {
    secret, err := vc.KVv2("secret").Get(ctx, vaultTokenPath)
    if err != nil {
        // Vault returns 404 as an error when the key doesn't exist yet
        if isNotFound(err) { return nil, nil }
        return nil, fmt.Errorf("vault read tokens: %w", err)
    }
    return &TokenSet{
        AccessToken:  secret.Data["access_token"].(string),
        RefreshToken: secret.Data["refresh_token"].(string),
        ExpiresAt:    toInt64(secret.Data["expires_at"]),
    }, nil
}

// SaveTokens writes OAuth tokens to Vault.
func SaveTokens(ctx context.Context, vc *vault.Client, ts *TokenSet) error {
    _, err := vc.KVv2("secret").Put(ctx, vaultTokenPath, map[string]interface{}{
        "access_token":  ts.AccessToken,
        "refresh_token": ts.RefreshToken,
        "expires_at":    strconv.FormatInt(ts.ExpiresAt, 10),
    })
    return err
}

// ExchangeCodeForTokens exchanges an OAuth code for tokens and saves them to Vault.
func ExchangeCodeForTokens(ctx context.Context, vc *vault.Client,
    tokenURL, clientID, clientSecret, redirectURI, code string) (*TokenSet, error) {
    ts, err := postTokenRequest(ctx, tokenURL, url.Values{
        "grant_type":   {"authorization_code"},
        "code":         {code},
        "redirect_uri": {redirectURI},
        "client_id":    {clientID},
        "client_secret": {clientSecret},
    })
    if err != nil { return nil, err }
    return ts, SaveTokens(ctx, vc, ts)
}

// GetValidAccessToken returns a valid access token, refreshing via Vault if within 60s of expiry.
func GetValidAccessToken(ctx context.Context, vc *vault.Client,
    tokenURL, clientID, clientSecret string) (string, error) {
    ts, err := LoadTokens(ctx, vc)
    if err != nil { return "", err }
    if ts == nil {
        return "", errors.New("no oauth tokens in Vault; run setup-oauth first")
    }
    if time.Now().Unix() >= ts.ExpiresAt-60 {
        ts, err = refreshToken(ctx, vc, tokenURL, clientID, clientSecret, ts.RefreshToken)
        if err != nil { return "", err }
    }
    return ts.AccessToken, nil
}

func refreshToken(ctx context.Context, vc *vault.Client,
    tokenURL, clientID, clientSecret, refreshToken string) (*TokenSet, error) {
    ts, err := postTokenRequest(ctx, tokenURL, url.Values{
        "grant_type":    {"refresh_token"},
        "refresh_token": {refreshToken},
        "client_id":     {clientID},
        "client_secret": {clientSecret},
    })
    if err != nil { return nil, err }
    if ts.RefreshToken == "" { ts.RefreshToken = refreshToken }
    return ts, SaveTokens(ctx, vc, ts)
}

func postTokenRequest(ctx context.Context, tokenURL string, values url.Values) (*TokenSet, error) {
    req, _ := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL,
        strings.NewReader(values.Encode()))
    req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

    resp, err := http.DefaultClient.Do(req)
    if err != nil { return nil, err }
    defer resp.Body.Close()

    if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
        return nil, ErrRefreshTokenExpired
    }
    if resp.StatusCode != http.StatusOK {
        return nil, fmt.Errorf("token request failed: %s", resp.Status)
    }

    var body struct {
        AccessToken  string `json:"access_token"`
        RefreshToken string `json:"refresh_token"`
        ExpiresIn    int    `json:"expires_in"` // use response value, not hardcoded
    }
    if err := json.NewDecoder(resp.Body).Decode(&body); err != nil { return nil, err }

    return &TokenSet{
        AccessToken:  body.AccessToken,
        RefreshToken: body.RefreshToken,
        ExpiresAt:    time.Now().Unix() + int64(body.ExpiresIn),
    }, nil
}

func isNotFound(err error) bool {
    return err != nil && strings.Contains(err.Error(), "secret not found")
}
func toInt64(v interface{}) int64 {
    switch val := v.(type) {
    case string:
        n, _ := strconv.ParseInt(val, 10, 64)
        return n
    case json.Number:
        n, _ := val.Int64()
        return n
    }
    return 0
}
```

---

## `cmd/setup-oauth/main.go`

```go
package main

import (
    "bufio"
    "context"
    "fmt"
    "net/url"
    "os"
    "strings"

    "github.com/joho/godotenv"
    "klaviyo-temporal-sync/internal/auth"
    "klaviyo-temporal-sync/internal/config"
)

func main() {
    _ = godotenv.Load()
    cfg := config.Load()

    params := url.Values{
        "response_type": {"code"},
        "client_id":     {cfg.KlaviyoClientID},
        "redirect_uri":  {cfg.KlaviyoRedirectURI},
        "scope":         {"profiles:read"},
    }
    authURL := cfg.KlaviyoOAuthAuthURL + "?" + params.Encode()

    fmt.Println("\n" + strings.Repeat("═", 54))
    fmt.Println("  Klaviyo OAuth Setup")
    fmt.Println(strings.Repeat("═", 54))
    fmt.Println("\n1. Open this URL in your browser:\n")
    fmt.Println("  ", authURL)
    fmt.Println("\n2. Authorize the app. You will be redirected to:")
    fmt.Println("   http://localhost:3000/oauth/callback?code=XXXXXX\n")
    fmt.Println("3. Copy the value of the 'code' parameter.\n")
    fmt.Print("Enter authorization code: ")

    scanner := bufio.NewScanner(os.Stdin)
    scanner.Scan()
    code := strings.TrimSpace(scanner.Text())

    // Simple adapter so ExchangeCodeForTokens can accept config fields
    cache, err := auth.ExchangeCodeForTokens(context.Background(), &cfgAdapter{cfg}, code)
    if err != nil {
        fmt.Fprintf(os.Stderr, "Error: %v\n", err)
        os.Exit(1)
    }
    _ = cache
    fmt.Println("\nTokens saved to .token-cache.json. You can now start the worker.\n")
}
```

---

## `internal/activities/klaviyo.go`

### Rate limiter and HTTP client

```go
package activities

import (
    "context"
    "encoding/json"
    "fmt"
    "net/http"
    "net/url"
    "time"

    "go.temporal.io/sdk/activity"
    "go.temporal.io/sdk/temporal"
    "golang.org/x/time/rate"
    "klaviyo-temporal-sync/internal/auth"
    "klaviyo-temporal-sync/internal/config"
)

// Module-level rate limiter: 75 × 0.8 = 60 req/s, burst of 60
// Shared across all concurrent activity goroutines in the worker process.
var klaviyoLimiter *rate.Limiter

func InitRateLimiter(cfg *config.Config) {
    effective := rate.Limit(cfg.KlaviyoRateLimit * cfg.KlaviyoRateBuffer)
    klaviyoLimiter = rate.NewLimiter(effective, int(effective))
}
```

### Types

```go
type KlaviyoProfileAttrs struct {
    Email       *string                `json:"email"`
    PhoneNumber *string                `json:"phone_number"`
    FirstName   *string                `json:"first_name"`
    LastName    *string                `json:"last_name"`
    ExternalID  *string                `json:"external_id"`
    Location    map[string]interface{} `json:"location"`
    Properties  map[string]interface{} `json:"properties"`
    Created     *string                `json:"created"`
    Updated     *string                `json:"updated"`
}

type KlaviyoProfile struct {
    ID         string              `json:"id"`
    Attributes KlaviyoProfileAttrs `json:"attributes"`
}

type FetchPageResult struct {
    Profiles   []KlaviyoProfile `json:"profiles"`
    NextCursor string           `json:"next_cursor"` // empty string = last page
}
```

### Activities

```go
const (
    klaviyoRevision = "2024-10-15"
    profileFields   = "email,phone_number,first_name,last_name,external_id,location,properties,created,updated"
)

// GetOAuthToken activity — called once per workflow run.
func GetOAuthToken(ctx context.Context) (string, error) {
    activity.RecordHeartbeat(ctx, "fetching oauth token")
    cfg := config.Load()
    token, err := auth.GetValidAccessToken(ctx, cfg.KlaviyoOAuthTokenURL, cfg.KlaviyoClientID, cfg.KlaviyoClientSecret)
    if err != nil {
        if err == auth.ErrRefreshTokenExpired {
            return "", temporal.NewNonRetryableApplicationError(err.Error(), "RefreshTokenExpired", nil)
        }
        return "", err
    }
    return token, nil
}

// FetchProfilePage activity — fetches one page; cursor="" means first page.
// sinceTimestamp is an ISO 8601 string (e.g. "2024-01-01T00:00:00Z"); "" means full sync.
func FetchProfilePage(ctx context.Context, accessToken, cursor, sinceTimestamp string) (FetchPageResult, error) {
    activity.RecordHeartbeat(ctx, fmt.Sprintf("fetching page cursor=%q since=%q", cursor, sinceTimestamp))

    // Respect rate limit — blocks until a token is available
    if err := klaviyoLimiter.Wait(ctx); err != nil {
        return FetchPageResult{}, err
    }

    cfg := config.Load()
    params := url.Values{
        "page[size]":      {fmt.Sprintf("%d", cfg.KlaviyoPageSize)},
        "fields[profile]": {profileFields},
    }
    if cursor != "" {
        params.Set("page[cursor]", cursor)
    }
    if sinceTimestamp != "" {
        // Klaviyo filter syntax: greater-than(updated,<ISO8601>)
        params.Set("filter", fmt.Sprintf("greater-than(updated,%s)", sinceTimestamp))
    }

    reqURL := cfg.KlaviyoBaseURL + "/profiles?" + params.Encode()
    var result FetchPageResult

    // Retry on 429 / 5xx with exponential backoff (max 10 attempts)
    err := withRetry(ctx, 10, func() error {
        req, _ := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
        req.Header.Set("Authorization", "Bearer "+accessToken)
        req.Header.Set("revision", klaviyoRevision)

        resp, err := http.DefaultClient.Do(req)
        if err != nil { return err }
        defer resp.Body.Close()

        if resp.StatusCode == http.StatusUnauthorized {
            return temporal.NewNonRetryableApplicationError("Klaviyo 401", "InvalidGrant", nil)
        }
        if resp.StatusCode == http.StatusTooManyRequests {
            wait := retryAfter(resp, 5*time.Second)
            time.Sleep(wait)
            return fmt.Errorf("rate limited, retrying")
        }
        if resp.StatusCode >= 500 {
            return fmt.Errorf("server error %d", resp.StatusCode)
        }
        if resp.StatusCode != http.StatusOK {
            return temporal.NewNonRetryableApplicationError(
                fmt.Sprintf("unexpected status %d", resp.StatusCode), "BadRequest", nil)
        }

        var body struct {
            Data  []KlaviyoProfile `json:"data"`
            Links struct { Next *string `json:"next"` } `json:"links"`
        }
        if err := json.NewDecoder(resp.Body).Decode(&body); err != nil { return err }

        result.Profiles = body.Data
        if body.Links.Next != nil {
            result.NextCursor = extractCursor(*body.Links.Next)
        }
        return nil
    })

    return result, err
}

func extractCursor(nextURL string) string {
    u, err := url.Parse(nextURL)
    if err != nil { return "" }
    return u.Query().Get("page[cursor]")
}

func retryAfter(resp *http.Response, fallback time.Duration) time.Duration {
    if v := resp.Header.Get("Retry-After"); v != "" {
        if n, err := time.ParseDuration(v + "s"); err == nil { return n }
    }
    return fallback
}

func withRetry(ctx context.Context, maxAttempts int, fn func() error) error {
    var err error
    backoff := time.Second
    for i := 0; i < maxAttempts; i++ {
        err = fn()
        if err == nil { return nil }
        // Don't retry non-retryable Temporal errors
        if _, ok := err.(*temporal.ApplicationError); ok { return err }
        select {
        case <-ctx.Done(): return ctx.Err()
        case <-time.After(backoff):
        }
        if backoff < 30*time.Second { backoff *= 2 }
    }
    return err
}
```

---

## `internal/activities/mysql.go`

```go
package activities

import (
    "context"
    "database/sql"
    "encoding/json"
    "fmt"
    "strings"
    "time"

    _ "github.com/go-sql-driver/mysql"
    "go.temporal.io/sdk/activity"
    "klaviyo-temporal-sync/internal/config"
)

var db *sql.DB

func InitMySQL(cfg *config.Config) error {
    dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&charset=utf8mb4&loc=UTC",
        cfg.MySQLUser, cfg.MySQLPassword, cfg.MySQLHost, cfg.MySQLPort, cfg.MySQLDatabase)
    var err error
    db, err = sql.Open("mysql", dsn)
    if err != nil { return err }
    db.SetMaxOpenConns(cfg.MySQLPoolSize)
    db.SetMaxIdleConns(cfg.MySQLPoolSize)
    db.SetConnMaxLifetime(5 * time.Minute)
    if err := db.Ping(); err != nil { return err }
    return runMigrations()
}

// runMigrations applies all SQL files in order. Safe to call on every startup —
// all statements use CREATE TABLE IF NOT EXISTS (idempotent).
func runMigrations() error {
    migrations := []string{
        "migrations/001_create_profiles.sql",
        "migrations/002_create_sync_runs.sql",
    }
    for _, path := range migrations {
        sql, err := os.ReadFile(path)
        if err != nil { return fmt.Errorf("read %s: %w", path, err) }
        if _, err := db.Exec(string(sql)); err != nil {
            return fmt.Errorf("apply %s: %w", path, err)
        }
        log.Printf("migration applied: %s", path)
    }
    return nil
}

// GetLastSyncTime returns the started_at of the last successfully completed sync run,
// formatted as ISO 8601 (Klaviyo filter format). Returns "" on first run.
func GetLastSyncTime(ctx context.Context) (string, error) {
    activity.RecordHeartbeat(ctx, "reading last sync time")
    var t time.Time
    err := db.QueryRowContext(ctx,
        `SELECT started_at FROM sync_runs WHERE completed_at IS NOT NULL ORDER BY id DESC LIMIT 1`,
    ).Scan(&t)
    if err == sql.ErrNoRows { return "", nil }
    if err != nil { return "", err }
    // Subtract 5-minute lookback buffer to avoid missing profiles updated
    // between the previous run's start time and when they were actually fetched.
    return t.Add(-5 * time.Minute).UTC().Format(time.RFC3339), nil
}

// RecordSyncStart inserts a new sync_runs row and returns its ID.
func RecordSyncStart(ctx context.Context, startedAt time.Time) (int64, error) {
    res, err := db.ExecContext(ctx,
        `INSERT INTO sync_runs (started_at) VALUES (?)`, startedAt.UTC())
    if err != nil { return 0, err }
    return res.LastInsertId()
}

// RecordSyncComplete marks a sync run as successfully completed.
func RecordSyncComplete(ctx context.Context, runID, totalProfiles, totalUpserted int64) error {
    _, err := db.ExecContext(ctx,
        `UPDATE sync_runs SET completed_at=?, total_profiles=?, total_upserted=? WHERE id=?`,
        time.Now().UTC(), totalProfiles, totalUpserted, runID)
    return err
}

// UpsertProfilesBatch activity — multi-row INSERT ... ON DUPLICATE KEY UPDATE.
func UpsertProfilesBatch(ctx context.Context, profiles []KlaviyoProfile) (int64, error) {
    if len(profiles) == 0 { return 0, nil }
    activity.RecordHeartbeat(ctx, fmt.Sprintf("upserting %d profiles", len(profiles)))

    cfg := config.Load()
    now := time.Now().UTC()
    var totalAffected int64

    for i := 0; i < len(profiles); i += cfg.MySQLBatchSize {
        batch := profiles[i:min(i+cfg.MySQLBatchSize, len(profiles))]

        placeholders := make([]string, len(batch))
        args := make([]interface{}, 0, len(batch)*11)

        for j, p := range batch {
            placeholders[j] = "(?,?,?,?,?,?,?,?,?,?,?)"
            a := p.Attributes
            args = append(args,
                p.ID,
                a.Email, a.PhoneNumber, a.FirstName, a.LastName, a.ExternalID,
                jsonOrNil(a.Location), jsonOrNil(a.Properties),
                a.Created, a.Updated, now,
            )
        }

        query := fmt.Sprintf(`
            INSERT INTO profiles
              (id,email,phone_number,first_name,last_name,external_id,
               location,properties,created,updated,synced_at)
            VALUES %s
            ON DUPLICATE KEY UPDATE
              email=VALUES(email), phone_number=VALUES(phone_number),
              first_name=VALUES(first_name), last_name=VALUES(last_name),
              external_id=VALUES(external_id), location=VALUES(location),
              properties=VALUES(properties), created=VALUES(created),
              updated=VALUES(updated), synced_at=VALUES(synced_at)`,
            strings.Join(placeholders, ","))

        res, err := db.ExecContext(ctx, query, args...)
        if err != nil { return totalAffected, err }
        n, _ := res.RowsAffected()
        totalAffected += n
        activity.RecordHeartbeat(ctx, fmt.Sprintf("upserted sub-batch offset=%d", i))
    }
    return totalAffected, nil
}

func jsonOrNil(v interface{}) interface{} {
    if v == nil { return nil }
    b, err := json.Marshal(v)
    if err != nil { return nil }
    return string(b)
}
```

---

## `internal/workflows/klaviyo_sync.go`

```go
package workflows

import (
    "time"

    "go.temporal.io/sdk/temporal"
    "go.temporal.io/sdk/workflow"
    "klaviyo-temporal-sync/internal/activities"
    "klaviyo-temporal-sync/internal/config"
)

type SyncParams struct {
    ConcurrentFetches int
}

type SyncResult struct {
    TotalProfiles int64
    TotalUpserted int64
}

var klaviyoRetry = &temporal.RetryPolicy{
    MaximumAttempts:        10,
    InitialInterval:        time.Second,
    MaximumInterval:        30 * time.Second,
    BackoffCoefficient:     2.0,
    NonRetryableErrorTypes: []string{"InvalidGrant", "RefreshTokenExpired", "BadRequest"},
}

var mysqlRetry = &temporal.RetryPolicy{
    MaximumAttempts:    5,
    InitialInterval:    2 * time.Second,
    MaximumInterval:    time.Minute,
    BackoffCoefficient: 2.0,
}

func KlaviyoSyncWorkflow(ctx workflow.Context, params SyncParams) (SyncResult, error) {
    cfg := config.Load()
    concurrency := params.ConcurrentFetches
    if concurrency == 0 { concurrency = cfg.KlaviyoConcurrentFetch }

    klaviyoCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
        StartToCloseTimeout: 2 * time.Minute,
        RetryPolicy:         klaviyoRetry,
    })
    mysqlCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
        StartToCloseTimeout: 5 * time.Minute,
        RetryPolicy:         mysqlRetry,
    })

    // Step 1: get OAuth token once for the entire workflow run
    var accessToken string
    if err := workflow.ExecuteActivity(klaviyoCtx, activities.GetOAuthToken).Get(ctx, &accessToken); err != nil {
        return SyncResult{}, err
    }

    // Step 2: read last successful sync time (delta watermark)
    // Returns "" on first run → full sync. On subsequent runs → ISO 8601 timestamp.
    var sinceTimestamp string
    if err := workflow.ExecuteActivity(mysqlCtx, activities.GetLastSyncTime).Get(ctx, &sinceTimestamp); err != nil {
        return SyncResult{}, err
    }

    // Step 3: record this run's start time in sync_runs (completed_at stays NULL until done)
    startedAt := workflow.Now(ctx)  // deterministic time from Temporal
    var syncRunID int64
    if err := workflow.ExecuteActivity(mysqlCtx, activities.RecordSyncStart, startedAt).Get(ctx, &syncRunID); err != nil {
        return SyncResult{}, err
    }

    if sinceTimestamp == "" {
        workflow.GetLogger(ctx).Info("Full sync (first run)")
    } else {
        workflow.GetLogger(ctx).Info("Delta sync", "since", sinceTimestamp)
    }

    // Step 4: pipelined wave loop
    cursorQueue := []string{""}  // "" = first page
    var result SyncResult

    for len(cursorQueue) > 0 {
        wave := cursorQueue
        if len(wave) > concurrency { wave = wave[:concurrency] }
        cursorQueue = cursorQueue[len(wave):]

        // Fan out: fetch pages in parallel, passing sinceTimestamp filter to all
        fetchFutures := make([]workflow.Future, len(wave))
        for i, cursor := range wave {
            fetchFutures[i] = workflow.ExecuteActivity(
                klaviyoCtx, activities.FetchProfilePage, accessToken, cursor, sinceTimestamp)
        }

        var allProfiles []activities.KlaviyoProfile
        for _, f := range fetchFutures {
            var pageResult activities.FetchPageResult
            if err := f.Get(ctx, &pageResult); err != nil { return result, err }
            allProfiles = append(allProfiles, pageResult.Profiles...)
            if pageResult.NextCursor != "" {
                cursorQueue = append(cursorQueue, pageResult.NextCursor)
            }
        }
        result.TotalProfiles += int64(len(allProfiles))

        // Fan out: upsert in parallel batches
        batchSize := cfg.MySQLBatchSize
        var upsertFutures []workflow.Future
        for i := 0; i < len(allProfiles); i += batchSize {
            batch := allProfiles[i:min(i+batchSize, len(allProfiles))]
            upsertFutures = append(upsertFutures,
                workflow.ExecuteActivity(mysqlCtx, activities.UpsertProfilesBatch, batch))
        }
        for _, f := range upsertFutures {
            var n int64
            if err := f.Get(ctx, &n); err != nil { return result, err }
            result.TotalUpserted += n
        }
    }

    // Step 5: mark sync run as complete — sets the watermark for the next run
    if err := workflow.ExecuteActivity(mysqlCtx, activities.RecordSyncComplete,
        syncRunID, result.TotalProfiles, result.TotalUpserted).Get(ctx, nil); err != nil {
        return result, err
    }

    return result, nil
}
```

---

## `cmd/worker/main.go`

```go
package main

import (
    "log"

    "github.com/joho/godotenv"
    "go.temporal.io/sdk/client"
    "go.temporal.io/sdk/worker"
    "klaviyo-temporal-sync/internal/activities"
    "klaviyo-temporal-sync/internal/config"
    "klaviyo-temporal-sync/internal/workflows"
)

func main() {
    _ = godotenv.Load()
    cfg := config.Load()

    activities.InitRateLimiter(cfg)
    if err := activities.InitMySQL(cfg); err != nil {
        log.Fatalf("MySQL init failed: %v", err)
    }

    c, err := client.Dial(client.Options{
        HostPort:  cfg.TemporalAddress,
        Namespace: cfg.TemporalNamespace,
    })
    if err != nil { log.Fatalf("Temporal client failed: %v", err) }
    defer c.Close()

    w := worker.New(c, cfg.TemporalTaskQueue, worker.Options{
        MaxConcurrentActivityExecutionSize:  20,
        MaxConcurrentWorkflowTaskExecutionSize: 10,
    })
    w.RegisterWorkflow(workflows.KlaviyoSyncWorkflow)
    w.RegisterActivity(activities.GetOAuthToken)
    w.RegisterActivity(activities.FetchProfilePage)
    w.RegisterActivity(activities.UpsertProfilesBatch)
    w.RegisterActivity(activities.GetLastSyncTime)
    w.RegisterActivity(activities.RecordSyncStart)
    w.RegisterActivity(activities.RecordSyncComplete)

    log.Printf("Worker started on task queue: %s", cfg.TemporalTaskQueue)
    if err := w.Run(worker.InterruptCh()); err != nil {
        log.Fatalf("Worker failed: %v", err)
    }
}
```

## `cmd/client/main.go`

```go
package main

import (
    "context"
    "fmt"
    "log"
    "time"

    "github.com/joho/godotenv"
    "go.temporal.io/sdk/client"
    "klaviyo-temporal-sync/internal/config"
    "klaviyo-temporal-sync/internal/workflows"
)

func main() {
    _ = godotenv.Load()
    cfg := config.Load()

    c, err := client.Dial(client.Options{
        HostPort:  cfg.TemporalAddress,
        Namespace: cfg.TemporalNamespace,
    })
    if err != nil { log.Fatalf("Temporal client failed: %v", err) }
    defer c.Close()

    workflowID := fmt.Sprintf("klaviyo-sync-%d", time.Now().Unix())
    run, err := c.ExecuteWorkflow(context.Background(),
        client.StartWorkflowOptions{
            ID:        workflowID,
            TaskQueue: cfg.TemporalTaskQueue,
        },
        workflows.KlaviyoSyncWorkflow,
        workflows.SyncParams{ConcurrentFetches: cfg.KlaviyoConcurrentFetch},
    )
    if err != nil { log.Fatalf("Start workflow failed: %v", err) }

    log.Printf("Workflow started: %s", workflowID)
    var result workflows.SyncResult
    if err := run.Get(context.Background(), &result); err != nil {
        log.Fatalf("Workflow failed: %v", err)
    }
    log.Printf("Sync complete: %+v", result)
}
```

---

## `migrations/001_create_profiles.sql`

```sql
CREATE TABLE IF NOT EXISTS profiles (
  id            VARCHAR(26)  NOT NULL,
  email         VARCHAR(255) DEFAULT NULL,
  phone_number  VARCHAR(50)  DEFAULT NULL,
  first_name    VARCHAR(255) DEFAULT NULL,
  last_name     VARCHAR(255) DEFAULT NULL,
  external_id   VARCHAR(255) DEFAULT NULL,
  location      JSON         DEFAULT NULL,
  properties    JSON         DEFAULT NULL,
  created       DATETIME(3)  DEFAULT NULL,
  updated       DATETIME(3)  DEFAULT NULL,
  synced_at     DATETIME(3)  NOT NULL,
  PRIMARY KEY (id),
  INDEX idx_email       (email),
  INDEX idx_external_id (external_id),
  INDEX idx_synced_at   (synced_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

## `migrations/002_create_sync_runs.sql`

```sql
CREATE TABLE IF NOT EXISTS sync_runs (
  id             BIGINT      NOT NULL AUTO_INCREMENT,
  started_at     DATETIME(3) NOT NULL,       -- workflow start time (used as delta watermark)
  completed_at   DATETIME(3) DEFAULT NULL,   -- NULL = in-progress or failed
  total_profiles BIGINT      DEFAULT NULL,
  total_upserted BIGINT      DEFAULT NULL,
  PRIMARY KEY (id),
  INDEX idx_completed (completed_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

---

## `Dockerfile`

```dockerfile
# Stage 1: build static binary
FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /worker     ./cmd/worker
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /client     ./cmd/client
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /setup-oauth ./cmd/setup-oauth

# Stage 2: minimal runtime (~15MB)
FROM scratch
COPY --from=builder /worker       /worker
COPY --from=builder /client       /client
COPY --from=builder /setup-oauth  /setup-oauth
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY migrations/ /migrations/

CMD ["/worker"]
```

> `FROM scratch` — zero OS overhead. The static Go binary is the entire image.

---

## `docker-compose.yml`

```yaml
services:
  temporal:
    image: temporalio/auto-setup:latest
    ports:
      - "7233:7233"
      - "8233:8233"   # Web UI
    environment:
      - DB=sqlite     # dev; switch to postgres for production

  mysql:
    image: mysql:8.0
    environment:
      MYSQL_ROOT_PASSWORD: ${MYSQL_PASSWORD}   # no default — fails loudly if .env missing
      MYSQL_DATABASE: ${MYSQL_DATABASE:-klaviyo_data}
      MYSQL_USER: ${MYSQL_USER:-klaviyo_sync}
      MYSQL_PASSWORD: ${MYSQL_PASSWORD}        # no default
    ports:
      - "3306:3306"
    volumes:
      - mysql_data:/var/lib/mysql
      # No docker-entrypoint-initdb.d — migrations run at worker startup instead

  worker:
    build: .
    command: /worker
    depends_on: [temporal, mysql]
    env_file: .env
    volumes:
      - ./.token-cache.json:/token-cache.json

volumes:
  mysql_data:
```

---

## `.env.example`

Committed to git. Every non-sensitive tuning value is here — all overridable. No credentials, no database connection details.

```dotenv
# ── Vault ─────────────────────────────────────────────────────────────────
VAULT_ADDR=http://vault:8200
# VAULT_TOKEN and VAULT_UNSEAL_KEY are appended below automatically by vault-init.
# Root token is NOT here — printed once to console on first run, store offline.

# ── Klaviyo API endpoints (rarely need changing) ──────────────────────────
KLAVIYO_BASE_URL=https://a.klaviyo.com/api
KLAVIYO_OAUTH_TOKEN_URL=https://a.klaviyo.com/oauth/token
KLAVIYO_OAUTH_AUTH_URL=https://a.klaviyo.com/oauth/authorize
KLAVIYO_REDIRECT_URI=http://localhost:3000/oauth/callback

# ── Klaviyo throughput tuning ─────────────────────────────────────────────
KLAVIYO_PAGE_SIZE=100           # max profiles per API page (Klaviyo limit: 100)
KLAVIYO_CONCURRENT_FETCHES=5   # pages fetched in parallel per wave
KLAVIYO_RATE_LIMIT=75           # Klaviyo API rate limit (req/s)
KLAVIYO_RATE_BUFFER=0.8         # fraction of rate limit to use (0.8 = 60 req/s effective)

# ── MySQL pool tuning (host/port/user/database/password are in Vault) ────
MYSQL_POOL_SIZE=10
MYSQL_BATCH_SIZE=100

# ── MySQL Docker container bootstrap (used ONLY by the MySQL container) ──
# The worker ignores these — it reads all connection details from Vault.
# Remove this section if using an external MySQL (no mysql service in compose).
MYSQL_INIT_ROOT_PASSWORD=choose_a_root_password
MYSQL_INIT_DATABASE=klaviyo_data
MYSQL_INIT_USER=klaviyo_sync
MYSQL_INIT_PASSWORD=choose_a_user_password
MYSQL_EXPOSE_PORT=3306          # host port MySQL is reachable on (LAN only)

# ── Temporal ──────────────────────────────────────────────────────────────
TEMPORAL_ADDRESS=temporal:7233
TEMPORAL_NAMESPACE=default
TEMPORAL_TASK_QUEUE=klaviyo-sync
TEMPORAL_UI_PORT=8233

# ── Vault port (only needed if updating secrets from a remote machine) ────
VAULT_EXPOSE_PORT=8200
```

After `docker compose up`, vault-init appends to `.env`:

```dotenv
# Auto-generated by vault-init — do not commit
VAULT_TOKEN=s.xxxxxxxxxxxxxxxxxxxx
VAULT_UNSEAL_KEY=xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
```

## `.gitignore`

```gitignore
# Local config with auto-appended Vault tokens — never commit
.env

# Bind mount data directories — live on host, never commit
vault/data/
mysql/data/

# Build output
/worker
/client
/setup-oauth

# Go
vendor/
```

## `.dockerignore`

```dockerignore
.env
vault/data/
mysql/data/
.git/
*.md
```

## Sharing Code Safely with External Clients

The code never contains secrets — all sensitive values live exclusively in `.env` (git-ignored) and `.token-cache.json` (git-ignored). Before sharing:

**Rule: sensitive value = no default in code**

In `config.go`, passwords and secrets use bare `os.Getenv` with no fallback:
```go
KlaviyoClientID:     os.Getenv("KLAVIYO_CLIENT_ID"),   // no fallback — fails loudly if missing
KlaviyoClientSecret: os.Getenv("KLAVIYO_CLIENT_SECRET"),
MySQLPassword:       os.Getenv("MYSQL_PASSWORD"),
```

Non-sensitive structural values (ports, queue names, database name) may have safe defaults:
```go
MySQLHost:     getEnv("MYSQL_HOST", "mysql"),          // safe: internal Docker network alias
TemporalTaskQueue: getEnv("TEMPORAL_TASK_QUEUE", "klaviyo-sync"),
```

**Pre-sharing checklist**

```bash
# 1. Verify .env is git-ignored and never committed
git status          # .env must NOT appear
git log --all --full-history -- .env          # must return nothing
git log --all --full-history -- .token-cache.json  # must return nothing

# 2. Scan the entire repo for accidental secrets
grep -r "client_secret\|password\|access_token" --include="*.go" .
# Should return zero matches with real values — only os.Getenv() calls

# 3. Verify .env.example has only placeholders
cat .env.example    # all values must be generic strings, not real credentials

# 4. Double-check docker-compose.yml has no hardcoded secrets
grep -E "PASSWORD|SECRET|TOKEN" docker-compose.yml
# All matches must use ${VAR} syntax, never literal values
```

**What the client receives**
- All source code (`.go` files, `Dockerfile`, `docker-compose.yml`, migrations, `vault/config/vault.hcl`)
- `.env.example` — non-sensitive config only (no credentials whatsoever)
- Instructions to initialise Vault and write their own credentials into it
- They never see your Klaviyo credentials, MySQL password, or OAuth tokens — those exist only inside Vault on their server

---

## How to Run (host only needs Docker)

```bash
# 1. Copy env template — tuning config only, no secrets
cp .env.example .env

# 2. Start services
#    vault-init: init Vault → create worker policy + token
#    → append VAULT_TOKEN + VAULT_UNSEAL_KEY to .env
#    → print root token ONCE to console
docker compose up -d
# >>> COPY ROOT TOKEN FROM CONSOLE — store in your password manager <<<

# 3. Write ALL credentials from YOUR machine using root token
VAULT_ADDR=http://<server-ip>:8200 VAULT_TOKEN=<root-token> \
  vault kv put secret/klaviyo-sync/credentials \
    klaviyo_client_id=xxx klaviyo_client_secret=xxx \
    mysql_host=10.0.0.5 mysql_port=3306 \
    mysql_user=klaviyo_sync mysql_database=klaviyo_data mysql_password=xxx

# 4. OAuth setup — worker token writes tokens to Vault
docker compose run --rm worker /setup-oauth

# 5. First sync — migrations apply automatically
docker compose run --rm worker /client
# Output: Sync complete: {TotalProfiles:1000000 TotalUpserted:1000000}

# 6. Monitor at http://localhost:8233

# 7. Subsequent syncs — delta only
docker compose run --rm worker /client
# Output: Sync complete: {TotalProfiles:42 TotalUpserted:42}

# After reboot — vault-init auto-unseals, just restart
docker compose up -d && docker compose run --rm worker /client
```

---

## Throughput Estimate

| Config | Value |
|--------|-------|
| `KLAVIYO_PAGE_SIZE` | 100 profiles/page |
| `KLAVIYO_CONCURRENT_FETCHES` | 5 pages/wave |
| Effective rate limit | 60 req/s (75 × 0.8) |
| Profiles per wave | 500 |
| Klaviyo RTT | ~200ms |
| Effective throughput | ~2,500 profiles/sec |
| 1M profiles | ~7 minutes |
| Docker image size | ~15MB (static binary from scratch) |

---

## Secrets Management — HashiCorp Vault (file storage)

Vault stores all application secrets (Klaviyo credentials, MySQL password) encrypted on disk. The worker fetches them at startup over the local Docker network — no internet required. Updates are made by writing to Vault locally.

### `vault/config/vault.hcl`

```hcl
storage "file" {
  path = "/vault/data"    # mounted as a Docker volume — persists across restarts
}

listener "tcp" {
  address     = "0.0.0.0:8200"
  tls_disable = true      # plain HTTP inside Docker network; fine for local/LAN
}

ui = false
```

`file` vs `raft`: file storage writes encrypted secrets directly to disk with no consensus overhead. Simpler config, identical behaviour for single-node. Not suitable for multi-node HA (use Raft for that), but correct for this deployment.

### `vault/scripts/init.sh`

On first run: initialises Vault, creates worker policy, creates restricted worker token, writes worker token + unseal key to `.env_secret`, prints root token **once** to console (you copy it, it is never stored on the server). On restarts: reads unseal key from `.env_secret` to auto-unseal.

```sh
#!/bin/sh
set -e

ENV_FILE=/app/.env       # single file — vault-init appends to it
VAULT_ADDR=http://vault:8200

echo "Waiting for Vault..."
until curl -sf "$VAULT_ADDR/v1/sys/health" > /dev/null 2>&1; do sleep 2; done

INITIALIZED=$(curl -sf "$VAULT_ADDR/v1/sys/init" | grep -o '"initialized":true' | wc -l)

if [ "$INITIALIZED" = "0" ]; then
  echo "Initializing Vault for the first time..."

  INIT=$(curl -sf -X POST "$VAULT_ADDR/v1/sys/init" \
    -d '{"secret_shares":1,"secret_threshold":1}')

  UNSEAL_KEY=$(echo "$INIT" | grep -o '"keys_base64":\["[^"]*"' | grep -o '"[^"]*"$' | tr -d '"')
  ROOT_TOKEN=$(echo "$INIT" | grep -o '"root_token":"[^"]*"' | cut -d'"' -f4)

  # Unseal
  curl -sf -X PUT "$VAULT_ADDR/v1/sys/unseal" \
    -d "{\"key\":\"$UNSEAL_KEY\"}" > /dev/null

  # Enable KV v2 secrets engine
  curl -sf -X POST "$VAULT_ADDR/v1/sys/mounts/secret" \
    -H "X-Vault-Token: $ROOT_TOKEN" \
    -d '{"type":"kv","options":{"version":"2"}}' > /dev/null || true

  # Create worker policy (read credentials, read/write tokens, deny all else)
  POLICY='path "secret/data/klaviyo-sync/credentials" { capabilities = ["read"] }
path "secret/data/klaviyo-sync/tokens" { capabilities = ["read","create","update"] }
path "*" { capabilities = ["deny"] }'

  curl -sf -X PUT "$VAULT_ADDR/v1/sys/policies/acl/worker" \
    -H "X-Vault-Token: $ROOT_TOKEN" \
    -d "{\"policy\":\"$(echo "$POLICY" | sed 's/"/\\"/g' | tr '\n' ' ')\"}" > /dev/null

  # Create worker token — restricted policy, no expiry, orphan (not tied to root)
  WORKER_RESP=$(curl -sf -X POST "$VAULT_ADDR/v1/auth/token/create-orphan" \
    -H "X-Vault-Token: $ROOT_TOKEN" \
    -d '{"policies":["worker"],"no_default_policy":true,"renewable":false,"ttl":"0"}')
  WORKER_TOKEN=$(echo "$WORKER_RESP" | grep -o '"client_token":"[^"]*"' | cut -d'"' -f4)

  # Append worker token + unseal key to .env — root token is NOT stored here
  printf '\n# Auto-generated by vault-init — do not commit\n' >> "$ENV_FILE"
  printf 'VAULT_TOKEN=%s\n'      "$WORKER_TOKEN" >> "$ENV_FILE"
  printf 'VAULT_UNSEAL_KEY=%s\n' "$UNSEAL_KEY"   >> "$ENV_FILE"
  chmod 600 "$ENV_FILE"

  # Print root token ONCE — copy it now, store offline, it will not appear again
  echo ""
  echo "================================================================"
  echo "  ROOT TOKEN — copy this now and store it OFFLINE"
  echo "  It is NOT saved on this server. You need it to update secrets."
  echo ""
  echo "  $ROOT_TOKEN"
  echo "================================================================"
  echo ""
  echo "Vault initialized. Worker token appended to .env"
else
  echo "Vault already initialized. Unsealing..."
  UNSEAL_KEY=$(grep '^VAULT_UNSEAL_KEY=' "$ENV_FILE" | cut -d= -f2)
  curl -sf -X PUT "$VAULT_ADDR/v1/sys/unseal" \
    -d "{\"key\":\"$UNSEAL_KEY\"}" > /dev/null
  echo "Vault unsealed."
fi
```

### `docker-compose.yml` — full compose file

All ports and paths use env vars from `.env`. MySQL and Vault data use bind mounts — visible on host next to `.env`.

```yaml
services:
  temporal:
    image: temporalio/auto-setup:latest
    ports:
      - "${TEMPORAL_UI_PORT:-8233}:8233"
      - "7233:7233"
    environment:
      - DB=sqlite

  vault:
    image: hashicorp/vault:1.17
    cap_add: [IPC_LOCK]
    volumes:
      - ./vault/data:/vault/data       # bind mount — visible on host
      - ./vault/config:/vault/config
    ports:
      - "127.0.0.1:${VAULT_EXPOSE_PORT:-8200}:8200"   # LAN only
    command: vault server -config=/vault/config/vault.hcl

  vault-init:
    image: curlimages/curl:latest
    depends_on: [vault]
    volumes:
      - ./.env:/app/.env               # appends VAULT_TOKEN + VAULT_UNSEAL_KEY
      - ./vault/scripts:/scripts
    command: sh /scripts/init.sh
    restart: "no"

  mysql:
    image: mysql:8.0
    # NOTE: these env vars are for MySQL container bootstrap ONLY.
    # The worker reads all connection details from Vault, not from here.
    environment:
      MYSQL_ROOT_PASSWORD: ${MYSQL_INIT_ROOT_PASSWORD}   # only used at container init
      MYSQL_DATABASE: ${MYSQL_INIT_DATABASE:-klaviyo_data}
      MYSQL_USER: ${MYSQL_INIT_USER:-klaviyo_sync}
      MYSQL_PASSWORD: ${MYSQL_INIT_PASSWORD}             # only used at container init
    ports:
      - "127.0.0.1:${MYSQL_EXPOSE_PORT:-3306}:3306"      # LAN only
    volumes:
      - ./mysql/data:/var/lib/mysql    # bind mount — visible on host next to vault/data

  worker:
    build: .
    command: /worker
    depends_on: [vault-init, temporal, mysql]
    env_file: .env
    environment:
      VAULT_ADDR: http://vault:8200
```

**Note on MySQL bootstrap vs. Vault credentials:** `MYSQL_INIT_*` variables in `.env` are used only by the MySQL Docker container to create the initial user and database. The worker fetches `mysql_host`, `mysql_port`, `mysql_user`, `mysql_database`, and `mysql_password` from Vault — these can match or differ from the init values. If using an **external** MySQL (not in compose), remove the `mysql` service entirely and Vault holds all connection details.

### `internal/config/config.go` — fetch secrets from Vault

Replace `os.Getenv` calls for sensitive values with Vault KV lookups:

```go
import (
    "context"
    vault "github.com/hashicorp/vault/api"
)

func loadFromVault(cfg *Config) error {
    client, err := vault.NewClient(&vault.Config{
        Address: getEnv("VAULT_ADDR", "http://vault:8200"),
    })
    if err != nil { return err }
    client.SetToken(os.Getenv("VAULT_TOKEN"))

    secret, err := client.KVv2("secret").Get(context.Background(), "klaviyo-sync")
    if err != nil { return err }

    cfg.KlaviyoClientID     = secret.Data["klaviyo_client_id"].(string)
    cfg.KlaviyoClientSecret = secret.Data["klaviyo_client_secret"].(string)
    cfg.MySQLPassword       = secret.Data["mysql_password"].(string)
    return nil
}
```

Non-sensitive structural values (hosts, ports, queue names) still come from env vars — only secrets go through Vault.

### `go.mod` addition

```
github.com/hashicorp/vault/api  v1.14.0
```

### Two-token design

| Token | Stored | Capabilities | Used by |
|---|---|---|---|
| **Root token** | Your machine only — offline | Everything | You, when writing/updating credentials |
| **Worker token** | `.env_secret` on server | Read credentials + read/write tokens, deny all else | Worker at runtime |

The client has the worker token. They can read `credentials` (worker needs it) but cannot modify credentials, cannot list paths, cannot create tokens, cannot escalate.

### Vault secret paths

```
secret/klaviyo-sync/credentials   ← klaviyo_client_id, klaviyo_client_secret
                                     mysql_host, mysql_port, mysql_user,
                                     mysql_database, mysql_password
secret/klaviyo-sync/tokens        ← OAuth access token, refresh token, expires_at
                                     (written by setup-oauth and auto-refreshed by worker)
```

MySQL host, port, user, and database all go into Vault — the client sees none of the database connection details, only the Vault address.

### `vault/policies/worker.hcl`

```hcl
# Read credentials at startup
path "secret/data/klaviyo-sync/credentials" {
  capabilities = ["read"]
}

# Read and update OAuth tokens (worker refreshes these autonomously)
path "secret/data/klaviyo-sync/tokens" {
  capabilities = ["read", "create", "update"]
}

# Deny everything else — no listing, no admin, no token creation
path "*" {
  capabilities = ["deny"]
}
```

Note: KV v2 stores data at `secret/data/<path>` internally. The `vault kv` CLI translates automatically, but policies must use the `secret/data/` prefix.

### First-time deployment

```bash
# 1. Copy env template — Vault address + Temporal/Klaviyo tuning only
cp .env.example .env

# 2. Start services
#    vault-init: initialises Vault, creates worker policy + token,
#    appends VAULT_TOKEN + VAULT_UNSEAL_KEY to .env,
#    prints root token ONCE to console
docker compose up -d
# >>> COPY THE ROOT TOKEN FROM CONSOLE OUTPUT — store in your password manager <<<

# 3. Write ALL credentials using root token from YOUR machine (never stored on server)
VAULT_ADDR=http://<server-ip>:8200 \
VAULT_TOKEN=<root-token> \
vault kv put secret/klaviyo-sync/credentials \
  klaviyo_client_id=xxx \
  klaviyo_client_secret=xxx \
  mysql_host=10.0.0.5 \
  mysql_port=3306 \
  mysql_user=klaviyo_sync \
  mysql_database=klaviyo_data \
  mysql_password=xxx

# 4. OAuth setup — worker token writes tokens to Vault
docker compose run --rm worker /setup-oauth

# 5. First sync — migrations apply automatically
docker compose run --rm worker /client
```

### After server reboot

`vault-init` reads `VAULT_UNSEAL_KEY` from `.env` and auto-unseals:

```bash
docker compose up -d
docker compose run --rm worker /client
```

### Updating credentials — root token from YOUR machine only

Root token is never on the server. Use it remotely:

```bash
VAULT_ADDR=http://<server-ip>:8200 \
VAULT_TOKEN=<root-token> \
vault kv patch secret/klaviyo-sync/credentials mysql_password=new_password
```

Or via SSH tunnel if Vault port is not exposed externally:

```bash
ssh -L 8200:localhost:8200 user@server &
VAULT_ADDR=http://localhost:8200 VAULT_TOKEN=<root-token> \
  vault kv patch secret/klaviyo-sync/credentials klaviyo_client_secret=new_value
```

### What the client can and cannot do with the worker token in `.env`

```
vault kv get  secret/klaviyo-sync/credentials  → allowed  (worker reads at startup)
vault kv get  secret/klaviyo-sync/tokens        → allowed  (worker reads/writes OAuth tokens)
vault kv put  secret/klaviyo-sync/credentials  → DENIED   (no write on credentials)
vault kv list secret/                           → DENIED   (no list)
vault token create                              → DENIED   (no token creation)
vault auth ...                                  → DENIED   (no admin)
vault kv get  secret/anything/else              → DENIED   (deny * policy)
```

### Backup

```bash
cp .env backup/              # has worker token + unseal key
cp -r vault/data backup/vault-data/
# Root token stored in your password manager — not on server
# Restore: copy files back, run docker compose up — vault-init auto-unseals
```

---

## Notes

- **Go not required on host** — compiled inside Docker builder stage; only Docker needed
- **`FROM scratch`** — smallest possible image; no shell, no OS, just the binary and TLS certs
- **`golang.org/x/time/rate`** — production-grade token bucket, no custom implementation needed
- **Refresh token** expires after 90 days of inactivity; workflow fails with `RefreshTokenExpired` (non-retryable) and prints re-run instructions
- **Access token TTL** read from `expires_in` in token response — never hardcoded
- **Single `.env` file**: structural tuning (Vault address, Temporal queue, Klaviyo page sizes) plus auto-appended `VAULT_TOKEN` + `VAULT_UNSEAL_KEY`; all real secrets (Klaviyo credentials, MySQL host/port/user/database/password, OAuth tokens) live in Vault only
- **Two-token design**: root token printed once to console on first `docker compose up` — stored in your password manager, never on the server; worker token (read credentials + read/write tokens, deny all else, no listing, no admin) is the only Vault token on the server
- **Vault auto-init**: `vault-init` container on every `docker compose up` — initialises Vault on first run, creates worker policy + orphan worker token, appends tokens to `.env`, auto-unseals on restarts; `vault/data/` bind mount lives on host next to `.env`
- **No secrets on disk**: `.token-cache.json` eliminated — OAuth tokens in Vault; MySQL host/port/user/database/password and Klaviyo credentials never in `.env` or any file
- **Migrations on first run**: `runMigrations()` inside `InitMySQL()` at worker startup — idempotent `CREATE TABLE IF NOT EXISTS`, safe every run
- **Delta sync**: `sync_runs` table tracks watermark; each run filters `greater-than(updated, last_started_at - 5min)`; first run is full sync; failed runs leave `completed_at` NULL and are skipped
