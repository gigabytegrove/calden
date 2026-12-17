package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/gigabytegrove/calden/internal/recurrence"
)

func (s *server) createEventNotifications(
	ctx context.Context,
	tx pgx.Tx,
	eventID uuid.UUID,
	calendarID uuid.UUID,
	eventTitle string,
	assigneeIDs []uuid.UUID,
) error {
	recipients := map[uuid.UUID]bool{}
	kind := "event_assigned"
	message := "A new event was assigned to you."

	if len(assigneeIDs) > 0 {
		for _, userID := range assigneeIDs {
			if userID == uuid.Nil || recipients[userID] {
				continue
			}
			var permitted bool
            if err := tx.QueryRow(ctx, `SELECT EXISTS(
                SELECT 1 FROM users u
                LEFT JOIN calendar_permissions p ON p.user_id=u.id AND p.calendar_id=$2
                WHERE u.id=$1 AND u.active=true
                AND (u.role IN ('admin','planner') OR COALESCE(p.can_view,false)=true)
            )`, userID,calendarID).Scan(&permitted); err != nil {
                return err
            }
            if permitted {
				recipients[userID] = true
			}
		}
	} else {
		kind = "event_family"
		message = "A new event was added for everyone."
		rows, err := tx.Query(ctx, `SELECT u.id
			FROM users u
			LEFT JOIN calendar_permissions p
			  ON p.user_id=u.id AND p.calendar_id=$1
			WHERE u.active=true
			  AND (u.role IN ('admin','planner') OR COALESCE(p.can_view,false)=true)
			ORDER BY u.id`, calendarID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var userID uuid.UUID
			if err := rows.Scan(&userID); err != nil {
				return err
			}
			recipients[userID] = true
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}

	title := cleanText(strings.TrimSpace(eventTitle), 200)
	for userID := range recipients {
		if _, err := tx.Exec(ctx, `INSERT INTO notifications(user_id,event_id,kind,title,message)
			VALUES($1,$2,$3,$4,$5)`, userID, eventID, kind, title, message); err != nil {
			return err
		}
	}
	return nil
}

func (s *server) ensureBillReviewNotifications(ctx context.Context, userID uuid.UUID, role string) {
	timezone := "UTC"
	_ = s.db.QueryRow(ctx, `SELECT value FROM app_settings WHERE key='timezone'`).Scan(&timezone)
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	windowFrom := now.AddDate(0, 0, -3)
	windowTo := now.AddDate(0, 0, 1)

	rows, err := s.db.Query(ctx, `SELECT
		e.id,e.title,e.starts_at,e.ends_at,e.all_day,
		er.frequency,er.interval_value,er.weekdays,er.until_at,er.occurrence_count,COALESCE(er.raw_rule,'')
		FROM events e
		JOIN calendars c ON c.id=e.calendar_id
		LEFT JOIN calendar_permissions p ON p.calendar_id=c.id AND p.user_id=$1
		LEFT JOIN bill_event_details b ON b.event_id=e.id
		LEFT JOIN event_recurrence er ON er.event_id=e.id
		WHERE e.recurrence_parent_id IS NULL
		  AND c.calendar_type='bill_pay'
		  AND ($2 IN ('admin','planner') OR COALESCE(p.can_view,false)=true)
		  AND (b.payer_user_id IS NULL OR b.payer_user_id=$1)
		  AND e.starts_at < $4
		  AND (er.event_id IS NOT NULL OR e.ends_at > $3)
		  AND (er.until_at IS NULL OR er.until_at >= $3)
		ORDER BY e.starts_at`, userID, role, windowFrom, windowTo)
	if err != nil {
		return
	}
	defer rows.Close()

	for rows.Next() {
		var eventID uuid.UUID
		var title string
		var startsAt, endsAt time.Time
		var allDay bool
		var frequency *string
		var interval *int
		var weekdaysRaw []byte
		var until *time.Time
		var count *int
		var rawRule string
		if rows.Scan(
			&eventID, &title, &startsAt, &endsAt, &allDay,
			&frequency, &interval, &weekdaysRaw, &until, &count, &rawRule,
		) != nil {
			continue
		}

		var rule *recurrence.Rule
		if frequency != nil && interval != nil {
			weekdays := []int{}
			if len(weekdaysRaw) > 0 {
				_ = json.Unmarshal(weekdaysRaw, &weekdays)
			}
			rule = recurrence.Normalize(&recurrence.Rule{
				Frequency: *frequency, Interval: *interval, Weekdays: weekdays,
				Until: until, OccurrenceCount: count, Raw: rawRule,
			}, startsAt)
		}

		for _, occurrence := range recurrence.Expand(startsAt, endsAt, rule, windowFrom, windowTo, 32) {
			var excepted bool
			if rule != nil {
				_ = s.db.QueryRow(ctx, `SELECT EXISTS(
					SELECT 1 FROM event_occurrence_exceptions
					WHERE event_id=$1 AND original_start=$2
				)`, eventID, occurrence.Start).Scan(&excepted)
			}
			if excepted {
				continue
			}

			occurrenceLocal := occurrence.Start.In(loc)
			promptAt := occurrenceLocal
			if allDay {
				// All-day values represent calendar dates, not UTC instants. Rebuild
				// the stored date in the household timezone so midnight UTC does not
				// move the review prompt to the previous local day.
				year, month, day := occurrence.Start.Date()
				promptAt = time.Date(year, month, day, 20, 0, 0, 0, loc)
			}
			if now.Before(promptAt) {
				continue
			}

			details := s.eventBillPayment(ctx, eventID, occurrence.Start)
			if details.Status == "cleared" || details.Status == "no_balance" {
				_, _ = s.db.Exec(ctx, `DELETE FROM notifications
					WHERE user_id=$1 AND event_id=$2 AND kind='bill_review' AND occurrence_start=$3`,
					userID, eventID, occurrence.Start)
				continue
			}
			message := "Confirm the autopay came out and record the payment."
			if details.Status == "allocated" {
				message = "Funds are allocated. Confirm the autopay came out and record the payment."
			} else if details.Status == "partial" {
				message = "A partial payment is recorded. Confirm the remaining payment activity."
			} else if details.Status == "paid" {
				message = "Payment is recorded. Confirm it cleared the bill-pay account."
			}
			_, _ = s.db.Exec(ctx, `INSERT INTO notifications(
					user_id,event_id,kind,title,message,occurrence_start
				) VALUES($1,$2,'bill_review',$3,$4,$5)
				ON CONFLICT (user_id,event_id,kind,occurrence_start)
				WHERE kind='bill_review' AND occurrence_start IS NOT NULL
				DO UPDATE SET
					title=EXCLUDED.title,
					message=EXCLUDED.message,
					dismissed_at=CASE WHEN notifications.message IS DISTINCT FROM EXCLUDED.message THEN NULL ELSE notifications.dismissed_at END,
					read_at=CASE
						WHEN notifications.message IS DISTINCT FROM EXCLUDED.message THEN NULL
						ELSE notifications.read_at
					END,
					created_at=CASE
						WHEN notifications.message IS DISTINCT FROM EXCLUDED.message THEN now()
						ELSE notifications.created_at
					END`,
				userID, eventID, cleanText(strings.TrimSpace(title), 200), message, occurrence.Start)
		}
	}
}

func (s *server) listNotifications(w http.ResponseWriter, r *http.Request) {
	a := currentActor(r)
	if !a.IsChild{s.ensureBillReviewNotifications(r.Context(), a.ID, a.Role)}
	limit := 100
	rows, err := s.db.Query(r.Context(), `SELECT n.id,n.event_id,n.kind,n.title,n.message,n.read_at,n.created_at,n.occurrence_start,
		e.starts_at,e.ends_at,e.all_day,COALESCE(n.calendar_id,c.id),c.name,c.color,
        n.care_item_id,cs.kind,cs.id
		FROM notifications n
		LEFT JOIN events e ON e.id=n.event_id
		LEFT JOIN calendars c ON c.id=COALESCE(n.calendar_id,e.calendar_id)
        LEFT JOIN family_care_items ci ON ci.id=n.care_item_id
        LEFT JOIN family_care_subjects cs ON cs.id=ci.subject_id
        LEFT JOIN calendar_permissions p ON p.calendar_id=c.id AND p.user_id=$1
		WHERE n.user_id=$1 AND n.dismissed_at IS NULL
          AND (c.id IS NULL OR $3 IN ('admin','planner') OR COALESCE(p.can_view,false)=true)
          AND (NOT $4 OR c.id IS NULL OR c.calendar_type<>'bill_pay')
          AND ($5 OR c.id IS NULL)
          AND (NOT $4 OR n.kind<>'bill_review')
          AND (n.kind<>'package_update' OR COALESCE((SELECT value='true' FROM app_settings WHERE key='packages_enabled'),false))
          AND (n.kind NOT IN ('care_due','care_advance') OR calden_can_view_care_notification(n.care_item_id,n.user_id))
		ORDER BY n.created_at DESC
		LIMIT $2`, a.ID, limit,a.Role,a.IsChild,!a.IsChild||childModuleAllowed(a.ChildModules,"calendar"))
	if err != nil {
		writeError(w, 500, "Could not load notifications")
		return
	}
	defer rows.Close()

	items := []map[string]any{}
	for rows.Next() {
		var id uuid.UUID
		var eventID *uuid.UUID
		var kind, title, message string
		var readAt *time.Time
		var createdAt time.Time
		var occurrenceStart *time.Time
		var startsAt, endsAt *time.Time
		var allDay *bool
		var calendarID *uuid.UUID
		var calendarName, calendarColor *string
        var careItemID, careSubjectID *uuid.UUID
        var careKind *string
		if err := rows.Scan(
			&id, &eventID, &kind, &title, &message, &readAt, &createdAt, &occurrenceStart,
			&startsAt, &endsAt, &allDay, &calendarID, &calendarName, &calendarColor,
            &careItemID, &careKind, &careSubjectID,
		); err != nil {
			continue
		}
		items = append(items, map[string]any{
			"id": id, "event_id": eventID, "kind": kind, "title": title, "message": message,
			"read_at": readAt, "created_at": createdAt, "occurrence_start": occurrenceStart,
			"starts_at": startsAt, "ends_at": endsAt, "all_day": allDay,
			"calendar_id": calendarID, "calendar_name": calendarName, "calendar_color": calendarColor,
            "care_item_id": careItemID, "care_kind": careKind, "care_subject_id": careSubjectID,
		})
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "Could not finish loading notifications")
		return
	}
	var unread int
	if err := s.db.QueryRow(r.Context(), `SELECT count(*) FROM notifications n
       LEFT JOIN events e ON e.id=n.event_id
       LEFT JOIN calendars c ON c.id=COALESCE(n.calendar_id,e.calendar_id)
       LEFT JOIN calendar_permissions p ON p.calendar_id=c.id AND p.user_id=$1
       WHERE n.user_id=$1 AND n.read_at IS NULL AND n.dismissed_at IS NULL
       AND (c.id IS NULL OR $2 IN ('admin','planner') OR COALESCE(p.can_view,false)=true)
       AND (NOT $3 OR c.id IS NULL OR c.calendar_type<>'bill_pay')
       AND ($4 OR c.id IS NULL)
       AND (NOT $3 OR n.kind<>'bill_review')
       AND (n.kind<>'package_update' OR COALESCE((SELECT value='true' FROM app_settings WHERE key='packages_enabled'),false))
          AND (n.kind NOT IN ('care_due','care_advance') OR calden_can_view_care_notification(n.care_item_id,n.user_id))`, a.ID,a.Role,a.IsChild,!a.IsChild||childModuleAllowed(a.ChildModules,"calendar")).Scan(&unread); err != nil {
		writeError(w, 500, "Could not count unread notifications")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "unread": unread})
}

func (s *server) markNotificationRead(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, 400, "Invalid notification")
		return
	}
	tag, err := s.db.Exec(r.Context(), `UPDATE notifications
		SET read_at=COALESCE(read_at,now())
		WHERE id=$1 AND user_id=$2`, id, currentActor(r).ID)
	if err != nil {
		writeError(w, 500, "Could not update notification")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, 404, "Notification not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) markAllNotificationsRead(w http.ResponseWriter, r *http.Request) {
	if _, err := s.db.Exec(r.Context(), `UPDATE notifications
		SET read_at=COALESCE(read_at,now())
		WHERE user_id=$1 AND read_at IS NULL`, currentActor(r).ID); err != nil {
		writeError(w, 500, "Could not update notifications")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) dismissNotification(w http.ResponseWriter, r *http.Request) {
  id, err := uuid.Parse(r.PathValue("id"))
  if err != nil {writeError(w, http.StatusBadRequest, "Invalid notification"); return}
  tag, err := s.db.Exec(r.Context(), `UPDATE notifications SET dismissed_at=now()
    WHERE id=$1 AND user_id=$2 AND dismissed_at IS NULL`, id, currentActor(r).ID)
  if err != nil {writeError(w, 500, "Could not dismiss notification"); return}
  if tag.RowsAffected()==0 {writeError(w, 404, "Notification not found"); return}
  w.WriteHeader(http.StatusNoContent)
}
