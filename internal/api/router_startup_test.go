package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Construct the production router, not a separate mock router. Go ServeMux
// panics during registration if overlapping wildcard routes are incomparable.
func TestProductionRouterStartupAndPackageRoutes(t *testing.T) {
	handler := New(Config{DataDir: t.TempDir(), WebDir: t.TempDir(), Version: "test"})
	for _, route := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/api/packages/mail-previews", http.StatusUnauthorized},
		{"GET", "/api/packages/mail-previews/image/00000000-0000-4000-8000-000000000001", http.StatusUnauthorized},
		{"DELETE", "/api/packages/mail-previews", http.StatusUnauthorized},
		{"GET", "/api/packages/00000000-0000-4000-8000-000000000001/history", http.StatusUnauthorized},
		{"GET", "/api/packages/00000000-0000-4000-8000-000000000001/delivery-photos", http.StatusUnauthorized},
		{"GET", "/api/packages/00000000-0000-4000-8000-000000000001/delivery-photos/00000000-0000-4000-8000-000000000002", http.StatusUnauthorized},
		{"GET", "/api/packages/mail-previews/image", http.StatusNotFound},
		{"GET", "/api/packages/mail-previews/image/extra/path", http.StatusNotFound},
	} {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(route.method, route.path, nil))
			if rec.Code != route.status {
				t.Fatalf("want status %d, got %d: %s", route.status, rec.Code, rec.Body.String())
			}
		})
	}
}
