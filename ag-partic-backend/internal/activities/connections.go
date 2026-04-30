package activities

import (
	"context"

	"ag-partic-backend/internal/vaultstore"
)

func (a *Activities) loadConnection(ctx context.Context, userID, connectionID string) (vaultstore.ConnectionSecrets, error) {
	conn, err := a.store.GetConnection(ctx, userID, connectionID)
	if err != nil {
		return vaultstore.ConnectionSecrets{}, err
	}
	secrets, err := a.secrets.LoadConnection(ctx, conn.VaultPath)
	if err != nil {
		return vaultstore.ConnectionSecrets{}, err
	}
	if secrets.MySQLPort == 0 {
		secrets.MySQLPort = 3306
	}
	secrets.VaultPath = conn.VaultPath
	return secrets, nil
}
