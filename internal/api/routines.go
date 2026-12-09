package api

import (
 "encoding/json"
 "errors"
 "net/http"
 "sort"
 "strings"
 "time"

 "github.com/google/uuid"
 "github.com/jackc/pgx/v5"
)

type routineStep struct {
 ID uuid.UUID `json:"id"`
 Title string `json:"title"`
}
type routineStepInput struct {
 ID string `json:"id,omitempty"`
 Title string `json:"title"`
}
type routineInput struct {
 Title string `json:"title"`
 Notes string `json:"notes"`
 AssignedTo uuid.UUID `json:"assigned_to"`
 TimeOfDay string `json:"time_of_day"`
 DaysOfWeek []int16 `json:"days_of_week"`
 Steps []routineStepInput `json:"steps"`
 RequiresApproval *bool `json:"requires_approval,omitempty"`
}
func normalizeRoutine(in routineInput)(routineInput,bool) {
 in.Title=strings.TrimSpace(in.Title)
 in.Notes=strings.TrimSpace(in.Notes)
 if in.TimeOfDay=="" {in.TimeOfDay="anytime"}
 if len(in.Title)<1||len(in.Title)>120||len(in.Notes)>2000||in.AssignedTo==uuid.Nil {
  return in,false
 }
 if in.TimeOfDay!="morning"&&in.TimeOfDay!="evening"&&in.TimeOfDay!="anytime" {return in,false}
 if len(in.DaysOfWeek)<1||len(in.DaysOfWeek)>7||len(in.Steps)<1||len(in.Steps)>30 {return in,false}
 days:=make(map[int16]bool,len(in.DaysOfWeek))
 for _,day:=range in.DaysOfWeek {
  if day<1||day>7||days[day]{return in,false}
  days[day]=true
 }
 sort.Slice(in.DaysOfWeek,func(i,j int)bool{return in.DaysOfWeek[i]<in.DaysOfWeek[j]})
 for i:=range in.Steps {
  in.Steps[i].Title=strings.TrimSpace(in.Steps[i].Title)
  if in.Steps[i].Title==""||len(in.Steps[i].Title)>180{return in,false}
  if in.Steps[i].ID!="" {
   id,err:=uuid.Parse(in.Steps[i].ID)
   if err!=nil||id==uuid.Nil{return in,false}
  }
 }
 return in,true
}
// Steps have server-generated, stable identifiers. Removed steps are no
// longer shown, but historical completion records survive unchanged.
func allocateRoutineSteps(inputs []routineStepInput,previous []routineStep)([]routineStep,error){
 allowed:=make(map[uuid.UUID]bool,len(previous))
 for _,step:=range previous{allowed[step.ID]=true}
 seen:=map[uuid.UUID]bool{}
 out:=make([]routineStep,0,len(inputs))
 for _,step:=range inputs{
  id:=uuid.New()
  if step.ID!="" {
   parsed,err:=uuid.Parse(step.ID)
   if err!=nil||parsed==uuid.Nil||!allowed[parsed]||seen[parsed] {
    return nil,errors.New("A routine step is invalid or no longer exists")
   }
   id=parsed
  }
  seen[id]=true
  out=append(out,routineStep{ID:id,Title:step.Title})
 }
 return out,nil
}
func routineDue(days []int16,date time.Time)bool{
 weekday:=int16(date.Weekday())
 if weekday==0{weekday=7}
 for _,day:=range days{if day==weekday{return true}}
 return false
}
func (s *server) requireRoutines(w http.ResponseWriter,r *http.Request)bool{
 var enabled bool
 err:=s.db.QueryRow(r.Context(),
 "SELECT COALESCE((SELECT value='true' FROM app_settings WHERE key='routines_enabled'),false)").Scan(&enabled)
 if err!=nil{writeError(w,500,"Could not check routine settings");return false}
 if !enabled{writeError(w,403,"Routines are turned off for this household");return false}
 return true
}
func (s *server) routineToday(r *http.Request)time.Time{
 tz:="UTC"
 _=s.db.QueryRow(r.Context(),
   "SELECT COALESCE((SELECT value FROM app_settings WHERE key='timezone'),'UTC')").Scan(&tz)
 loc,err:=time.LoadLocation(tz)
 if err!=nil{loc=time.UTC}
 day,_:=choreDate(time.Now().In(loc).Format("2006-01-02"))
 return day
}
func (s *server) routineDay(r *http.Request,value string)(time.Time,bool){
 if value==""{return s.routineToday(r),true}
 day,err:=choreDate(value)
 if err!=nil{return day,false}
 today:=s.routineToday(r)
 if day.Before(today.AddDate(0,0,-120))||day.After(today.AddDate(0,0,30)){return day,false}
 return day,true
}
func (s *server) routinesList(w http.ResponseWriter,r *http.Request){
 if !s.requireRoutines(w,r){return}
 date,ok:=s.routineDay(r,r.URL.Query().Get("date"))
 if !ok{writeError(w,400,"Choose a day within the allowed range");return}
 a:=currentActor(r)
 manage:=canManageChores(a.Role)
 rows,err:=s.db.Query(r.Context(),`
  SELECT r.id,r.title,r.notes,r.assigned_to,u.display_name,r.created_by,
   r.time_of_day,r.days_of_week,r.steps,r.created_at,r.updated_at,r.requires_approval,u.is_child,
   EXISTS(SELECT 1 FROM family_child_guardians g WHERE g.child_id=r.assigned_to AND g.guardian_id=$2)
  FROM family_routines r JOIN users u ON u.id=r.assigned_to
  WHERE r.archived=false AND ($1::boolean OR r.assigned_to=$2 OR EXISTS(SELECT 1 FROM family_child_guardians g WHERE g.child_id=r.assigned_to AND g.guardian_id=$2))
  ORDER BY r.time_of_day,r.title,r.id`,manage,a.ID)
 if err!=nil{writeError(w,500,"Could not load routines");return}
 type item struct{
  id,assigned,creator uuid.UUID
  title,notes,name,slot string
  days []int16
  steps []routineStep
  created,updated time.Time
  requiresApproval,isChild,guardian bool
 }
 records:=[]item{}
 for rows.Next(){
  var v item
  var raw []byte
  if err=rows.Scan(&v.id,&v.title,&v.notes,&v.assigned,&v.name,&v.creator,
      &v.slot,&v.days,&raw,&v.created,&v.updated,&v.requiresApproval,&v.isChild,&v.guardian);err!=nil{break}
  if err=json.Unmarshal(raw,&v.steps);err!=nil{break}
  records=append(records,v)
 }
 if err==nil{err=rows.Err()}
 rows.Close()
 if err!=nil{writeError(w,500,"Could not read routines");return}
 completed:=map[string]bool{}
 historyStart:=date.AddDate(0,0,-119).Format("2006-01-02")
 dateKey:=date.Format("2006-01-02")
 rows,err=s.db.Query(r.Context(),`
  SELECT p.routine_id,p.user_id,p.step_id,to_char(p.occurrence_date,'YYYY-MM-DD')
  FROM family_routine_progress p JOIN family_routines r ON r.id=p.routine_id
  WHERE p.occurrence_date BETWEEN $1::date AND $4::date AND p.user_id=r.assigned_to
   AND ($2::boolean OR r.assigned_to=$3 OR EXISTS(SELECT 1 FROM family_child_guardians g WHERE g.child_id=r.assigned_to AND g.guardian_id=$3))`,historyStart,manage,a.ID,dateKey)
 if err!=nil{writeError(w,500,"Could not load routine progress");return}
 for rows.Next(){
  var id,person,step uuid.UUID;var day string
  if err=rows.Scan(&id,&person,&step,&day);err!=nil{break}
  completed[id.String()+"/"+person.String()+"/"+day+"/"+step.String()]=true
 }
 if err==nil{err=rows.Err()}
 rows.Close()
 if err!=nil{writeError(w,500,"Could not read routine progress");return}
 controls:=map[string]routineOccurrenceControl{}
 rows,err=s.db.Query(r.Context(),`SELECT c.routine_id,c.user_id,to_char(c.occurrence_date,'YYYY-MM-DD'),c.schedule_override,c.review_status,c.review_note
 FROM family_routine_occurrence_controls c JOIN family_routines r ON r.id=c.routine_id
 WHERE c.occurrence_date BETWEEN $1::date AND $4::date AND c.user_id=r.assigned_to
 AND ($2::boolean OR r.assigned_to=$3 OR EXISTS(SELECT 1 FROM family_child_guardians g WHERE g.child_id=r.assigned_to AND g.guardian_id=$3))`,historyStart,manage,a.ID,dateKey)
 if err!=nil{writeError(w,500,"Could not load routine exceptions");return}
 for rows.Next(){
  var id,person uuid.UUID;var day string;var c routineOccurrenceControl
  if err=rows.Scan(&id,&person,&day,&c.Schedule,&c.Review,&c.Note);err!=nil{break}
  controls[id.String()+"/"+person.String()+"/"+day]=c
 }
 if err==nil{err=rows.Err()};rows.Close()
 if err!=nil{writeError(w,500,"Could not read routine exceptions");return}
 out:=[]map[string]any{}
 today:=s.routineToday(r)
 for _,record:=range records{
  prefix:=record.id.String()+"/"+record.assigned.String()+"/"
  control:=controls[prefix+dateKey]
  due:=routineScheduled(record.days,date,control.Schedule)
  canReview:=routineReviewer(a,record.isChild,record.guardian,record.assigned)
  streak:=routineStreak(date,today,record.days,record.requiresApproval,func(day time.Time)(string,string,bool){
   key:=prefix+day.Format("2006-01-02")
   c:=controls[key]
   done:=len(record.steps)>0
   for _,step:=range record.steps{if !completed[key+"/"+step.ID.String()]{done=false;break}}
   return c.Schedule,c.Review,done
  })
  stepItems:=[]map[string]any{}
  done:=0
  for _,step:=range record.steps{
   isDone:=completed[prefix+dateKey+"/"+step.ID.String()]
   if isDone{done++}
   stepItems=append(stepItems,map[string]any{"id":step.ID,"title":step.Title,"completed":isDone})
  }
  out=append(out,map[string]any{
   "id":record.id,"title":record.title,"notes":record.notes,
   "assigned_to":record.assigned,"assignee_name":record.name,
   "created_by":record.creator,"time_of_day":record.slot,
   "days_of_week":record.days,"due_today":due,
   "requires_approval":record.requiresApproval,"schedule_override":routineScheduleValue(control.Schedule),
   "review_status":routineReviewValue(control.Review),"review_note":control.Note,"streak":streak,"can_review":canReview,
   "steps":stepItems,"done":done,"total":len(record.steps),
   "created_at":record.created,"updated_at":record.updated,
   "can_manage":manage,"can_complete":(manage||record.assigned==a.ID||record.guardian)&&control.Review!="approved"&&due,
  })
 }
 writeJSON(w,200,map[string]any{"date":date.Format("2006-01-02"),"items":out})
}
func (s *server) routineUserActive(r *http.Request,person uuid.UUID)bool{
 var active bool
 err:=s.db.QueryRow(r.Context(),"SELECT active FROM users WHERE id=$1",person).Scan(&active)
 return err==nil&&active
}
func (s *server) createRoutine(w http.ResponseWriter,r *http.Request){
 if !s.requireRoutines(w,r){return}
 if !canManageChores(currentActor(r).Role){writeError(w,403,"Only a household administrator or planner can create routines");return}
 var in routineInput
 if decode(r,&in)!=nil{writeError(w,400,"Check the routine details");return}
 clean,ok:=normalizeRoutine(in)
 if !ok{writeError(w,400,"Check the title, person, scheduled days, and checklist");return}
 if !s.routineUserActive(r,clean.AssignedTo){writeError(w,400,"Choose an active family member");return}
 steps,err:=allocateRoutineSteps(clean.Steps,nil)
 if err!=nil{writeError(w,400,err.Error());return}
 raw,err:=json.Marshal(steps)
 if err!=nil{writeError(w,500,"Could not prepare routine");return}
 var id uuid.UUID
 err=s.db.QueryRow(r.Context(),`INSERT INTO family_routines
  (title,notes,assigned_to,created_by,time_of_day,days_of_week,steps,requires_approval)
  VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,COALESCE($8::boolean,false)) RETURNING id`,
  clean.Title,clean.Notes,clean.AssignedTo,currentActor(r).ID,
  clean.TimeOfDay,clean.DaysOfWeek,string(raw),clean.RequiresApproval).Scan(&id)
 if err!=nil{writeError(w,500,"Could not create routine");return}
 s.audit(r,"create","routine",&id,"Created family routine",nil)
 writeJSON(w,201,map[string]any{"id":id})
}
func (s *server) updateRoutine(w http.ResponseWriter,r *http.Request){
 if !s.requireRoutines(w,r){return}
 if !canManageChores(currentActor(r).Role){writeError(w,403,"Only an administrator or planner can edit routines");return}
 id,err:=uuid.Parse(r.PathValue("id"))
 if err!=nil{writeError(w,400,"Invalid routine");return}
 var in routineInput
 if decode(r,&in)!=nil{writeError(w,400,"Check the routine details");return}
 clean,ok:=normalizeRoutine(in)
 if !ok{writeError(w,400,"Check the title, person, scheduled days, and checklist");return}
 if !s.routineUserActive(r,clean.AssignedTo){writeError(w,400,"Choose an active family member");return}
 tx,err:=s.db.Begin(r.Context())
 if err!=nil{writeError(w,500,"Could not update routine");return}
 defer tx.Rollback(r.Context())
 var raw []byte
 err=tx.QueryRow(r.Context(),
   "SELECT steps FROM family_routines WHERE id=$1 AND archived=false FOR UPDATE",id).Scan(&raw)
 if errors.Is(err,pgx.ErrNoRows){writeError(w,404,"Routine not found");return}
 if err!=nil{writeError(w,500,"Could not read routine");return}
 var existing []routineStep
 if json.Unmarshal(raw,&existing)!=nil{writeError(w,500,"Stored routine is invalid");return}
 steps,err:=allocateRoutineSteps(clean.Steps,existing)
 if err!=nil{writeError(w,400,err.Error());return}
 payload,err:=json.Marshal(steps)
 if err!=nil{writeError(w,500,"Could not prepare routine");return}
 _,err=tx.Exec(r.Context(),`UPDATE family_routines SET title=$2,notes=$3,
  assigned_to=$4,time_of_day=$5,days_of_week=$6,steps=$7::jsonb,requires_approval=COALESCE($8::boolean,requires_approval),updated_at=now()
  WHERE id=$1 AND archived=false`,id,clean.Title,clean.Notes,clean.AssignedTo,
  clean.TimeOfDay,clean.DaysOfWeek,string(payload),clean.RequiresApproval)
 if err!=nil{writeError(w,500,"Could not update routine");return}
 if err=tx.Commit(r.Context());err!=nil{writeError(w,500,"Could not save routine");return}
 s.audit(r,"update","routine",&id,"Updated family routine",nil)
 writeJSON(w,200,map[string]any{"id":id})
}
func (s *server) archiveRoutine(w http.ResponseWriter,r *http.Request){
 if !s.requireRoutines(w,r){return}
 if !canManageChores(currentActor(r).Role){writeError(w,403,"Only a household administrator or planner can archive routines");return}
 id,err:=uuid.Parse(r.PathValue("id"))
 if err!=nil{writeError(w,400,"Invalid routine");return}
 tag,err:=s.db.Exec(r.Context(),
 "UPDATE family_routines SET archived=true,updated_at=now() WHERE id=$1 AND archived=false",id)
 if err!=nil{writeError(w,500,"Could not archive routine");return}
 if tag.RowsAffected()==0{writeError(w,404,"Routine not found");return}
 s.audit(r,"archive","routine",&id,"Archived family routine without removing completion history",nil)
 w.WriteHeader(http.StatusNoContent)
}
func (s *server) updateRoutineStep(w http.ResponseWriter,r *http.Request){
 if !s.requireRoutines(w,r){return}
 id,err:=uuid.Parse(r.PathValue("id"))
 if err!=nil{writeError(w,400,"Invalid routine");return}
 stepID,err:=uuid.Parse(r.PathValue("step_id"))
 if err!=nil{writeError(w,400,"Invalid checklist item");return}
 var in struct{
  Date string `json:"date"`
  Completed *bool `json:"completed"`
 }
 if decode(r,&in)!=nil||in.Completed==nil{writeError(w,400,"Choose whether the step is complete");return}
 day,ok:=s.routineDay(r,in.Date)
 if !ok{writeError(w,400,"Choose a day within the allowed range");return}
 tx,err:=s.db.Begin(r.Context())
 if err!=nil{writeError(w,500,"Could not update checklist");return}
 defer tx.Rollback(r.Context())
 var assigned uuid.UUID
 var days []int16
 var raw []byte
 err=tx.QueryRow(r.Context(),
 "SELECT assigned_to,days_of_week,steps FROM family_routines WHERE id=$1 AND archived=false FOR UPDATE",
 id).Scan(&assigned,&days,&raw)
 if errors.Is(err,pgx.ErrNoRows){writeError(w,404,"Routine not found");return}
 if err!=nil{writeError(w,500,"Could not load routine");return}
 actor:=currentActor(r)
 var guardian bool
 if err=tx.QueryRow(r.Context(),"SELECT EXISTS(SELECT 1 FROM family_child_guardians WHERE child_id=$1 AND guardian_id=$2)",assigned,actor.ID).Scan(&guardian);err!=nil{writeError(w,500,"Could not check guardian access");return}
 if assigned!=actor.ID&&!canManageChores(actor.Role)&&!guardian{
  writeError(w,403,"You can only complete your assigned routines");return
 }
 var control routineOccurrenceControl
 err=tx.QueryRow(r.Context(),"SELECT schedule_override,review_status FROM family_routine_occurrence_controls WHERE routine_id=$1 AND user_id=$2 AND occurrence_date=$3::date",id,assigned,day.Format("2006-01-02")).Scan(&control.Schedule,&control.Review)
 if err!=nil&&!errors.Is(err,pgx.ErrNoRows){writeError(w,500,"Could not check routine status");return}
 if control.Review=="approved"{writeError(w,409,"An approved routine must be reopened before changing its steps");return}
 if !routineScheduled(days,day,control.Schedule){writeError(w,400,"This routine is not scheduled on that day");return}
 var steps []routineStep
 if json.Unmarshal(raw,&steps)!=nil{writeError(w,500,"Could not read checklist");return}
 var stepTitle string
 for _,step:=range steps{if step.ID==stepID{stepTitle=step.Title;break}}
 if stepTitle==""{writeError(w,404,"Checklist item not found");return}
 if *in.Completed {
  _,err=tx.Exec(r.Context(),`INSERT INTO family_routine_progress
    (routine_id,user_id,step_id,occurrence_date,step_title_snapshot,completed_by)
    VALUES($1,$2,$3,$4::date,$5,$6)
    ON CONFLICT(routine_id,user_id,step_id,occurrence_date) DO NOTHING`,
    id,assigned,stepID,day.Format("2006-01-02"),stepTitle,actor.ID)
 }else{
  _,err=tx.Exec(r.Context(),`DELETE FROM family_routine_progress
    WHERE routine_id=$1 AND user_id=$2 AND step_id=$3 AND occurrence_date=$4::date`,
    id,assigned,stepID,day.Format("2006-01-02"))
 }
 if err!=nil{writeError(w,500,"Could not update checklist");return}
 if control.Review=="rejected"{
  _,err=tx.Exec(r.Context(),"UPDATE family_routine_occurrence_controls SET review_status='pending',review_note='',reviewed_by=NULL,reviewed_at=NULL,updated_at=now(),updated_by=$4 WHERE routine_id=$1 AND user_id=$2 AND occurrence_date=$3::date",id,assigned,day.Format("2006-01-02"),actor.ID)
  if err!=nil{writeError(w,500,"Could not reset routine review");return}
 }
 if err=tx.Commit(r.Context());err!=nil{writeError(w,500,"Could not save checklist");return}
 s.audit(r,"update","routine_step",&id,"Updated routine checklist",map[string]any{
  "step_id":stepID,"assigned_to":assigned,"date":day.Format("2006-01-02"),"completed":*in.Completed,
 })
 writeJSON(w,200,map[string]any{"routine_id":id,"step_id":stepID,
  "date":day.Format("2006-01-02"),"completed":*in.Completed})
}
