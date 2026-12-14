package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/EWEEEL/go-marketplace/internal/middleware"
	"github.com/EWEEEL/go-marketplace/internal/service"
)

func refreshCookie(r *http.Request) string {
	c, err := r.Cookie("labs_refresh")
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Server) setCookie(w http.ResponseWriter, r *http.Request, session service.Session) {
	age := int(time.Until(session.Deadline).Seconds())
	if age <= 0 {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: "labs_refresh", Value: session.Refresh, Path: "/api", HttpOnly: true, Secure: s.secure || r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: age})
}

func (s *Server) auth(w http.ResponseWriter, r *http.Request, _ int64) error {
	var c service.Credentials
	if err := decode(w, r, &c); err != nil {
		return err
	}
	status, action := 200, s.svc.Login
	if strings.HasSuffix(r.Pattern, "/register") {
		status, action = 201, s.svc.Register
	}
	session, err := action(r.Context(), c)
	if err != nil {
		return err
	}
	s.setCookie(w, r, session)
	return send(w, status, session)
}

func (s *Server) refresh(w http.ResponseWriter, r *http.Request, _ int64) error {
	session, err := s.svc.Refresh(r.Context(), refreshCookie(r))
	if err != nil {
		return err
	}
	s.setCookie(w, r, session)
	return send(w, 200, session)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, _ int64) error {
	if err := s.svc.Logout(r.Context(), middleware.User(r.Context()), refreshCookie(r)); err != nil {
		return err
	}
	s.setCookie(w, r, service.Session{})
	w.WriteHeader(204)
	return nil
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, uid int64) error {
	var profile service.Account
	var err error
	if r.Method == "PUT" {
		var in service.ProfileInput
		if err := decode(w, r, &in); err != nil {
			return err
		}
		profile, err = s.svc.UpdateProfile(r.Context(), uid, in)
	} else {
		profile, err = s.svc.Me(r.Context(), uid)
	}
	if err != nil {
		return err
	}
	return send(w, 200, profile)
}

func (s *Server) seller(w http.ResponseWriter, r *http.Request, _ int64) error {
	id, err := pathID(r, "seller")
	if err != nil {
		return err
	}
	profile, err := s.svc.Seller(r.Context(), id)
	if err != nil {
		return err
	}
	return send(w, 200, profile)
}
