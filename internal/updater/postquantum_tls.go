package updater

import (
	"crypto/tls"
	"net/http"
)


// postQuantumTLS enables hybrid key establishment while keeping TLS 1.2 and
// classical peers compatible. Clone existing certificate and ACME settings.
func postQuantumTLS(base *tls.Config) *tls.Config {
	c := &tls.Config{}
	if base != nil {
		c = base.Clone()
	}
	if c.MinVersion < tls.VersionTLS12 {
		c.MinVersion = tls.VersionTLS12
	}
	c.CurvePreferences = []tls.CurveID{tls.X25519MLKEM768, tls.X25519, tls.CurveP256, tls.CurveP384, tls.CurveP521}
	return c
}

func postQuantumTransport() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = postQuantumTLS(tr.TLSClientConfig)
	tr.ForceAttemptHTTP2 = true
	return tr
}
