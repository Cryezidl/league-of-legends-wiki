package httpapi

import (
	"net/http"
	"time"

	"runeterra-wiki/internal/usecase"
)

const sessionCookieName = "wiki_session"

type authHandler struct {
	service      usecase.Auth
	secureCookie bool
}

type sessionUser struct {
	Username string       `json:"username"`
	Role     usecase.Role `json:"role"`
}

func (h authHandler) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	session, err := h.service.Login(r.Context(), input.Username, input.Password)
	if err != nil {
		writeError(w, r, err)
		return
	}
	http.SetCookie(w, h.cookie(r, session.Token, session.ExpiresAt))
	writeJSON(w, http.StatusOK, sessionUser(session.User))
}

func (h authHandler) logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := h.service.Logout(r.Context(), tokenFrom(r)); err != nil {
		writeError(w, r, err)
		return
	}
	cookie := h.cookie(r, "", time.Unix(0, 0))
	cookie.MaxAge = -1
	http.SetCookie(w, cookie)
	w.WriteHeader(http.StatusNoContent)
}

func (h authHandler) require(role usecase.Role, next func(http.ResponseWriter, *http.Request, usecase.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		user, err := h.service.CurrentUser(r.Context(), tokenFrom(r))
		if err == nil && role != "" && user.Role != role {
			err = usecase.ErrForbidden
		}
		if err != nil {
			writeError(w, r, err)
			return
		}
		next(w, r, user)
	}
}

func tokenFrom(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (h authHandler) cookie(r *http.Request, value string, expires time.Time) *http.Cookie {
	return &http.Cookie{
		Name: sessionCookieName, Value: value, Path: "/", Expires: expires,
		HttpOnly: true, Secure: h.secureCookie || r.TLS != nil, SameSite: http.SameSiteStrictMode,
	}
}
