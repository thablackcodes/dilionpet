package middleware

import (
	"net/http"

	"github.com/alexedwards/scs/v2"
)

const adminSessionKey = "admin_ok"

func SetAdmin(sm *scs.SessionManager, r *http.Request, ok bool) {
	if ok {
		sm.Put(r.Context(), adminSessionKey, true)
		return
	}
	sm.Remove(r.Context(), adminSessionKey)
}

func IsAdmin(sm *scs.SessionManager, r *http.Request) bool {
	return sm.GetBool(r.Context(), adminSessionKey)
}

func RequireAdmin(sm *scs.SessionManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !IsAdmin(sm, r) {
				http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
