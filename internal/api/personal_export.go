package api

import (
 "context"
 "encoding/json"
 "errors"
 "net/http"
 "time"

 "github.com/google/uuid"
 "github.com/jackc/pgx/v5"
)

const personalExportMaxRows=10000
const personalExportMaxBytes=25<<20
type personalExportTable struct{Name,Query string}

// Explicit column lists are a privacy boundary. Do not replace them with
// table-wide to_jsonb: future credentials or private columns could leak.
var personalExportSections=map[string][]personalExportTable{
 "profile":{
  {"profile",`SELECT to_jsonb(x) FROM (SELECT id,username,display_name,role,initials,created_at,updated_at FROM users WHERE id=$1) x`},
  {"dashboard_preferences",`SELECT to_jsonb(x) FROM (SELECT appearance,layout,widgets,updated_at FROM member_dashboard_preferences WHERE user_id=$1) x`},
  {"device_dashboard_preferences",`SELECT to_jsonb(x) FROM (SELECT device_id,appearance,layout,widgets,updated_at FROM member_dashboard_device_preferences WHERE user_id=$1) x`},
  {"notification_preferences",`SELECT to_jsonb(x) FROM (SELECT push_enabled,live_enabled,enabled_kinds,quiet_start,quiet_end,updated_at FROM member_notification_preferences WHERE user_id=$1) x`},
 },
 "calendar":{
  {"events",`SELECT to_jsonb(x) FROM (SELECT e.id,c.name AS calendar_name,e.title,e.notes,e.location,e.starts_at,e.ends_at,e.all_day,e.status,
     e.recurrence_parent_id,e.recurrence_original_start,er.frequency,er.interval_value,er.weekdays,er.until_at,er.occurrence_count,er.raw_rule
     FROM events e JOIN calendars c ON c.id=e.calendar_id LEFT JOIN event_recurrence er ON er.event_id=e.id
     WHERE (e.created_by=$1 OR EXISTS(SELECT 1 FROM event_assignees a WHERE a.event_id=COALESCE(e.recurrence_parent_id,e.id) AND a.user_id=$1))
     AND (c.created_by=$1 OR EXISTS(SELECT 1 FROM calendar_permissions p WHERE p.calendar_id=c.id AND p.user_id=$1 AND p.can_view))
     ORDER BY e.starts_at,e.id LIMIT 10001) x`},
 },
 "busy":{
  {"busy_time",`SELECT to_jsonb(x) FROM (SELECT id,starts_at,ends_at,label,created_at FROM scheduling_busy_blocks WHERE user_id=$1 ORDER BY starts_at,id LIMIT 10001) x`},
 },
 "packages":{
  {"packages",`SELECT to_jsonb(x) FROM (SELECT id,label,carrier,tracking_number,status,status_source,expected_date,delivery_window,sender_name,delivered_at,notes,archived,shared,created_at,updated_at
     FROM package_shipments WHERE owner_id=$1 ORDER BY created_at,id LIMIT 10001) x`},
  {"package_history",`SELECT to_jsonb(x) FROM (SELECT h.shipment_id,h.status,h.detail,h.source,h.occurred_at FROM package_checkpoints h
     JOIN package_shipments p ON p.id=h.shipment_id WHERE p.owner_id=$1 ORDER BY h.occurred_at,h.id LIMIT 10001) x`},
 },
 "shopping":{
  {"shopping_lists",`SELECT to_jsonb(x) FROM (SELECT id,name,shared,archived,created_at,updated_at FROM household_shopping_lists WHERE created_by=$1 ORDER BY id LIMIT 10001) x`},
  {"shopping_items",`SELECT to_jsonb(x) FROM (SELECT i.id,i.list_id,i.name,i.quantity,i.unit,i.notes,i.purchased,i.created_at,i.updated_at
     FROM household_shopping_items i JOIN household_shopping_lists l ON l.id=i.list_id
     WHERE l.created_by=$1 AND i.created_by=$1 ORDER BY i.id LIMIT 10001) x`},
 },
 "work":{
  {"chores",`SELECT to_jsonb(x) FROM (SELECT c.id,c.kind,c.title,c.notes,c.due_date,c.recurrence_rule,c.recurrence_until,c.reward_points
     FROM chores c JOIN chore_assignees a ON a.chore_id=c.id WHERE a.user_id=$1 ORDER BY c.id LIMIT 10001) x`},
  {"chore_progress",`SELECT to_jsonb(x) FROM (SELECT chore_id,occurrence_date,status,completed_at,updated_at FROM chore_progress WHERE user_id=$1 ORDER BY occurrence_date,chore_id LIMIT 10001) x`},
  {"routines",`SELECT to_jsonb(x) FROM (SELECT id,title,notes,time_of_day,days_of_week,steps,archived,requires_approval FROM family_routines WHERE assigned_to=$1 ORDER BY id LIMIT 10001) x`},
  {"routine_progress",`SELECT to_jsonb(x) FROM (SELECT p.routine_id,p.step_id,p.occurrence_date,p.step_title_snapshot,p.completed_at FROM family_routine_progress p
     JOIN family_routines r ON r.id=p.routine_id WHERE p.user_id=$1 AND r.assigned_to=$1 ORDER BY p.occurrence_date,p.routine_id,p.step_id LIMIT 10001) x`},
  {"routine_reviews",`SELECT to_jsonb(x) FROM (SELECT c.routine_id,c.occurrence_date,c.schedule_override,c.review_status,c.review_note,c.reviewed_at
     FROM family_routine_occurrence_controls c JOIN family_routines r ON r.id=c.routine_id
     WHERE c.user_id=$1 AND r.assigned_to=$1 ORDER BY c.occurrence_date,c.routine_id LIMIT 10001) x`},
 },
 "rewards":{
  {"point_ledger",`SELECT to_jsonb(x) FROM (SELECT id,delta,kind,description,created_at FROM family_point_ledger WHERE user_id=$1 ORDER BY created_at,id LIMIT 10001) x`},
  {"reward_claims",`SELECT to_jsonb(x) FROM (SELECT id,title_snapshot,cost_points,status,requested_at,reviewed_at FROM family_reward_claims WHERE user_id=$1 ORDER BY requested_at,id LIMIT 10001) x`},
  {"allowance_entries",`SELECT to_jsonb(x) FROM (SELECT id,due_date,kind,amount_cents,note,created_at FROM family_allowance_entries WHERE user_id=$1 ORDER BY created_at,id LIMIT 10001) x`},
 },
}
var errPersonalExportLimit=errors.New("personal export limit")
func collectPersonalExport(ctx context.Context,tx pgx.Tx,user uuid.UUID,sections []string)(map[string][]json.RawMessage,error){
 out:=map[string][]json.RawMessage{}
 size:=0
 for _,section:=range sections{
  for _,table:=range personalExportSections[section]{
   rows,err:=tx.Query(ctx,table.Query,user)
   if err!=nil{return nil,err}
   items:=[]json.RawMessage{}
   for rows.Next(){
    var raw []byte
    if err=rows.Scan(&raw);err!=nil{break}
    size+=len(raw)
    if len(items)>=personalExportMaxRows||size>personalExportMaxBytes{err=errPersonalExportLimit;break}
    items=append(items,json.RawMessage(raw))
   }
   if err==nil{err=rows.Err()}
   rows.Close()
   if err!=nil{return nil,err}
   out[table.Name]=items
  }
 }
 return out,nil
}
func validPersonalExportSections(sections []string)bool{
 if len(sections)==0||len(sections)>len(personalExportSections){return false}
 seen:=map[string]bool{}
 for _,section:=range sections{
  if _,ok:=personalExportSections[section];!ok||seen[section]{return false}
  seen[section]=true
 }
 return true
}
func (s *server) exportPersonalRecords(w http.ResponseWriter,r *http.Request){
 a:=currentActor(r)
 if a.IsChild{writeError(w,403,"A guardian manages exports for child accounts");return}
 var in struct{Sections []string `json:"sections"`}
 r.Body=http.MaxBytesReader(w,r.Body,4096)
 if decode(r,&in)!=nil||!validPersonalExportSections(in.Sections){writeError(w,400,"Choose one or more valid export sections");return}
 tx,err:=s.db.BeginTx(r.Context(),pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly})
 if err!=nil{writeError(w,500,"Could not prepare personal export");return}
 defer tx.Rollback(r.Context())
 data,err:=collectPersonalExport(r.Context(),tx,a.ID,in.Sections)
 if errors.Is(err,errPersonalExportLimit){writeError(w,413,"Export is too large; choose fewer sections or use the administrator backup");return}
 if err!=nil{writeError(w,500,"Could not prepare personal export");return}
 if err=tx.Commit(r.Context());err!=nil{writeError(w,500,"Could not finish personal export");return}
 payload,err:=json.MarshalIndent(map[string]any{"format":"calden-member-export","schema_version":1,"exported_at":time.Now().UTC(),"member_id":a.ID,"sections":in.Sections,"records":data},"","  ")
 if err!=nil||len(payload)>personalExportMaxBytes{writeError(w,413,"Export is too large; choose fewer sections");return}
 s.audit(r,"export","member",nil,"Downloaded own selected records",map[string]any{"sections":in.Sections})
 w.Header().Set("Content-Type","application/json")
 w.Header().Set("Content-Disposition",`attachment; filename="calden-my-data.json"`)
 w.Header().Set("Cache-Control","no-store")
 _,_ = w.Write(payload)
}
