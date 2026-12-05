package updater

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPostQuantumTLSHandshake(t *testing.T) {
	for _, tc := range []struct {
		name string
		version uint16
		group tls.CurveID
	}{
		{"hybrid", tls.VersionTLS13, tls.X25519MLKEM768},
		{"classical TLS13", tls.VersionTLS13, tls.X25519},
		{"classical TLS12", tls.VersionTLS12, tls.CurveP256},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
			s.TLS = postQuantumTLS(nil)
			s.StartTLS()
			defer s.Close()
			tr := s.Client().Transport.(*http.Transport).Clone()
			defer tr.CloseIdleConnections()
			tr.TLSClientConfig.MinVersion = tc.version
			tr.TLSClientConfig.MaxVersion = tc.version
			tr.TLSClientConfig.CurvePreferences = []tls.CurveID{tc.group}
			resp, err := (&http.Client{Transport: tr}).Get(s.URL)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusNoContent || resp.TLS.Version != tc.version {
				t.Fatalf("unexpected handshake: %v", resp.Status)
			}
		})
	}
	base := &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{"acme-tls/1"}}
	c := postQuantumTLS(base)
	if c == base || c.MinVersion != tls.VersionTLS13 || len(c.NextProtos) != 1 || c.NextProtos[0] != "acme-tls/1" || len(base.CurvePreferences) != 0 {
		t.Fatal("existing TLS configuration was not preserved")
	}
}
