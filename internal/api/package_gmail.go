package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gigabytegrove/calden/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const gmailCallbackPath = "/api/packages/gmail/callback"
const gmailCookie = "calden_gmail_oauth"
const gmailScope = "https://www.googleapis.com/auth/gmail.readonly"

func gmailMaster(master []byte) []byte {
	if len(master) < 32 {
		return nil
	}
	sum := sha256.Sum256(append(append([]byte{}, master...), []byte("/calden/gmail-mail/v1")...))
	return sum[:]
}
func gmailRandom() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}
func gmailHash(s string) string { sum := sha256.Sum256([]byte(s)); return hex.EncodeToString(sum[:]) }
func gmailChallenge(s string) string {
	sum := sha256.Sum256([]byte(s))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
func gmailRedirect(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != gmailCallbackPath || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(u.Host, "\\\r\n") || len(raw) > 2048 {
		return "", errors.New("Use an HTTPS Calden URL ending in " + gmailCallbackPath)
	}
	return u.String(), nil
}

type gmailConfig struct {
	Generation                          uuid.UUID
	ClientID, RedirectURI, SealedSecret string
	Enabled                             bool
}

func (s *server) loadGmailConfig(ctx context.Context) (gmailConfig, error) {
	var c gmailConfig
	err := s.db.QueryRow(ctx, "SELECT client_id,redirect_uri,sealed_client_secret,enabled,generation FROM gmail_mail_config WHERE singleton").Scan(&c.ClientID, &c.RedirectURI, &c.SealedSecret, &c.Enabled, &c.Generation)
	return c, err
}
func (s *server) gmailMailConfig(w http.ResponseWriter, r *http.Request) {
	c, err := s.loadGmailConfig(r.Context())
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, 200, map[string]any{"configured": false, "enabled": false})
		return
	}
	if err != nil {
		writeError(w, 500, "Could not load Gmail OAuth configuration")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"configured": true, "client_id": c.ClientID, "redirect_uri": c.RedirectURI, "enabled": c.Enabled})
}
func (s *server) saveGmailMailConfig(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ClientID    string `json:"client_id"`
		RedirectURI string `json:"redirect_uri"`
		Secret      string `json:"client_secret"`
		Enabled     bool   `json:"enabled"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if decode(r, &in) != nil || !strings.HasSuffix(in.ClientID, ".apps.googleusercontent.com") || len(in.ClientID) > 512 || strings.ContainsAny(in.ClientID, " \r\n\x00") || len(in.Secret) > 4096 || strings.ContainsAny(in.Secret, "\r\n\x00") {
		writeError(w, 400, "Check the Gmail app registration")
		return
	}
	redirect, err := gmailRedirect(in.RedirectURI)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	old, err := s.loadGmailConfig(r.Context())
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 500, "Could not load Gmail configuration")
		return
	}
	changed := old.Generation != uuid.Nil && (old.ClientID != in.ClientID)
	sealed := old.SealedSecret
	if in.Secret != "" {
		sealed, err = secrets.Seal(gmailMaster(s.jwtSecret), in.Secret)
		if err != nil {
			writeError(w, 500, "Could not secure client secret")
			return
		}
	} else if sealed == "" || changed {
		writeError(w, 400, "Enter the app registration client secret")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeError(w, 500, "Could not save Gmail configuration")
		return
	}
	defer tx.Rollback(r.Context())
	var generation uuid.UUID
	if old.Generation != uuid.Nil {
		err = tx.QueryRow(r.Context(), `UPDATE gmail_mail_config SET client_id=$1,redirect_uri=$2,sealed_client_secret=$3,enabled=$4,generation=gen_random_uuid(),updated_at=now()
   WHERE singleton AND generation=$5 RETURNING generation`, in.ClientID, redirect, sealed, in.Enabled, old.Generation).Scan(&generation)
	} else {
		err = tx.QueryRow(r.Context(), "INSERT INTO gmail_mail_config(client_id,redirect_uri,sealed_client_secret,enabled) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING RETURNING generation", in.ClientID, redirect, sealed, in.Enabled).Scan(&generation)
	}
	if err != nil {
		writeError(w, 409, "Configuration changed; reload before saving")
		return
	}
	if _, err = tx.Exec(r.Context(), "DELETE FROM gmail_mail_pending"); err != nil {
		writeError(w, 500, "Could not reset pending authorization")
		return
	}
	if changed {
		_, err = tx.Exec(r.Context(), "DELETE FROM gmail_mail_connections")
	} else {
		_, err = tx.Exec(r.Context(), "UPDATE gmail_mail_connections SET scan_token=gen_random_uuid(),next_scan=now()")
	}
	if err != nil {
		writeError(w, 500, "Could not update mailbox connections")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		writeError(w, 500, "Could not save Gmail configuration")
		return
	}
	s.audit(r, "update", "integration", nil, "Updated Gmail mailbox OAuth registration", nil)
	s.gmailMailConfig(w, r)
}
func (s *server) requireGmailMail(w http.ResponseWriter, r *http.Request) bool {
	if !s.requirePackages(w, r) {
		return false
	}
	if !packageCanWrite(r) {
		writeError(w, 403, "Mailboxes require an adult account")
		return false
	}
	return true
}
func (s *server) gmailMailStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireGmailMail(w, r) {
		return
	}
	c, err := s.loadGmailConfig(r.Context())
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 500, "Could not load Gmail mailbox")
		return
	}
	var enabled bool
	var last *time.Time
	var detail string
	var count int
	err = s.db.QueryRow(r.Context(), "SELECT enabled,last_scan,last_error,last_imported FROM gmail_mail_connections WHERE owner_id=$1", currentActor(r).ID).Scan(&enabled, &last, &detail, &count)
	connected := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 500, "Could not load Gmail mailbox")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"available": c.Enabled, "connected": connected, "enabled": enabled, "last_scan": last, "last_error": detail, "last_imported": count})
}
func (s *server) authorizeGmailMail(w http.ResponseWriter, r *http.Request) {
	if !s.requireGmailMail(w, r) {
		return
	}
	c, err := s.loadGmailConfig(r.Context())
	if err != nil || !c.Enabled {
		writeError(w, 409, "Ask your administrator to configure Gmail OAuth")
		return
	}
	redirect, err := url.Parse(c.RedirectURI)
	if err != nil {
		writeError(w, 500, "Invalid registered redirect URL")
		return
	}
	if r.Header.Get("Origin") != redirect.Scheme+"://"+redirect.Host {
		writeError(w, 400, "Open Calden using its registered HTTPS address before connecting Gmail")
		return
	}
	state, e1 := gmailRandom()
	browser, e2 := gmailRandom()
	verifier, e3 := gmailRandom()
	if e1 != nil || e2 != nil || e3 != nil {
		writeError(w, 500, "Could not create secure authorization")
		return
	}
	sealed, err := secrets.Seal(gmailMaster(s.jwtSecret), verifier)
	if err != nil {
		writeError(w, 500, "Could not prepare secure authorization")
		return
	}
	_, err = s.db.Exec(r.Context(), `INSERT INTO gmail_mail_pending(owner_id,state_hash,browser_hash,sealed_verifier,config_generation,expires_at)
 VALUES($1,$2,$3,$4,$5,now()+interval '10 minutes')
 ON CONFLICT(owner_id) DO UPDATE SET state_hash=EXCLUDED.state_hash,browser_hash=EXCLUDED.browser_hash,sealed_verifier=EXCLUDED.sealed_verifier,
 config_generation=EXCLUDED.config_generation,expires_at=EXCLUDED.expires_at,claimed=false`, currentActor(r).ID, gmailHash(state), gmailHash(browser), sealed, c.Generation)
	if err != nil {
		writeError(w, 500, "Could not start Gmail authorization")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: gmailCookie, Value: browser, Path: gmailCallbackPath, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 600})
	values := url.Values{"client_id": {c.ClientID}, "response_type": {"code"}, "redirect_uri": {c.RedirectURI}, "scope": {gmailScope}, "state": {state}, "code_challenge": {gmailChallenge(verifier)}, "code_challenge_method": {"S256"}, "prompt": {"consent select_account"}, "access_type": {"offline"}}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]string{"authorization_url": "https://accounts.google.com/o/oauth2/v2/auth?" + values.Encode()})
}

type gmailToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	Error        string `json:"error"`
}

var errGmailReconnect = errors.New("Gmail authorization must be renewed")

func gmailHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func (s *server) gmailTokenRequest(ctx context.Context, c gmailConfig, values url.Values) (gmailToken, error) {
	var result gmailToken
	secret, err := secrets.Open(gmailMaster(s.jwtSecret), c.SealedSecret)
	if err != nil {
		return result, err
	}
	values.Set("client_id", c.ClientID)
	values.Set("client_secret", secret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/token", strings.NewReader(values.Encode()))
	if err != nil {
		return result, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := gmailHTTPClient(12 * time.Second).Do(req)
	if err != nil {
		return result, errors.New("Gmail token service unavailable")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, (128<<10)+1))
	if err != nil || len(data) > 128<<10 || json.Unmarshal(data, &result) != nil {
		return gmailToken{}, errors.New("Invalid Gmail token response")
	}
	if res.StatusCode != 200 {
		if result.Error == "invalid_grant" || result.Error == "interaction_required" || result.Error == "consent_required" {
			return gmailToken{}, errGmailReconnect
		}
		return gmailToken{}, errors.New("Gmail token exchange failed")
	}
	if !strings.EqualFold(result.TokenType, "Bearer") || result.AccessToken == "" || len(result.AccessToken) > 32768 || len(result.RefreshToken) > 32768 {
		return gmailToken{}, errors.New("Invalid Gmail access token")
	}
	return result, nil
}
func (s *server) gmailMailCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	cookie, err := r.Cookie(gmailCookie)
	http.SetCookie(w, &http.Cookie{Name: gmailCookie, Value: "", Path: gmailCallbackPath, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	finish := func(status string) { http.Redirect(w, r, "/packages?gmail="+status, http.StatusSeeOther) }
	state := r.URL.Query().Get("state")
	if err != nil || len(state) != 43 || len(cookie.Value) != 43 {
		finish("failed")
		return
	}
	var owner, generation uuid.UUID
	var sealed string
	err = s.db.QueryRow(r.Context(), `UPDATE gmail_mail_pending SET claimed=true WHERE state_hash=$1 AND browser_hash=$2 AND NOT claimed AND expires_at>now()
 RETURNING owner_id,config_generation,sealed_verifier`, gmailHash(state), gmailHash(cookie.Value)).Scan(&owner, &generation, &sealed)
	if err != nil {
		finish("failed")
		return
	}
	code := r.URL.Query().Get("code")
	if r.URL.Query().Get("error") != "" || code == "" || len(code) > 8192 {
		finish("cancelled")
		return
	}
	c, err := s.loadGmailConfig(r.Context())
	if err != nil || !c.Enabled || c.Generation != generation {
		finish("failed")
		return
	}
	verifier, err := secrets.Open(gmailMaster(s.jwtSecret), sealed)
	if err != nil {
		finish("failed")
		return
	}
	tokens, err := s.gmailTokenRequest(r.Context(), c, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {c.RedirectURI}, "code_verifier": {verifier}})
	if err != nil || tokens.RefreshToken == "" {
		finish("failed")
		return
	}
	refresh, err := secrets.Seal(gmailMaster(s.jwtSecret), tokens.RefreshToken)
	if err != nil {
		finish("failed")
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		finish("failed")
		return
	}
	defer tx.Rollback(r.Context())
	var current uuid.UUID
	err = tx.QueryRow(r.Context(), "SELECT generation FROM gmail_mail_config WHERE singleton AND enabled FOR SHARE").Scan(&current)
	if err != nil || current != generation {
		finish("failed")
		return
	}
	// Disconnect or a newer authorization invalidates the claimed flow before tokens are saved.
	tag, err := tx.Exec(r.Context(), "DELETE FROM gmail_mail_pending WHERE owner_id=$1 AND state_hash=$2 AND claimed AND expires_at>now()", owner, gmailHash(state))
	if err != nil || tag.RowsAffected() != 1 {
		finish("failed")
		return
	}
	tag, err = tx.Exec(r.Context(), `INSERT INTO gmail_mail_connections(owner_id,sealed_refresh_token)
 SELECT $1,$2 WHERE EXISTS(SELECT 1 FROM users WHERE id=$1 AND active AND NOT is_child AND role!='restricted')
 AND COALESCE((SELECT value='true' FROM app_settings WHERE key='packages_enabled'),false)
 ON CONFLICT(owner_id) DO UPDATE SET sealed_refresh_token=EXCLUDED.sealed_refresh_token,sealed_cursor='',initial_since=now()-interval '30 days',
 enabled=true,next_scan=now(),scan_token=gen_random_uuid(),last_error='',last_scan=NULL,last_imported=0,updated_at=now()`, owner, refresh)
	if err != nil || tag.RowsAffected() != 1 {
		finish("failed")
		return
	}
	if _, err = tx.Exec(r.Context(), "DELETE FROM gmail_mail_seen WHERE owner_id=$1", owner); err != nil {
		finish("failed")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		finish("failed")
		return
	}
	finish("connected")
}
func (s *server) setGmailMailEnabled(w http.ResponseWriter, r *http.Request) {
	if !s.requireGmailMail(w, r) {
		return
	}
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if decode(r, &in) != nil || in.Enabled == nil {
		writeError(w, 400, "Choose whether to enable mailbox scans")
		return
	}
	tag, err := s.db.Exec(r.Context(), "UPDATE gmail_mail_connections SET enabled=$2,scan_token=gen_random_uuid(),next_scan=now() WHERE owner_id=$1", currentActor(r).ID, *in.Enabled)
	if err != nil {
		writeError(w, 500, "Could not update mailbox")
		return
	}
	if tag.RowsAffected() != 1 {
		writeError(w, 404, "Connect a Gmail mailbox first")
		return
	}
	writeJSON(w, 200, map[string]bool{"enabled": *in.Enabled})
}
func (s *server) disconnectGmailMail(w http.ResponseWriter, r *http.Request) {
	if !s.requireGmailMail(w, r) {
		return
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeError(w, 500, "Could not disconnect mailbox")
		return
	}
	defer tx.Rollback(r.Context())
	_, err = tx.Exec(r.Context(), "DELETE FROM gmail_mail_pending WHERE owner_id=$1", currentActor(r).ID)
	if err == nil {
		_, err = tx.Exec(r.Context(), "DELETE FROM gmail_mail_connections WHERE owner_id=$1", currentActor(r).ID)
	}
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		writeError(w, 500, "Could not disconnect mailbox")
		return
	}
	s.audit(r, "delete", "integration", nil, "Disconnected own Gmail package mailbox", nil)
	w.WriteHeader(204)
}
func (s *server) queueGmailMail(w http.ResponseWriter, r *http.Request) {
	if !s.requireGmailMail(w, r) {
		return
	}
	tag, err := s.db.Exec(r.Context(), "UPDATE gmail_mail_connections SET next_scan=now() WHERE owner_id=$1 AND enabled", currentActor(r).ID)
	if err != nil {
		writeError(w, 500, "Could not queue mailbox scan")
		return
	}
	if tag.RowsAffected() != 1 {
		writeError(w, 409, "Enable or reconnect your mailbox first")
		return
	}
	writeJSON(w, 202, map[string]bool{"queued": true})
}
