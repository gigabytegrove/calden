package api

import (
	"errors"
	"net/http"

	"github.com/gigabytegrove/calden/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *server) listPackageDeliveryPhotos(w http.ResponseWriter, r *http.Request) {
	if !s.requirePackages(w, r) {
		return
	}
	if !packageCanWrite(r) {
		writeError(w, 403, "Not permitted")
		return
	}
	id, e := uuid.Parse(r.PathValue("id"))
	if e != nil {
		writeError(w, 400, "Invalid package")
		return
	}
	rows, e := s.db.Query(r.Context(), `SELECT p.id,p.observed_date::text FROM package_delivery_photos p JOIN package_shipments s ON s.id=p.shipment_id
  JOIN package_mail_preferences m ON m.owner_id=s.owner_id AND m.delivery_photos
  WHERE s.id=$1 AND s.owner_id=$2 AND p.observed_date>=CURRENT_DATE-30 ORDER BY p.created_at,p.id LIMIT 10`, id, currentActor(r).ID)
	if e != nil {
		writeError(w, 500, "Could not load delivery images")
		return
	}
	defer rows.Close()
	type item struct {
		ID   uuid.UUID `json:"id"`
		Date string    `json:"date"`
	}
	items := []item{}
	for rows.Next() {
		var p item
		if rows.Scan(&p.ID, &p.Date) != nil {
			writeError(w, 500, "Could not load delivery images")
			return
		}
		items = append(items, p)
	}
	if rows.Err() != nil {
		writeError(w, 500, "Could not load delivery images")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"items": items})
}
func (s *server) getPackageDeliveryPhoto(w http.ResponseWriter, r *http.Request) {
	if !s.requirePackages(w, r) {
		return
	}
	if !packageCanWrite(r) {
		writeError(w, 403, "Not permitted")
		return
	}
	id, e := uuid.Parse(r.PathValue("id"))
	if e != nil {
		writeError(w, 400, "Invalid package")
		return
	}
	photo, e := uuid.Parse(r.PathValue("photo"))
	if e != nil {
		writeError(w, 400, "Invalid delivery image")
		return
	}
	var sealed string
	e = s.db.QueryRow(r.Context(), `SELECT p.sealed_image FROM package_delivery_photos p JOIN package_shipments s ON s.id=p.shipment_id
 JOIN package_mail_preferences m ON m.owner_id=s.owner_id AND m.delivery_photos
 WHERE s.id=$1 AND p.id=$2 AND s.owner_id=$3 AND p.observed_date>=CURRENT_DATE-30`, id, photo, currentActor(r).ID).Scan(&sealed)
	if errors.Is(e, pgx.ErrNoRows) {
		writeError(w, 404, "Delivery image not found")
		return
	}
	if e != nil {
		writeError(w, 500, "Could not load delivery image")
		return
	}
	data, e := secrets.Open(s.jwtSecret, sealed)
	if e != nil {
		writeError(w, 500, "Could not decrypt delivery image")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]string{"jpeg_base64": data})
}
