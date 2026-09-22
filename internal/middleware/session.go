package middleware

import (
	"context"
	"net/http"

	"github.com/alexedwards/scs/v2"
	"github.com/google/uuid"
)

type ctxKey string

const SessionIDKey ctxKey = "sessionID"

func Session(sm *scs.SessionManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return sm.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sid := sm.GetString(r.Context(), "guest_id")
			if sid == "" {
				sid = uuid.NewString()
				sm.Put(r.Context(), "guest_id", sid)
			}
			ctx := context.WithValue(r.Context(), SessionIDKey, sid)
			next.ServeHTTP(w, r.WithContext(ctx))
		}))
	}
}

func GuestID(r *http.Request) string {
	if v, ok := r.Context().Value(SessionIDKey).(string); ok {
		return v
	}
	return ""
}
