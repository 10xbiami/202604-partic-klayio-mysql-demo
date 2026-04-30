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
)

func (a *Activities) EnsureMySQLSchema(ctx context.Context, userID, connectionID string) error {
	activity.RecordHeartbeat(ctx, "ensuring mysql schema")
	db, err := a.openUserMySQL(ctx, userID, connectionID)
	if err != nil {
		return err
	}

	statements := []string{
		`CREATE TABLE IF NOT EXISTS profiles (
			klaviyo_profile_id varchar(128) NOT NULL PRIMARY KEY,
			email varchar(255) NULL,
			phone_number varchar(80) NULL,
			first_name varchar(255) NULL,
			last_name varchar(255) NULL,
			external_id varchar(255) NULL,
			location json NULL,
			properties json NULL,
			klaviyo_created varchar(80) NULL,
			klaviyo_updated varchar(80) NULL,
			synced_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			KEY idx_profiles_email (email),
			KEY idx_profiles_external_id (external_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS sync_runs (
			id bigint NOT NULL AUTO_INCREMENT PRIMARY KEY,
			started_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
			completed_at timestamp NULL,
			total_profiles bigint NOT NULL DEFAULT 0,
			total_upserted bigint NOT NULL DEFAULT 0
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
func (a *Activities) UpsertProfilesBatch(ctx context.Context, userID, connectionID string, profiles []KlaviyoProfile) (int64, error) {
	if len(profiles) == 0 {
		return 0, nil
	}
	activity.RecordHeartbeat(ctx, fmt.Sprintf("upserting %d profiles", len(profiles)))
	db, err := a.openUserMySQL(ctx, userID, connectionID)
	if err != nil {
		return 0, err
	}

	var total int64
	for start := 0; start < len(profiles); start += a.cfg.MySQLBatchSize {
		end := start + a.cfg.MySQLBatchSize
		if end > len(profiles) {
			end = len(profiles)
		}
		affected, err := upsertChunk(ctx, db, profiles[start:end])
		if err != nil {
			return total, err
		}
		total += affected
	}
	return total, nil
}
func (a *Activities) openUserMySQL(ctx context.Context, userID, connectionID string) (*sql.DB, error) {
	conn, err := a.loadConnection(ctx, userID, connectionID)
	if err != nil {
		return nil, err
	}
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true&charset=utf8mb4&loc=UTC",
		conn.MySQLUsername,
		conn.MySQLPassword,
		conn.MySQLHost,
		conn.MySQLPort,
		conn.MySQLDatabase,
	)

	a.mysqlMu.Lock()
	if db, ok := a.mysqlDB[dsn]; ok {
		a.mysqlMu.Unlock()
		if err := db.PingContext(ctx); err == nil {
			return db, nil
		}
		// stale connection — fall through to re-open
		a.mysqlMu.Lock()
		delete(a.mysqlDB, dsn)
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		a.mysqlMu.Unlock()
		return nil, err
	}
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(5 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		a.mysqlMu.Unlock()
		_ = db.Close()
		return nil, err
	}
	a.mysqlDB[dsn] = db
	a.mysqlMu.Unlock()
	return db, nil
}

func upsertChunk(ctx context.Context, db *sql.DB, profiles []KlaviyoProfile) (int64, error) {
	placeholders := make([]string, 0, len(profiles))
	args := make([]interface{}, 0, len(profiles)*10)
	for _, profile := range profiles {
		attrs := profile.Attributes
		placeholders = append(placeholders, "(?,?,?,?,?,?,?,?,?,?)")
		args = append(args,
			profile.ID,
			ptrValue(attrs.Email),
			ptrValue(attrs.PhoneNumber),
			ptrValue(attrs.FirstName),
			ptrValue(attrs.LastName),
			ptrValue(attrs.ExternalID),
			jsonOrNil(attrs.Location),
			jsonOrNil(attrs.Properties),
			ptrValue(attrs.Created),
			ptrValue(attrs.Updated),
		)
	}
	query := fmt.Sprintf(`
		INSERT INTO profiles (
			klaviyo_profile_id, email, phone_number, first_name, last_name, external_id,
			location, properties, klaviyo_created, klaviyo_updated
		) VALUES %s
		ON DUPLICATE KEY UPDATE
			email = VALUES(email),
			phone_number = VALUES(phone_number),
			first_name = VALUES(first_name),
			last_name = VALUES(last_name),
			external_id = VALUES(external_id),
			location = VALUES(location),
			properties = VALUES(properties),
			klaviyo_created = VALUES(klaviyo_created),
			klaviyo_updated = VALUES(klaviyo_updated),
			synced_at = CURRENT_TIMESTAMP`,
		strings.Join(placeholders, ","),
	)
	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	affected, _ := result.RowsAffected()
	return affected, nil
}

func ptrValue(value *string) interface{} {
	if value == nil {
		return nil
	}
	return *value
}

func jsonOrNil(value interface{}) interface{} {
	if value == nil {
		return nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return string(encoded)
}
