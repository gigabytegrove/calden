package api

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func packageNotify(ctx context.Context, tx pgx.Tx, owner uuid.UUID, status string, verified bool) error {
	var title string
	switch status {
	case "out_for_delivery":
		title = "Package out for delivery"
	case "delivered":
		title = "Package delivered"
	case "exception":
		title = "Package delivery exception"
	default:
		return nil
	}
	message := "Open Packages to see the latest email update (not carrier verified)."
	if verified {
		message = "Open Packages to see the latest tracking provider update."
	}
	_, err := tx.Exec(ctx, `INSERT INTO notifications(user_id,kind,title,message)
 SELECT $1,'package_update',$2,$3 WHERE EXISTS (SELECT 1 FROM users WHERE id=$1 AND active AND NOT is_child AND role!='restricted')
 AND COALESCE((SELECT enabled_kinds @> ARRAY['package_update']::text[] FROM member_notification_preferences WHERE user_id=$1),true)`, owner, title, message)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO package_monita_outbox(owner_id,title,message)
 SELECT $1,$2,$3 WHERE EXISTS (SELECT 1 FROM package_mail_preferences WHERE owner_id=$1 AND monita_alerts)
 AND EXISTS (SELECT 1 FROM integrations WHERE kind='monita' AND enabled)
 AND COALESCE((SELECT enabled_kinds @> ARRAY['package_update']::text[] FROM member_notification_preferences WHERE user_id=$1),true)`, owner, title, message)
	return err
}
