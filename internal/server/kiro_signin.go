package server

import (
	"errors"
	"net/http"

	"agy-byom/internal/auth"
)

func (s *Server) handleKiroSignInStart(w http.ResponseWriter, _ *http.Request) {
	st, err := s.kiroSignIn.Start()
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, auth.ErrKiroSignInBusy) {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]any{"ok": false, "error": err.Error(), "status": st})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": st})
}

func (s *Server) handleKiroSignInStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": s.kiroSignIn.Status()})
}

func (s *Server) handleKiroSignInCancel(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": s.kiroSignIn.Cancel()})
}

func (s *Server) handleKiroSignOut(w http.ResponseWriter, _ *http.Request) {
	s.kiroSignIn.Cancel()
	if err := auth.SignOutKiro(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": s.kiroSignIn.Status()})
}
