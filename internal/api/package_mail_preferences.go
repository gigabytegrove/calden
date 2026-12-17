package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/gigabytegrove/calden/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type packageMailPreferences struct {
	Carriers         []string `json:"carriers"`
	MailPreviews     bool     `json:"mail_previews"`
	ProviderTracking bool     `json:"provider_tracking"`
	DeliveryPhotos   bool     `json:"delivery_photos"`
	MonitaAlerts     bool     `json:"monita_alerts"`
}

func (p packageMailPreferences) includes(carrier string) bool {
	for _, c := range p.Carriers {
		if c == carrier {
			return true
		}
	}
	return false
}
func loadPackageMailPreferences(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, owner uuid.UUID) (packageMailPreferences, error) {
	p := packageMailPreferences{Carriers: []string{"ups", "fedex", "usps", "amazon"}}
	err := db.QueryRow(ctx, "SELECT carriers,mail_previews,provider_tracking,delivery_photos,monita_alerts FROM package_mail_preferences WHERE owner_id=$1", owner).Scan(&p.Carriers, &p.MailPreviews, &p.ProviderTracking, &p.DeliveryPhotos, &p.MonitaAlerts)
	if errors.Is(err, pgx.ErrNoRows) {
		return packageMailPreferences{Carriers: []string{"ups", "fedex", "usps", "amazon"}}, nil
	}
	return p, err
}
func (s *server) getPackageMailPreferences(w http.ResponseWriter, r *http.Request) {
	if !s.requirePackages(w, r) {
		return
	}
	if !packageCanWrite(r) {
		writeError(w, 403, "Not permitted")
		return
	}
	p, e := loadPackageMailPreferences(r.Context(), s.db, currentActor(r).ID)
	if e != nil {
		writeError(w, 500, "Could not load discovery settings")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, p)
}
func (s *server) savePackageMailPreferences(w http.ResponseWriter, r *http.Request) {
	if !s.requirePackages(w, r) {
		return
	}
	if !packageCanWrite(r) {
		writeError(w, 403, "Not permitted")
		return
	}
	var p packageMailPreferences
	if decode(r, &p) != nil || p.Carriers == nil || len(p.Carriers) > 4 {
		writeError(w, 400, "Choose supported carriers")
		return
	}
	seen := map[string]bool{}
	for _, c := range p.Carriers {
		if !validPackageCarrier(c) || c == "other" || seen[c] {
			writeError(w, 400, "Choose supported carriers")
			return
		}
		seen[c] = true
	}
	if p.MailPreviews && !seen["usps"] {
		writeError(w, 400, "Enable USPS before enabling mail previews")
		return
	}
	tx, e := s.db.Begin(r.Context())
	if e != nil {
		writeError(w, 500, "Could not save discovery settings")
		return
	}
	defer tx.Rollback(r.Context())
	_, e = tx.Exec(r.Context(), "SELECT id FROM users WHERE id=$1 FOR NO KEY UPDATE", currentActor(r).ID)
	if e != nil {
		writeError(w, 500, "Could not save discovery settings")
		return
	}
	_, e = tx.Exec(r.Context(), `INSERT INTO package_mail_preferences(owner_id,carriers,mail_previews,provider_tracking,delivery_photos,monita_alerts) VALUES($1,$2,$3,$4,$5,$6)
 ON CONFLICT(owner_id) DO UPDATE SET carriers=EXCLUDED.carriers,mail_previews=EXCLUDED.mail_previews,provider_tracking=EXCLUDED.provider_tracking,delivery_photos=EXCLUDED.delivery_photos,monita_alerts=EXCLUDED.monita_alerts`, currentActor(r).ID, p.Carriers, p.MailPreviews, p.ProviderTracking, p.DeliveryPhotos, p.MonitaAlerts)
	if e != nil {
		writeError(w, 500, "Could not save discovery settings")
		return
	}
	if !p.MailPreviews {
		if _, e = tx.Exec(r.Context(), "DELETE FROM package_mail_previews WHERE owner_id=$1", currentActor(r).ID); e != nil {
			writeError(w, 500, "Could not clear previews")
			return
		}
	}
	if !p.DeliveryPhotos {
		if _, e = tx.Exec(r.Context(), "DELETE FROM package_delivery_photos WHERE shipment_id IN (SELECT id FROM package_shipments WHERE owner_id=$1)", currentActor(r).ID); e != nil {
			writeError(w, 500, "Could not clear delivery images")
			return
		}
	}
	if !p.MonitaAlerts {
		if _, e = tx.Exec(r.Context(), "DELETE FROM package_monita_outbox WHERE owner_id=$1 AND attempted_at IS NULL", currentActor(r).ID); e != nil {
			writeError(w, 500, "Could not cancel pending alerts")
			return
		}
	}
	if e = tx.Commit(r.Context()); e != nil {
		writeError(w, 500, "Could not save discovery settings")
		return
	}
	writeJSON(w, 200, p)
}
func (s *server) listPackageMailPreviews(w http.ResponseWriter, r *http.Request) {
	if !s.requirePackages(w, r) {
		return
	}
	if !packageCanWrite(r) {
		writeError(w, 403, "Not permitted")
		return
	}
	rows, e := s.db.Query(r.Context(), `SELECT id,digest_date::text FROM package_mail_previews WHERE owner_id=$1 AND digest_date>=CURRENT_DATE-30 AND EXISTS(SELECT 1 FROM package_mail_preferences WHERE owner_id=$1 AND mail_previews) ORDER BY digest_date DESC,created_at,id LIMIT 310`, currentActor(r).ID)
	if e != nil {
		writeError(w, 500, "Could not load mail previews")
		return
	}
	defer rows.Close()
	type preview struct {
		ID   uuid.UUID `json:"id"`
		Date string    `json:"date"`
	}
	items := []preview{}
	for rows.Next() {
		var p preview
		if rows.Scan(&p.ID, &p.Date) != nil {
			writeError(w, 500, "Could not load mail previews")
			return
		}
		items = append(items, p)
	}
	if rows.Err() != nil {
		writeError(w, 500, "Could not load mail previews")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"items": items})
}
func (s *server) getPackageMailPreview(w http.ResponseWriter, r *http.Request) {
	if !s.requirePackages(w, r) {
		return
	}
	if !packageCanWrite(r) {
		writeError(w, 403, "Not permitted")
		return
	}
	id, e := uuid.Parse(r.PathValue("id"))
	if e != nil {
		writeError(w, 400, "Invalid preview")
		return
	}
	var sealed string
	e = s.db.QueryRow(r.Context(), "SELECT sealed_image FROM package_mail_previews WHERE id=$1 AND owner_id=$2 AND digest_date>=CURRENT_DATE-30 AND EXISTS(SELECT 1 FROM package_mail_preferences WHERE owner_id=$2 AND mail_previews)", id, currentActor(r).ID).Scan(&sealed)
	if errors.Is(e, pgx.ErrNoRows) {
		writeError(w, 404, "Preview not found")
		return
	}
	if e != nil {
		writeError(w, 500, "Could not load preview")
		return
	}
	data, e := secrets.Open(s.jwtSecret, sealed)
	if e != nil {
		writeError(w, 500, "Could not decrypt preview")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]string{"jpeg_base64": data})
}
func (s *server) clearPackageMailPreviews(w http.ResponseWriter, r *http.Request) {
	if !s.requirePackages(w, r) {
		return
	}
	if !packageCanWrite(r) {
		writeError(w, 403, "Not permitted")
		return
	}
	if _, e := s.db.Exec(r.Context(), "DELETE FROM package_mail_previews WHERE owner_id=$1", currentActor(r).ID); e != nil {
		writeError(w, 500, "Could not delete previews")
		return
	}
	w.WriteHeader(204)
}
