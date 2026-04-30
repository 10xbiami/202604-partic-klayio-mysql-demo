package activities

import (
	"database/sql"
	"net/http"
	"sync"
	"time"

	"ag-partic-backend/internal/config"
	"ag-partic-backend/internal/masterdb"
	"ag-partic-backend/internal/vaultstore"
)

type Activities struct {
	cfg     *config.Config
	store   *masterdb.Store
	secrets *vaultstore.Store
	http    *http.Client
	mysqlMu sync.Mutex
	mysqlDB map[string]*sql.DB // keyed by DSN
}

func New(cfg *config.Config, store *masterdb.Store, secrets *vaultstore.Store) *Activities {
	return &Activities{
		cfg:     cfg,
		store:   store,
		secrets: secrets,
		http:    &http.Client{Timeout: 30 * time.Second},
		mysqlDB: make(map[string]*sql.DB),
	}
}
