package api

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Optional best-effort delivery. Mark before submission to avoid duplicate
// channel alerts after a crash or an ambiguous network failure.
func StartPackageMonitaSync(ctx context.Context, db *pgxpool.Pool, master []byte) {
	s := &server{db: db, jwtSecret: master}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.processPackageMonita(ctx)
			}
		}
	}()
}
func (s *server) processPackageMonita(ctx context.Context) {
	_, _ = s.db.Exec(ctx, "DELETE FROM package_monita_outbox WHERE created_at<now()-interval '7 days'")
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost/", nil)
	cfg, e := s.loadMonitaSettings(req)
	if e != nil || !cfg.Enabled {
		return
	}
	for i := 0; i < 5 && ctx.Err() == nil; i++ {
		var id uuid.UUID
		var title, message string
		e = s.db.QueryRow(ctx, `WITH due AS(
  SELECT o.id FROM package_monita_outbox o JOIN package_mail_preferences m ON m.owner_id=o.owner_id
  JOIN users u ON u.id=o.owner_id
  WHERE o.attempted_at IS NULL AND o.created_at>now()-interval '24 hours' AND m.monita_alerts
  AND u.active AND NOT u.is_child AND u.role!='restricted'
  AND COALESCE((SELECT enabled_kinds @> ARRAY['package_update']::text[] FROM member_notification_preferences WHERE user_id=u.id),true)
  AND COALESCE((SELECT value='true' FROM app_settings WHERE key='packages_enabled'),false)
  ORDER BY o.created_at LIMIT 1 FOR UPDATE OF o SKIP LOCKED
  ) UPDATE package_monita_outbox o SET attempted_at=now(),outcome='uncertain' FROM due WHERE o.id=due.id RETURNING o.id,o.title,o.message`).Scan(&id, &title, &message)
		if e != nil {
			return
		}
		outcome := "sent"
		if sendMonita(cfg, title, message) != nil {
			outcome = "failed_or_uncertain"
		}
		_, _ = s.db.Exec(ctx, "UPDATE package_monita_outbox SET outcome=$2 WHERE id=$1", id, outcome)
	}
}
