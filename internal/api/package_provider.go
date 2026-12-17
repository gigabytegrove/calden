package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gigabytegrove/calden/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const ship24Endpoint = "https://api.ship24.com/public/v1/trackers/track"

type packageProviderConfig struct {
	Enabled    bool
	Sealed     string
	Generation uuid.UUID
}

func (s *server) loadPackageProvider(ctx context.Context) (packageProviderConfig, error) {
	var c packageProviderConfig
	err := s.db.QueryRow(ctx, "SELECT enabled,sealed_api_key,generation FROM package_provider_config WHERE singleton").Scan(&c.Enabled, &c.Sealed, &c.Generation)
	return c, err
}
func (s *server) packageProviderInfo(w http.ResponseWriter, r *http.Request) {
	c, e := s.loadPackageProvider(r.Context())
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		writeError(w, 500, "Could not load tracking provider")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]bool{"enabled": c.Enabled, "configured": c.Sealed != ""})
}
func (s *server) savePackageProvider(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool   `json:"enabled"`
		Key     string `json:"api_key"`
	}
	if decode(r, &in) != nil || len(in.Key) > 2048 || strings.ContainsAny(in.Key, "\r\n\x00") {
		writeError(w, 400, "Enter a valid Ship24 API key")
		return
	}
	c, e := s.loadPackageProvider(r.Context())
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		writeError(w, 500, "Could not load tracking provider")
		return
	}
	if in.Key != "" {
		c.Sealed, e = secrets.Seal(s.jwtSecret, in.Key)
		if e != nil {
			writeError(w, 500, "Could not secure API key")
			return
		}
	}
	if c.Sealed == "" && in.Enabled {
		writeError(w, 400, "An API key is required")
		return
	}
	_, e = s.db.Exec(r.Context(), `INSERT INTO package_provider_config(sealed_api_key,enabled) VALUES($1,$2)
 ON CONFLICT(singleton) DO UPDATE SET sealed_api_key=EXCLUDED.sealed_api_key,enabled=EXCLUDED.enabled,generation=gen_random_uuid()`, c.Sealed, in.Enabled)
	if e != nil {
		writeError(w, 500, "Could not save tracking provider")
		return
	}
	s.packageProviderInfo(w, r)
}

type ship24Result struct {
	Data struct {
		Trackings []struct {
			Tracker struct {
				TrackingNumber string `json:"trackingNumber"`
				ClientID       string `json:"clientTrackerId"`
			} `json:"tracker"`
			Shipment struct {
				Status   string `json:"statusMilestone"`
				Delivery struct {
					Estimate string `json:"estimatedDeliveryDate"`
					Window   struct {
						From string `json:"from"`
						To   string `json:"to"`
					} `json:"courierEstimatedDeliveryDate"`
				} `json:"delivery"`
			} `json:"shipment"`
		} `json:"trackings"`
	} `json:"data"`
}

func ship24Status(status string) string {
	switch status {
	case "info_received":
		return "label_created"
	case "in_transit", "out_for_delivery", "delivered", "exception":
		return status
	case "failed_attempt", "available_for_pickup":
		return "exception"
	}
	return ""
}

type packageProviderJob struct {
	ID, Owner       uuid.UUID
	Carrier, Number string
	Updated         time.Time
}

func ship24Courier(carrier string) string {
	if carrier == "usps" {
		return "us-post"
	}
	if carrier == "ups" || carrier == "fedex" {
		return carrier
	}
	return ""
}
func ship24Track(ctx context.Context, client *http.Client, key string, j packageProviderJob) (string, string, string, error) {
	// Stable client ID and identical request parameters make calls idempotent.
	// Tracking number changes produce a distinct ID rather than reusing a tracker.
	clientID := uuid.NewSHA1(j.ID, []byte(j.Carrier+":"+j.Number)).String()
	payload := map[string]any{"trackingNumber": j.Number, "clientTrackerId": clientID, "courierCode": []string{ship24Courier(j.Carrier)}, "settings": map[string]bool{"restrictTrackingToCourierCode": true}}
	b, err := json.Marshal(payload)
	if err != nil {
		return "", "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ship24Endpoint, bytes.NewReader(b))
	if err != nil {
		return "", "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return "", "", "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 201 {
		return "", "", "", errors.New("Ship24 request rejected; check API key, plan and quota")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if err != nil || len(raw) > 2<<20 {
		return "", "", "", errors.New("Invalid Ship24 response")
	}
	var result ship24Result
	if json.Unmarshal(raw, &result) != nil || len(result.Data.Trackings) != 1 {
		return "", "", "", errors.New("Ambiguous Ship24 response")
	}
	tracking := result.Data.Trackings[0]
	if tracking.Tracker.ClientID != clientID || !strings.EqualFold(tracking.Tracker.TrackingNumber, j.Number) {
		return "", "", "", errors.New("Ship24 response does not match shipment")
	}
	date := ""
	if estimate := tracking.Shipment.Delivery.Estimate; len(estimate) >= 10 {
		if d, e := time.Parse("2006-01-02", estimate[:10]); e == nil {
			date = d.Format("2006-01-02")
		}
	}
	window := ""
	from, to := tracking.Shipment.Delivery.Window.From, tracking.Shipment.Delivery.Window.To
	if len(from) >= 16 && len(to) >= 16 && from[:10] == to[:10] {
		if _, e := time.Parse("2006-01-02T15:04", from[:16]); e == nil {
			if _, e = time.Parse("2006-01-02T15:04", to[:16]); e == nil {
				window = from[11:16] + "–" + to[11:16] + " (provider time)"
				if date == "" {
					date = from[:10]
				}
			}
		}
	}
	return ship24Status(tracking.Shipment.Status), date, window, nil
}
func StartPackageProviderSync(ctx context.Context, db *pgxpool.Pool, master []byte) {
	s := &server{db: db, jwtSecret: master}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.processPackageProvider(ctx)
			}
		}
	}()
}
func (s *server) processPackageProvider(ctx context.Context) {
	c, err := s.loadPackageProvider(ctx)
	if err != nil || !c.Enabled {
		return
	}
	key, err := secrets.Open(s.jwtSecret, c.Sealed)
	if err != nil || key == "" {
		return
	}
	rows, err := s.db.Query(ctx, `WITH due AS (
 SELECT p.id FROM package_shipments p JOIN package_mail_preferences m ON m.owner_id=p.owner_id JOIN users u ON u.id=p.owner_id
 WHERE m.provider_tracking AND p.carrier IN ('ups','fedex','usps') AND p.carrier=ANY(m.carriers)
 AND NOT p.archived AND p.status!='delivered' AND (p.status_source!='manual' OR p.status='unknown')
 AND p.provider_next_scan<=now() AND u.active AND NOT u.is_child AND u.role!='restricted'
 AND COALESCE((SELECT value='true' FROM app_settings WHERE key='packages_enabled'),false)
 AND EXISTS(SELECT 1 FROM package_provider_config WHERE singleton AND enabled AND generation=$1)
 ORDER BY p.provider_next_scan LIMIT 2 FOR UPDATE OF p SKIP LOCKED
 ) UPDATE package_shipments p SET provider_next_scan=now()+interval '30 minutes' FROM due WHERE p.id=due.id
 RETURNING p.id,p.owner_id,p.carrier,p.tracking_number,p.updated_at`, c.Generation)
	if err != nil {
		return
	}
	jobs := []packageProviderJob{}
	for rows.Next() {
		var j packageProviderJob
		if rows.Scan(&j.ID, &j.Owner, &j.Carrier, &j.Number, &j.Updated) == nil {
			jobs = append(jobs, j)
		}
	}
	rows.Close()
	for _, j := range jobs {
		if ctx.Err() != nil {
			return
		}
		status, date, window, e := ship24Track(ctx, gmailHTTPClient(75*time.Second), key, j)
		if e != nil {
			_, _ = s.db.Exec(ctx, "UPDATE package_shipments SET provider_error='Tracking provider unavailable; will retry' WHERE id=$1 AND updated_at=$2", j.ID, j.Updated)
			continue
		}
		_ = s.applyPackageProvider(ctx, c, j, status, date, window)
	}
}
func (s *server) applyPackageProvider(ctx context.Context, c packageProviderConfig, j packageProviderJob, status, date, window string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var old, oldDate, source, oldWindow string
	err = tx.QueryRow(ctx, `SELECT p.status,COALESCE(p.expected_date::text,''),p.status_source,p.delivery_window FROM package_shipments p
 JOIN users u ON u.id=p.owner_id JOIN package_mail_preferences m ON m.owner_id=p.owner_id
 WHERE p.id=$1 AND p.updated_at=$2 AND NOT p.archived AND p.status!='delivered' AND m.provider_tracking AND p.carrier=ANY(m.carriers)
 AND (p.status_source!='manual' OR p.status='unknown') AND u.active AND NOT u.is_child AND u.role!='restricted'
 AND EXISTS(SELECT 1 FROM package_provider_config WHERE enabled AND generation=$3)
 AND COALESCE((SELECT value='true' FROM app_settings WHERE key='packages_enabled'),false) FOR UPDATE OF p`, j.ID, j.Updated, c.Generation).Scan(&old, &oldDate, &source, &oldWindow)
	if err != nil {
		return err
	}
	verified := status != ""
	if status == "" {
		status = old
	}
	if date == "" {
		date = oldDate
	}
	if window == "" && date == oldDate {
		window = oldWindow
	}
	if status == old && date == oldDate && window == oldWindow && (!verified || source == "provider") {
		_, err = tx.Exec(ctx, "UPDATE package_shipments SET provider_error='' WHERE id=$1", j.ID)
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	_, err = tx.Exec(ctx, `UPDATE package_shipments SET status=$2,expected_date=NULLIF($3,'')::date,status_source=CASE WHEN $4 THEN 'provider' ELSE status_source END,
 delivered_at=CASE WHEN $2='delivered' THEN now() ELSE delivered_at END,provider_error='',delivery_window=$5,updated_at=now() WHERE id=$1`, j.ID, status, date, verified, window)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO package_checkpoints(shipment_id,status,detail,source) VALUES($1,$2,'Ship24 tracking update','provider')", j.ID, status); err != nil {
		return err
	}
	if old != status {
		if err = packageNotify(ctx, tx, j.Owner, status, true); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
