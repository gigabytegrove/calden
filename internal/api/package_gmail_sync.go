package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gigabytegrove/calden/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errGmailBadRequest = errors.New("Gmail rejected request")

const gmailAPI = "https://gmail.googleapis.com/gmail/v1/users/me/messages"

func gmailGet(ctx context.Context, access, target string, limit int64, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	res, err := gmailHTTPClient(12 * time.Second).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == 400 {
		return errGmailBadRequest
	}
	if res.StatusCode == 401 {
		return errGmailReconnect
	}
	if res.StatusCode == 404 {
		return errMicrosoftMessageGone
	}
	if res.StatusCode != 200 {
		return errors.New("Gmail request failed")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return err
	}
	if int64(len(b)) > limit {
		return errGraphTooLarge
	}
	return json.Unmarshal(b, out)
}

type gmailJob struct {
	Owner, Token    uuid.UUID
	Refresh, Cursor string
	Since           time.Time
}

func StartGmailPackageMailSync(ctx context.Context, db *pgxpool.Pool, master []byte) {
	s := &server{db: db, jwtSecret: master}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.processGmailMail(ctx)
			}
		}
	}()
}
func (s *server) processGmailMail(ctx context.Context) {
	_, _ = s.db.Exec(ctx, "DELETE FROM gmail_mail_pending WHERE expires_at<=now()")
	_, _ = s.db.Exec(ctx, "DELETE FROM gmail_mail_seen WHERE seen_at<now()-interval '35 days'")
	config, err := s.loadGmailConfig(ctx)
	if err != nil || !config.Enabled {
		return
	}
	rows, err := s.db.Query(ctx, `WITH due AS (
 SELECT m.owner_id FROM gmail_mail_connections m JOIN users u ON u.id=m.owner_id
 WHERE m.enabled AND m.next_scan<=now() AND u.active AND NOT u.is_child AND u.role!='restricted'
 AND COALESCE((SELECT value='true' FROM app_settings WHERE key='packages_enabled'),false)
 AND EXISTS(SELECT 1 FROM gmail_mail_config WHERE singleton AND enabled AND generation=$1)
 ORDER BY m.next_scan LIMIT 3 FOR UPDATE OF m SKIP LOCKED
 ) UPDATE gmail_mail_connections m SET next_scan=now()+interval '5 minutes',scan_token=gen_random_uuid()
 FROM due WHERE m.owner_id=due.owner_id RETURNING m.owner_id,m.scan_token,m.sealed_refresh_token,m.sealed_cursor,m.initial_since`, config.Generation)
	if err != nil {
		return
	}
	jobs := []gmailJob{}
	for rows.Next() {
		var j gmailJob
		if rows.Scan(&j.Owner, &j.Token, &j.Refresh, &j.Cursor, &j.Since) == nil {
			jobs = append(jobs, j)
		}
	}
	rows.Close()
	for _, job := range jobs {
		if ctx.Err() != nil {
			return
		}
		run, cancel := context.WithTimeout(ctx, 90*time.Second)
		err = s.scanGmailMailbox(run, config, job)
		cancel()
		if err != nil && ctx.Err() == nil {
			detail := "Gmail mailbox check failed; will retry."
			disable := errors.Is(err, errGmailReconnect)
			if disable {
				detail = "Gmail authorization expired or revoked. Reconnect this mailbox."
			}
			_, _ = s.db.Exec(ctx, "UPDATE gmail_mail_connections SET last_scan=now(),last_error=$3,enabled=CASE WHEN $4 THEN false ELSE enabled END WHERE owner_id=$1 AND scan_token=$2", job.Owner, job.Token, detail, disable)
		}
	}
}
func (s *server) scanGmailMailbox(ctx context.Context, c gmailConfig, j gmailJob) error {
	master := gmailMaster(s.jwtSecret)
	refresh, err := secrets.Open(master, j.Refresh)
	if err != nil {
		return err
	}
	token, err := s.gmailTokenRequest(ctx, c, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
	if err != nil {
		return err
	}
	if token.RefreshToken != "" {
		sealed, e := secrets.Seal(master, token.RefreshToken)
		if e != nil {
			return e
		}
		tag, e := s.db.Exec(ctx, "UPDATE gmail_mail_connections SET sealed_refresh_token=$3 WHERE owner_id=$1 AND scan_token=$2 AND enabled", j.Owner, j.Token, sealed)
		if e != nil || tag.RowsAffected() != 1 {
			return errors.New("Mailbox configuration changed")
		}
	}
	query := url.Values{"maxResults": {"10"}, "q": {"after:" + strconv.FormatInt(j.Since.Unix(), 10) + " {tracking shipment delivery shipped informed}"}}
	if j.Cursor != "" {
		cursor, e := secrets.Open(master, j.Cursor)
		if e != nil {
			return e
		}
		query.Set("pageToken", cursor)
	}
	var page struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
		Next string `json:"nextPageToken"`
	}
	if err = gmailGet(ctx, token.AccessToken, gmailAPI+"?"+query.Encode(), 1<<20, &page); err != nil {
		if j.Cursor != "" && errors.Is(err, errGmailBadRequest) {
			_, e := s.db.Exec(ctx, "UPDATE gmail_mail_connections SET sealed_cursor='',next_scan=now()+interval '1 minute',last_error='Mailbox pagination restarted; previously seen messages will be skipped.' WHERE owner_id=$1 AND scan_token=$2 AND enabled", j.Owner, j.Token)
			return e
		}
		return err
	}
	imported := 0
	for _, m := range page.Messages {
		if m.ID == "" || len(m.ID) > 256 {
			continue
		}
		var seen bool
		if err = s.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM gmail_mail_seen WHERE owner_id=$1 AND message_id=$2)", j.Owner, m.ID).Scan(&seen); err != nil {
			return err
		}
		if seen {
			continue
		}
		var message struct {
			Raw string `json:"raw"`
		}
		err = gmailGet(ctx, token.AccessToken, gmailAPI+"/"+url.PathEscape(m.ID)+"?format=raw", 4<<20, &message)
		if err != nil && !errors.Is(err, errGraphTooLarge) && !errors.Is(err, errMicrosoftMessageGone) {
			return err
		}
		if err == nil {
			raw, e := base64.RawURLEncoding.DecodeString(message.Raw)
			if e == nil && len(raw) <= packageMailMaxMessage {
				if _, _, e = extractEmailPackages(string(raw)); e == nil {
					result, e := s.storePackageMail(ctx, j.Owner, string(raw), nil, nil, &j.Token)
					if e != nil {
						return e
					}
					imported += result.Created + result.Updated
				}
			}
		}
		_, err = s.db.Exec(ctx, `INSERT INTO gmail_mail_seen(owner_id,message_id)
 SELECT $1,$2 WHERE EXISTS(SELECT 1 FROM gmail_mail_connections WHERE owner_id=$1 AND scan_token=$3 AND enabled)
 ON CONFLICT DO NOTHING`, j.Owner, m.ID, j.Token)
		if err != nil {
			return err
		}
	}
	sealed := ""
	if page.Next != "" {
		if len(page.Next) > 8192 {
			return errors.New("Invalid Gmail cursor")
		}
		sealed, err = secrets.Seal(master, page.Next)
		if err != nil {
			return err
		}
	}
	// Retain a rolling 30-day search to catch delayed arrivals and Gmail page
	// changes. Seen IDs suppress repeat MIME downloads.
	tag, err := s.db.Exec(ctx, `UPDATE gmail_mail_connections SET sealed_cursor=$3,last_scan=now(),last_error='',last_imported=$4,
 initial_since=CASE WHEN $5 THEN initial_since ELSE now()-interval '30 days' END,
 next_scan=now()+CASE WHEN $5 THEN interval '1 minute' ELSE interval '5 minutes' END WHERE owner_id=$1 AND scan_token=$2 AND enabled`, j.Owner, j.Token, sealed, imported, page.Next != "")
	if err != nil || tag.RowsAffected() != 1 {
		return errors.New("Mailbox configuration changed")
	}
	return nil
}
