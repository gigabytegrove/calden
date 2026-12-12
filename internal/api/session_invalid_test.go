package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInvalidSessionResponse(t *testing.T) {
	w := httptest.NewRecorder()
	invalidSession(w, "Session expired. Please sign in again")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", w.Code)
	}
	if w.Header().Get("X-Calden-Session-Status") != "invalid" {
		t.Fatal("missing explicit invalid-session marker")
	}
	if w.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatal("missing authentication challenge")
	}
}
