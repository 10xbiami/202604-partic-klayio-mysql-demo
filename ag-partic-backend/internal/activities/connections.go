package activities

import (
	"context"

	"ag-partic-backend/internal/vaultstore"
)

func (a *Activities) loadConnection(ctx context.Context, vaultPath string) (vaultstore.ConnectionSecrets, error) {
	secrets, err := a.secrets.LoadConnection(ctx, vaultPath)
	if err != nil {
		return vaultstore.ConnectionSecrets{}, err
	}
	if secrets.MySQLPort == 0 {
		secrets.MySQLPort = 3306
	}
	secrets.VaultPath = vaultPath
	return secrets, nil
}
