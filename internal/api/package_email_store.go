package api

import (
	"context"
	"encoding/base64"
	"errors"

	"github.com/gigabytegrove/calden/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type packageImportResult struct{ Created, Skipped, Found, Updated, Images int }

func (s *server) storePackageMailRaw(ctx context.Context, owner uuid.UUID, raw string) (packageImportResult, error) {
	return s.storePackageMail(ctx, owner, raw, nil, nil, nil)
}
func (s *server) storePackageMailRawScoped(ctx context.Context, owner uuid.UUID, raw string, microsoftScan *uuid.UUID) (packageImportResult, error) {
	return s.storePackageMail(ctx, owner, raw, microsoftScan, nil, nil)
}
func (s *server) storePackageIMAPMail(ctx context.Context, job packageMailboxJob, raw string) (packageImportResult, error) {
	return s.storePackageMail(ctx, job.OwnerID, raw, nil, &job, nil)
}
func (s *server) storePackageMail(ctx context.Context, owner uuid.UUID, raw string, microsoftScan *uuid.UUID, imapJob *packageMailboxJob, gmailScan *uuid.UUID) (packageImportResult, error) {
	out := packageImportResult{}
	subject, found, err := extractEmailPackages(raw)
	if err != nil {
		return out, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	var active bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND active AND NOT is_child AND role!='restricted')
 AND COALESCE((SELECT value='true' FROM app_settings WHERE key='packages_enabled'),false)`, owner).Scan(&active); err != nil || !active {
		return out, err
	}
	if microsoftScan != nil {
		var checked uuid.UUID
		if err = tx.QueryRow(ctx, "SELECT owner_id FROM microsoft_mail_connections WHERE owner_id=$1 AND scan_token=$2 AND enabled FOR SHARE", owner, *microsoftScan).Scan(&checked); err != nil {
			return out, err
		}
	}
	if gmailScan != nil {
		var checked uuid.UUID
		if err = tx.QueryRow(ctx, "SELECT owner_id FROM gmail_mail_connections WHERE owner_id=$1 AND scan_token=$2 AND enabled FOR SHARE", owner, *gmailScan).Scan(&checked); err != nil {
			return out, err
		}
	}
	if imapJob != nil {
		var checked uuid.UUID
		if err = tx.QueryRow(ctx, "SELECT owner_id FROM package_mailboxes WHERE owner_id=$1 AND hostname=$2 AND username=$3 AND encrypted_password=$4 AND enabled FOR SHARE", owner, imapJob.Hostname, imapJob.Username, imapJob.EncryptedPassword).Scan(&checked); err != nil {
			return out, err
		}
	}
	// Serialize preference changes with mail ingestion before touching shipment rows.
	if _, err = tx.Exec(ctx, "SELECT id FROM users WHERE id=$1 FOR NO KEY UPDATE", owner); err != nil {
		return out, err
	}
	prefs, err := loadPackageMailPreferences(ctx, tx, owner)
	if err != nil {
		return out, err
	}
	observation := observePackageMail(raw, found, prefs.MailPreviews && prefs.includes("usps"), prefs.DeliveryPhotos)
	expectedDate := ""
	if len(found) == 1 && observation.DigestDate == "" {
		expectedDate = extractPackageEstimatedDate(raw)
	}
	for _, p := range found {
		if !prefs.includes(p.Carrier) || !packageTrackingPattern.MatchString(p.TrackingNumber) {
			continue
		}
		out.Found++
		status := "unknown"
		if p.Carrier == observation.Carrier && observation.Status != "" {
			status = observation.Status
		}
		var id uuid.UUID
		e := tx.QueryRow(ctx, `INSERT INTO package_shipments(owner_id,label,carrier,tracking_number,status,status_source,expected_date,email_observed_at,delivered_at,sender_name,delivery_window)
   VALUES($1,$2,$3,$4,$5,'email',NULLIF($6,'')::date,$7::timestamptz,CASE WHEN $5='delivered' THEN $7::timestamptz ELSE NULL END,$8,$9)
   ON CONFLICT DO NOTHING RETURNING id`, owner, subject, p.Carrier, p.TrackingNumber, status, expectedDate, nullablePackageTime(observation), observation.Sender, observation.Window).Scan(&id)
		detail := "Imported from email; not carrier verified"
		statusChanged := true
		if errors.Is(e, pgx.ErrNoRows) {
			// Only newer single-shipment carrier notifications can modify
			// email-maintained records. Manual/provider and archived records are protected.
			if p.Carrier != observation.Carrier || observation.Observed.IsZero() || (observation.Status == "" && observation.Date == "" && observation.Window == "") {
				out.Skipped++
				continue
			}
			var oldStatus, oldDate, oldWindow string
			e = tx.QueryRow(ctx, `SELECT id,status,COALESCE(expected_date::text,''),delivery_window FROM package_shipments
            WHERE owner_id=$1 AND carrier=$2 AND upper(tracking_number)=$3 AND NOT archived AND status_source='email'
            AND status!='delivered' AND (email_observed_at IS NULL OR email_observed_at<$4) FOR UPDATE`, owner, p.Carrier, p.TrackingNumber, observation.Observed).Scan(&id, &oldStatus, &oldDate, &oldWindow)
			if errors.Is(e, pgx.ErrNoRows) {
				out.Skipped++
				continue
			}
			if e != nil {
				return out, e
			}
			status = oldStatus
			if observation.Status != "" {
				status = observation.Status
			}
			newDate := oldDate
			if observation.Date != "" {
				newDate = observation.Date
			}
			statusChanged = status != oldStatus
			newWindow := oldWindow
			if observation.Window != "" {
				newWindow = observation.Window
			} else if newDate != oldDate {
				newWindow = ""
			}
			changed := statusChanged || newDate != oldDate || newWindow != oldWindow
			_, e = tx.Exec(ctx, `UPDATE package_shipments SET status=$2,expected_date=NULLIF($3,'')::date,
            delivered_at=CASE WHEN $2='delivered' THEN COALESCE(delivered_at,$4::timestamptz) ELSE delivered_at END,
            email_observed_at=$4::timestamptz,delivery_window=$6,updated_at=CASE WHEN $5 THEN now() ELSE updated_at END WHERE id=$1`, id, status, newDate, observation.Observed, changed, newWindow)
			if e != nil {
				return out, e
			}
			if !changed {
				out.Skipped++
				continue
			}

			out.Updated++
			detail = "Updated from newer shipping email; not carrier verified"
		} else if e != nil {
			return out, e
		} else {
			out.Created++
		}
		_, e = tx.Exec(ctx, "INSERT INTO package_checkpoints(shipment_id,status,detail,source) VALUES($1,$2,$3,'email')", id, status, detail)
		if e != nil {
			return out, e
		}
		if statusChanged && (status == "delivered" || status == "out_for_delivery" || status == "exception") {
			if e = packageNotify(ctx, tx, owner, status, false); e != nil {
				return out, e
			}
		}
	}
	if len(observation.Photos) > 0 && len(found) == 1 && prefs.includes(found[0].Carrier) {
		var shipment uuid.UUID
		e := tx.QueryRow(ctx, "SELECT id FROM package_shipments WHERE owner_id=$1 AND carrier=$2 AND upper(tracking_number)=$3 AND NOT archived FOR UPDATE", owner, found[0].Carrier, found[0].TrackingNumber).Scan(&shipment)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
		if e == nil {
			for _, data := range observation.Photos {
				sealed, e := secrets.Seal(s.jwtSecret, base64.StdEncoding.EncodeToString(data))
				if e != nil {
					return out, e
				}
				tag, e := tx.Exec(ctx, `INSERT INTO package_delivery_photos(shipment_id,observed_date,image_hash,sealed_image)
      SELECT $1,$2::date,$3,$4 WHERE (SELECT count(*) FROM package_delivery_photos WHERE shipment_id=$1)<10 ON CONFLICT DO NOTHING`, shipment, observation.Observed.Format("2006-01-02"), packagePreviewHash(data), sealed)
				if e != nil {
					return out, e
				}
				out.Images += int(tag.RowsAffected())
			}
		}
	}
	if len(observation.Images) > 0 {
		out.Found++
		// Serialize per-owner image storage and keep the retained digest history bounded.
		if _, err = tx.Exec(ctx, "SELECT id FROM users WHERE id=$1 FOR NO KEY UPDATE", owner); err != nil {
			return out, err
		}
		var stillEnabled bool
		if err = tx.QueryRow(ctx, "SELECT COALESCE((SELECT mail_previews FROM package_mail_preferences WHERE owner_id=$1),false)", owner).Scan(&stillEnabled); err != nil {
			return out, err
		}
		if !stillEnabled {
			observation.Images = nil
		}
		if _, err = tx.Exec(ctx, "DELETE FROM package_mail_previews WHERE owner_id=$1 AND digest_date < CURRENT_DATE-30", owner); err != nil {
			return out, err
		}
		for _, data := range observation.Images {
			sealed, e := secrets.Seal(s.jwtSecret, base64.StdEncoding.EncodeToString(data))
			if e != nil {
				return out, e
			}
			tag, e := tx.Exec(ctx, `INSERT INTO package_mail_previews(owner_id,digest_date,image_hash,sealed_image)
   SELECT $1,$2::date,$3,$4 WHERE (SELECT count(*) FROM package_mail_previews WHERE owner_id=$1 AND digest_date=$2::date)<10
   ON CONFLICT DO NOTHING`, owner, observation.DigestDate, packagePreviewHash(data), sealed)
			if e != nil {
				return out, e
			}
			out.Images += int(tag.RowsAffected())
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	return out, nil
}
func nullablePackageTime(o packageMailObservation) any {
	if o.Observed.IsZero() || (o.Status == "" && o.Date == "" && o.Window == "") {
		return nil
	}
	return o.Observed
}
