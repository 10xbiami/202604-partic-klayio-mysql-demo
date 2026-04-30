package httpapi

import (
	"context"
	"net/http"
	"strings"

	"ag-partic-backend/internal/masterdb"
)

type authContextKey struct{}

type authContext struct {
	UserID    string
	TokenHash string
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			writeError(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		session, err := s.store.GetSession(r.Context(), masterdb.HashToken(token))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		auth := authContext{UserID: session.UserID, TokenHash: session.TokenHash}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), authContextKey{}, auth)))
	})
}
func mustAuth(ctx context.Context) authContext {
	auth, ok := ctx.Value(authContextKey{}).(authContext)
	if !ok {
		panic("auth context missing")
	}
	return auth
}
