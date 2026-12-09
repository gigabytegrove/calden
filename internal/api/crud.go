package api

import (
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/gigabytegrove/calden/internal/recurrence"
)

type eventInput struct {
	CalendarID  uuid.UUID   `json:"calendar_id"`
	CategoryID  *uuid.UUID  `json:"category_id,omitempty"`
	Title       string      `json:"title"`
	Notes       string      `json:"notes"`
	Location    string      `json:"location"`
	StartsAt    time.Time   `json:"starts_at"`
	EndsAt      time.Time   `json:"ends_at"`
	AllDay      bool        `json:"all_day"`
	RequestConfirmation *bool `json:"request_confirmation,omitempty"`
	AssigneeIDs          []uuid.UUID      `json:"assignee_ids"`
	BillAmount           *float64         `json:"bill_amount,omitempty"`
	BillAmountIsEstimate bool             `json:"bill_amount_is_estimate,omitempty"`
	BillPayerUserID      *uuid.UUID       `json:"bill_payer_user_id,omitempty"`
	Recurrence           *recurrence.Rule `json:"recurrence,omitempty"`
	Reminders   []struct {
		Kind          string `json:"kind"`
		Provider      string `json:"provider"`
		MinutesBefore int    `json:"minutes_before"`
		Destination   string `json:"destination"`
		RecipientUserID *uuid.UUID `json:"recipient_user_id,omitempty"`
	} `json:"reminders"`
}

func (s *server) canEditCalendar(r *http.Request, calendarID uuid.UUID) bool {
    var subscribed bool
    if err:=s.db.QueryRow(r.Context(),"SELECT EXISTS(SELECT 1 FROM calendar_subscriptions WHERE calendar_id=$1)",calendarID).Scan(&subscribed);err!=nil||subscribed{return false}
	a := currentActor(r)
	if a.Role == "admin" || a.Role == "planner" {
		return true
	}
	var allowed bool
	_ = s.db.QueryRow(r.Context(), `SELECT COALESCE(can_edit,false) FROM calendar_permissions WHERE calendar_id=$1 AND user_id=$2`, calendarID, a.ID).Scan(&allowed)
	return allowed
}

func validateEventInput(in eventInput) string {
	if strings.TrimSpace(in.Title) == "" {
		return "Event name is required"
	}
	if in.CalendarID == uuid.Nil {
		return "Choose a calendar"
	}
	if in.StartsAt.IsZero() || in.EndsAt.IsZero() || in.EndsAt.Before(in.StartsAt) {
		return "Check the event date and time"
	}
	if in.BillAmount != nil {
		if math.IsNaN(*in.BillAmount) || math.IsInf(*in.BillAmount, 0) || *in.BillAmount < 0 || *in.BillAmount > 9999999999.99 {
			return "Check the bill amount"
		}
	}
	if in.Recurrence != nil {
		in.Recurrence = recurrence.Normalize(in.Recurrence, in.StartsAt)
		if err := recurrence.Validate(in.Recurrence); err != nil {
			return err.Error()
		}
		if in.Recurrence.Until != nil && in.Recurrence.Until.Before(in.StartsAt) {
			return "Repeat end date must be after the event starts"
		}
	}
	for _, rm := range in.Reminders {
		if rm.Kind != "personal" && rm.Kind != "system" {
			return "Check reminder settings"
		}
		if rm.Provider != "android" && rm.Provider != "monita" {
			return "Check reminder settings"
		}
		if rm.MinutesBefore < 0 {
			return "Check reminder settings"
		}
	}
	return ""
}

func (s *server) updateEvent(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, 400, "Invalid event")
		return
	}
	var in eventInput
	if decode(r, &in) != nil {
		writeError(w, 400, "Check the event details")
		return
	}
	if msg := validateEventInput(in); msg != "" {
		writeError(w, 400, msg)
		return
	}

	var oldCalendar uuid.UUID
	var oldStart, oldEnd time.Time
	var wasRecurring bool
	var oldTitle string
	var oldCreator uuid.UUID
	var oldRequestConfirmation bool
	if err = s.db.QueryRow(r.Context(), `SELECT e.calendar_id,e.starts_at,e.ends_at,e.title,e.created_by,e.request_confirmation,
		EXISTS(SELECT 1 FROM event_recurrence er WHERE er.event_id=e.id)
		FROM events e WHERE e.id=$1`, id).Scan(&oldCalendar, &oldStart, &oldEnd, &oldTitle, &oldCreator, &oldRequestConfirmation, &wasRecurring); err != nil {
		writeError(w, 404, "Event not found")
		return
	}
	if !s.canEditCalendar(r, oldCalendar) || !s.canEditCalendar(r, in.CalendarID) {
		writeError(w, 403, "You cannot change this event")
		return
	}

	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeError(w, 500, "Could not update event")
		return
	}
	defer tx.Rollback(r.Context())

	_, err = tx.Exec(r.Context(), `UPDATE events SET calendar_id=$2,category_id=$3,title=$4,notes=$5,location=$6,starts_at=$7,ends_at=$8,all_day=$9,request_confirmation=COALESCE($10,request_confirmation),updated_at=now() WHERE id=$1`,
		id, in.CalendarID, in.CategoryID, cleanText(in.Title, 200), cleanText(in.Notes, 5000), cleanText(in.Location, 500), in.StartsAt, in.EndsAt, in.AllDay, in.RequestConfirmation)
	if err != nil {
		writeError(w, 400, "Could not update event")
		return
	}

	previousRows, err := tx.Query(r.Context(), "SELECT user_id FROM event_assignees WHERE event_id=$1", id)
	if err != nil { writeError(w, 500, "Could not load prior assignments"); return }
	previous := map[uuid.UUID]bool{}
	for previousRows.Next() {
		var person uuid.UUID
		if err = previousRows.Scan(&person); err != nil { previousRows.Close(); writeError(w, 500, "Could not read prior assignments"); return }
		previous[person] = true
	}
	err = previousRows.Err()
	previousRows.Close()
	if err != nil { writeError(w, 500, "Could not finish prior assignments"); return }

	if _, err = tx.Exec(r.Context(), "DELETE FROM event_assignees WHERE event_id=$1", id); err != nil {
		writeError(w, 500, "Could not update people")
		return
	}
	for _, uid := range in.AssigneeIDs {
		if _, err = tx.Exec(r.Context(), `INSERT INTO event_assignees(event_id,user_id) VALUES($1,$2)`, id, uid); err != nil {
			writeError(w, 400, "One of the selected people is invalid")
			return
		}
	}
	selected := map[uuid.UUID]bool{}
	for _, person := range in.AssigneeIDs { selected[person] = true }
	for person := range selected {
		if previous[person] { continue }
		_, err = tx.Exec(r.Context(), `INSERT INTO notifications(user_id,event_id,kind,title,message)
			SELECT u.id,$2,'event_assigned',$3,'You were assigned to this event.'
			FROM users u LEFT JOIN calendar_permissions p ON p.user_id=u.id AND p.calendar_id=$4
			WHERE u.id=$1 AND u.active=true AND (u.role IN ('admin','planner') OR COALESCE(p.can_view,false))`,
			person, id, cleanText(in.Title, 200), in.CalendarID)
		if err != nil { writeError(w, 500, "Could not notify new assignee"); return }
	}
	for person := range previous {
		if selected[person] { continue }
		_, err = tx.Exec(r.Context(), "DELETE FROM event_confirmations WHERE event_id=$1 AND user_id=$2", id, person)
		if err != nil { writeError(w, 500, "Could not reset confirmation"); return }
		_, err = tx.Exec(r.Context(), `INSERT INTO notifications(user_id,event_id,kind,title,message)
			SELECT u.id,$2,'event_assigned',$3,'You are no longer assigned to this event.'
			FROM users u LEFT JOIN calendar_permissions p ON p.user_id=u.id AND p.calendar_id=$4
			WHERE u.id=$1 AND u.active=true AND (u.role IN ('admin','planner') OR COALESCE(p.can_view,false))`,
			person, id, cleanText(in.Title, 200), in.CalendarID)
		if err != nil { writeError(w, 500, "Could not notify former assignee"); return }
	}
	// Schedule modifications invalidate responses for affected assignees.
	changedSchedule := !oldStart.Equal(in.StartsAt) || !oldEnd.Equal(in.EndsAt) || oldTitle != cleanText(in.Title, 200)
	requestConfirmation := oldRequestConfirmation
	if in.RequestConfirmation != nil { requestConfirmation = *in.RequestConfirmation }
	if changedSchedule {
		if _, err = tx.Exec(r.Context(), "DELETE FROM event_confirmations WHERE event_id=$1", id); err != nil {
			writeError(w, 500, "Could not reset outdated confirmations"); return
		}
	}
	for person := range selected {
		if !changedSchedule && (!requestConfirmation || (previous[person] && oldRequestConfirmation)) { continue }
		kind, message := "event_assigned", "You were assigned to this event."
		if requestConfirmation && person != oldCreator { kind, message = "event_confirmation_request", "Please confirm the updated appointment or request a change." }
		_, err = tx.Exec(r.Context(), `INSERT INTO notifications(user_id,event_id,kind,title,message,occurrence_start)
			SELECT u.id,$2,$3,$4,$5,$6
			FROM users u LEFT JOIN calendar_permissions p ON p.user_id=u.id AND p.calendar_id=$7
			WHERE u.id=$1 AND u.active AND ($3!='event_confirmation_request' OR u.confirmation_enabled)
              AND (u.role IN ('admin','planner') OR COALESCE(p.can_view,false))`,
			person,id,kind,cleanText(in.Title,200),message,in.StartsAt,in.CalendarID)
		if err != nil { writeError(w,500,"Could not notify about updated event"); return }
	}
    // Unassigned appointments represent the whole permitted household.
    // Reschedule notices must still reach all permitted viewers.
    if len(selected)==0 && changedSchedule {
        _, err=tx.Exec(r.Context(), `INSERT INTO notifications(
            user_id,event_id,kind,title,message,occurrence_start)
            SELECT u.id,$1,'event_schedule_changed',$2,
                'A shared household appointment was updated.',$3
            FROM users u LEFT JOIN calendar_permissions p
                ON p.user_id=u.id AND p.calendar_id=$4
            WHERE u.active AND (u.role IN ('admin','planner') OR COALESCE(p.can_view,false))`,
            id,cleanText(in.Title,200),in.StartsAt,in.CalendarID)
        if err!=nil {writeError(w,500,"Could not notify household about updated appointment");return}
    }
	if err = s.saveBillDetails(r.Context(), tx, id, in.CalendarID, in); err != nil {
		writeError(w, 400, "Could not save bill details")
		return
	}
	if !wasRecurring && !oldStart.Equal(in.StartsAt) {
		if _, err = tx.Exec(r.Context(), `UPDATE bill_payments
			SET occurrence_start=$3,updated_at=now()
			WHERE event_id=$1 AND occurrence_start=$2`, id, oldStart, in.StartsAt); err != nil {
			writeError(w, 500, "Could not move bill payment status with the event")
			return
		}
		if _, err = tx.Exec(r.Context(), `UPDATE bill_no_balance_occurrences
			SET occurrence_start=$3
			WHERE event_id=$1 AND occurrence_start=$2`, id, oldStart, in.StartsAt); err != nil {
			writeError(w, 500, "Could not move no-balance status with the event")
			return
		}
		if _, err = tx.Exec(r.Context(), `UPDATE bill_allocations
			SET occurrence_start=$3,updated_at=now()
			WHERE event_id=$1 AND occurrence_start=$2`, id, oldStart, in.StartsAt); err != nil {
			writeError(w, 500, "Could not move bill allocation with the event")
			return
		}
	}

	if _, err = tx.Exec(r.Context(), "DELETE FROM event_recurrence WHERE event_id=$1", id); err != nil {
		writeError(w, 500, "Could not update repeat settings")
		return
	}
	if in.Recurrence != nil {
		rule := recurrence.Normalize(in.Recurrence, in.StartsAt)
		weekdays, _ := json.Marshal(rule.Weekdays)
		if _, err = tx.Exec(r.Context(), `INSERT INTO event_recurrence(event_id,frequency,interval_value,weekdays,until_at,occurrence_count,raw_rule)
			VALUES($1,$2,$3,$4,$5,$6,$7)`, id, rule.Frequency, rule.Interval, weekdays, rule.Until, rule.OccurrenceCount, rule.Raw); err != nil {
			writeError(w, 400, "Could not save repeat settings")
			return
		}
	}

	if _, err = tx.Exec(r.Context(), "DELETE FROM reminders WHERE event_id=$1", id); err != nil {
		writeError(w, 500, "Could not update reminders")
		return
	}
	for _, rm := range in.Reminders {
		if _, err = tx.Exec(r.Context(), `INSERT INTO reminders(event_id,kind,provider,minutes_before,destination,recipient_user_id) VALUES($1,$2,$3,$4,NULLIF($5,''),$6)`,
			id, rm.Kind, rm.Provider, rm.MinutesBefore, cleanText(rm.Destination, 200), rm.RecipientUserID); err != nil {
			writeError(w, 400, "Could not save reminder")
			return
		}
	}

	if err = tx.Commit(r.Context()); err != nil {
		writeError(w, 500, "Could not save event")
		return
	}
	s.audit(r, "update", "event", &id, "Updated event "+cleanText(in.Title, 200), map[string]any{
		"calendar_id": in.CalendarID, "category_id": in.CategoryID, "starts_at": in.StartsAt, "recurring": in.Recurrence != nil,
	})
	writeJSON(w, 200, s.eventSaveResult(r,id))
}

func (s *server) deleteEvent(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, 400, "Invalid event")
		return
	}
	var calendarID uuid.UUID
	if err = s.db.QueryRow(r.Context(), "SELECT calendar_id FROM events WHERE id=$1", id).Scan(&calendarID); err != nil {
		writeError(w, 404, "Event not found")
		return
	}
	if !s.canEditCalendar(r, calendarID) {
		writeError(w, 403, "You cannot delete this event")
		return
	}
	// Keep cancellation alerts after the event is removed. Its former assignees
	// are identified before deletion, and the notice carries no dangling event ID.
	cancelTx, err := s.db.Begin(r.Context())
	if err != nil { writeError(w, 500, "Could not cancel event"); return }
	defer cancelTx.Rollback(r.Context())
	var cancelledTitle string
	if err = cancelTx.QueryRow(r.Context(), "SELECT title FROM events WHERE id=$1 FOR UPDATE", id).Scan(&cancelledTitle); err != nil {
		writeError(w, 404, "Event not found"); return
	}
	_, err = cancelTx.Exec(r.Context(), `INSERT INTO notifications(user_id,event_id,kind,title,message)
		SELECT u.id,NULL,'event_cancelled',$2,'An appointment you were assigned to was cancelled.'
		FROM event_assignees ea JOIN users u ON u.id=ea.user_id
		LEFT JOIN calendar_permissions p ON p.calendar_id=$3 AND p.user_id=u.id
		WHERE ea.event_id=$1 AND u.active AND (u.role IN ('admin','planner') OR COALESCE(p.can_view,false))`,
		id, cancelledTitle, calendarID)
	if err != nil { writeError(w, 500, "Could not notify cancellation"); return }
    // If no one was assigned, the shared appointment was visible to all
    // authorized calendar members. Their cancellation must not go unnoticed.
    _,err=cancelTx.Exec(r.Context(), `INSERT INTO notifications(user_id,event_id,kind,title,message)
        SELECT u.id,NULL,'event_cancelled',$2,'A shared household appointment was cancelled.'
        FROM users u LEFT JOIN calendar_permissions p
            ON p.user_id=u.id AND p.calendar_id=$3
        WHERE u.active AND (u.role IN ('admin','planner') OR COALESCE(p.can_view,false))
          AND NOT EXISTS(SELECT 1 FROM event_assignees WHERE event_id=$1)`,
        id,cancelledTitle,calendarID)
    if err!=nil {writeError(w,500,"Could not notify household cancellation");return}
	if _, err = cancelTx.Exec(r.Context(), "DELETE FROM events WHERE id=$1", id); err != nil {
		writeError(w, 500, "Could not delete event")
		return
	}
	if err = cancelTx.Commit(r.Context()); err != nil { writeError(w, 500, "Could not finish cancellation"); return }
	s.audit(r, "delete", "event", &id, "Deleted event", nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) updateCalendar(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, 400, "Invalid calendar")
		return
	}
	if !s.canEditCalendar(r,id){writeError(w,403,"Subscribed calendars are managed under Settings > Integrations");return}
	var in struct {
		Name         string `json:"name"`
		Color        string `json:"color"`
		Icon         string `json:"icon"`
		Description  string `json:"description"`
		CalendarType string `json:"calendar_type"`
	}
	if decode(r, &in) != nil || strings.TrimSpace(in.Name) == "" || !validColor(in.Color) {
		writeError(w, 400, "Check the calendar details")
		return
	}
	if in.Icon == "" {
		in.Icon = "calendar"
	}
	if in.CalendarType == "" {
		in.CalendarType = "standard"
	}
	if in.CalendarType != "standard" && in.CalendarType != "bill_pay" {
		writeError(w, 400, "Choose a valid calendar type")
		return
	}
	tag, err := s.db.Exec(r.Context(), `UPDATE calendars SET name=$2,color=$3,icon=$4,description=$5,calendar_type=$6,updated_at=now() WHERE id=$1`,
		id, cleanText(in.Name, 100), in.Color, cleanText(in.Icon, 40), cleanText(in.Description, 500), in.CalendarType)
	if err != nil {
		writeError(w, 500, "Could not update calendar")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, 404, "Calendar not found")
		return
	}
	s.audit(r, "update", "calendar", &id, "Updated calendar "+cleanText(in.Name, 100), map[string]any{"color": in.Color})
	writeJSON(w, 200, map[string]any{"id": id})
}

func (s *server) deleteCalendar(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, 400, "Invalid calendar")
		return
	}

	if !s.canEditCalendar(r,id){writeError(w,403,"Remove subscribed calendars under Settings > Integrations");return}
	var name string
	var events int
	if err = s.db.QueryRow(r.Context(), `SELECT c.name,
		(SELECT count(*) FROM events e WHERE e.calendar_id=c.id AND e.recurrence_parent_id IS NULL)
		FROM calendars c WHERE c.id=$1`, id).Scan(&name, &events); err != nil {
		writeError(w, 404, "Calendar not found")
		return
	}

	var in struct {
		Force        bool   `json:"force"`
		Confirmation string `json:"confirmation"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeError(w, 400, "Check the delete confirmation")
			return
		}
	}

	expectedConfirmation := "DELETE " + name
	if events > 0 {
		if !in.Force {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":                       "Move or delete this calendar's events first",
				"event_count":                 events,
				"requires_typed_confirmation": true,
				"expected_confirmation":       expectedConfirmation,
			})
			return
		}
		if strings.TrimSpace(in.Confirmation) != expectedConfirmation {
			writeError(w, 400, "Type the exact confirmation phrase to delete this calendar and all of its events")
			return
		}
	}

	tx, err := s.db.Begin(r.Context())
	if err != nil {
		writeError(w, 500, "Could not delete calendar")
		return
	}
	defer tx.Rollback(r.Context())
	tag, err := tx.Exec(r.Context(), "DELETE FROM calendars WHERE id=$1", id)
	if err != nil {
		writeError(w, 500, "Could not delete calendar")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, 404, "Calendar not found")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		writeError(w, 500, "Could not delete calendar")
		return
	}
	s.audit(r, "delete", "calendar", &id, "Deleted calendar "+name, map[string]any{
		"event_count": events,
		"forced":      events > 0,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) eventSaveResult(r *http.Request,id uuid.UUID) map[string]any {
    out:=map[string]any{"id":id,"verification":"unavailable"}
    var starts,ends time.Time
    if err:=s.db.QueryRow(r.Context(),"SELECT starts_at,ends_at FROM events WHERE id=$1",id).Scan(&starts,&ends);err==nil{
        out["starts_at"]=starts.UTC().Format(time.RFC3339Nano)
        out["ends_at"]=ends.UTC().Format(time.RFC3339Nano)
        out["verification"]="confirmed"
    }
    return out
}
