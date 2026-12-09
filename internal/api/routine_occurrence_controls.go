package api

import (
 "encoding/json"
 "errors"
 "net/http"
 "strings"
 "time"
 "github.com/google/uuid"
 "github.com/jackc/pgx/v5"
)
type routineOccurrenceControl struct{ Schedule,Review,Note string }
func routineScheduleValue(v string)string{if v=="skip"||v=="extra"{return v};return "normal"}
func routineReviewValue(v string)string{if v=="approved"||v=="rejected"{return v};return "pending"}
func routineScheduled(days []int16,day time.Time,override string)bool{
 switch override{case "skip":return false;case "extra":return true}
 return routineDue(days,day)
}
func routineReviewer(a actor,child,guardian bool,assigned uuid.UUID)bool{
 if a.IsChild||a.ID==assigned{return false}
 if a.Role=="admin"{return true}
 if child{return guardian}
 return a.Role=="planner"
}
func routineStreak(selected,today time.Time,days []int16,approval bool,state func(time.Time)(string,string,bool))int{
 if selected.After(today){return 0}
 streak:=0
 for i:=0;i<120;i++{
  day:=selected.AddDate(0,0,-i)
  override,review,done:=state(day)
  if !routineScheduled(days,day,override){continue}
  if !done||(approval&&review!="approved"){
   if day.Equal(today)&&i==0{continue}
   break
  }
  streak++
 }
 return streak
}
func (s *server) controlRoutineOccurrence(w http.ResponseWriter,r *http.Request){
 if !s.requireRoutines(w,r){return}
 id,err:=uuid.Parse(r.PathValue("id"))
 day,ok:=s.routineDay(r,r.PathValue("date"))
 if err!=nil||!ok{writeError(w,400,"Choose a valid routine occurrence");return}
 var in struct{Action string `json:"action"`;Note string `json:"note"`}
 if decode(r,&in)!=nil{writeError(w,400,"Choose a valid routine action");return}
 in.Note=strings.TrimSpace(in.Note)
 if len(in.Note)>1000{writeError(w,400,"Review note is too long");return}
 switch in.Action{case "skip","extra","normal","approve","reject","reopen":default:writeError(w,400,"Unknown routine action");return}
 a:=currentActor(r)
 tx,err:=s.db.Begin(r.Context());if err!=nil{writeError(w,500,"Could not update routine");return}
 defer tx.Rollback(r.Context())
 var person uuid.UUID;var days []int16;var raw []byte;var approval,child,guardian bool
 err=tx.QueryRow(r.Context(),`SELECT r.assigned_to,r.days_of_week,r.steps,r.requires_approval,u.is_child,
 EXISTS(SELECT 1 FROM family_child_guardians g WHERE g.child_id=r.assigned_to AND g.guardian_id=$2)
 FROM family_routines r JOIN users u ON u.id=r.assigned_to WHERE r.id=$1 AND NOT r.archived FOR UPDATE OF r`,id,a.ID).Scan(&person,&days,&raw,&approval,&child,&guardian)
 if errors.Is(err,pgx.ErrNoRows){writeError(w,404,"Routine not found");return}
 if err!=nil{writeError(w,500,"Could not load routine");return}
 reviewAction:=in.Action=="approve"||in.Action=="reject"||in.Action=="reopen"
 if reviewAction{
  if !approval||!routineReviewer(a,child,guardian,person){writeError(w,403,"Only an authorized reviewer can review this routine");return}
 }else if a.IsChild||(!canManageChores(a.Role)&&!guardian&&a.ID!=person){writeError(w,403,"You cannot change this routine date");return}
 date:=day.Format("2006-01-02")
 c:=routineOccurrenceControl{Schedule:"normal",Review:"pending"}
 err=tx.QueryRow(r.Context(),"SELECT schedule_override,review_status,review_note FROM family_routine_occurrence_controls WHERE routine_id=$1 AND user_id=$2 AND occurrence_date=$3::date",id,person,date).Scan(&c.Schedule,&c.Review,&c.Note)
 if err!=nil&&!errors.Is(err,pgx.ErrNoRows){writeError(w,500,"Could not read routine exception");return}
 if !reviewAction {
  if c.Review=="approved"{writeError(w,409,"Reopen the review before changing this date");return}
  if child&&!guardian&&!canManageChores(a.Role){writeError(w,403,"Only a guardian can change this child's schedule");return}
  c.Schedule=in.Action;c.Review="pending";c.Note=""
 }else{
  if in.Action=="reopen"{c.Review="pending";c.Note=""}else{
   if c.Review=="approved"{writeError(w,409,"Reopen this approval before changing it");return}
   if day.After(s.routineToday(r))||!routineScheduled(days,day,c.Schedule){writeError(w,409,"This routine is not due for review");return}
   var steps []routineStep
   if json.Unmarshal(raw,&steps)!=nil||len(steps)==0{writeError(w,500,"Could not read routine checklist");return}
   ids:=make([]uuid.UUID,0,len(steps));for _,step:=range steps{ids=append(ids,step.ID)}
   var count int
   err=tx.QueryRow(r.Context(),`SELECT count(*) FROM family_routine_progress
    WHERE routine_id=$1 AND user_id=$2 AND occurrence_date=$3::date AND step_id=ANY($4::uuid[])`,id,person,date,ids).Scan(&count)
   if err!=nil{writeError(w,500,"Could not check completion");return}
   if count!=len(steps){writeError(w,409,"Complete every checklist step before review");return}
   c.Review="approved";if in.Action=="reject"{c.Review="rejected"}
   c.Note=in.Note
  }
 }
 _,err=tx.Exec(r.Context(),`INSERT INTO family_routine_occurrence_controls
  (routine_id,user_id,occurrence_date,schedule_override,review_status,review_note,reviewed_by,reviewed_at,updated_by)
  VALUES($1,$2,$3::date,$4,$5,$6,CASE WHEN $5='pending' THEN NULL ELSE $7::uuid END,CASE WHEN $5='pending' THEN NULL ELSE now() END,$7)
  ON CONFLICT(routine_id,user_id,occurrence_date) DO UPDATE SET schedule_override=EXCLUDED.schedule_override,review_status=EXCLUDED.review_status,
  review_note=EXCLUDED.review_note,reviewed_by=EXCLUDED.reviewed_by,reviewed_at=EXCLUDED.reviewed_at,updated_by=EXCLUDED.updated_by,updated_at=now()`,id,person,date,c.Schedule,c.Review,c.Note,a.ID)
 if err!=nil{writeError(w,500,"Could not save routine exception");return}
 if err=tx.Commit(r.Context());err!=nil{writeError(w,500,"Could not save routine exception");return}
 s.audit(r,"update","routine_occurrence",&id,"Updated routine occurrence",map[string]any{"date":date,"action":in.Action})
 writeJSON(w,200,map[string]any{"schedule_override":c.Schedule,"review_status":c.Review})
}
