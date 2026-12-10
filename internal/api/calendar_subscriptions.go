package api

import(
 "context"
 "crypto/sha256"
 "errors"
 "net/http"
 "strings"
 "time"

 "github.com/gigabytegrove/calden/internal/secrets"
 "github.com/google/uuid"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgxpool"
)
func subscriptionMaster(master []byte)[]byte{
 if len(master)<32{return nil}
 sum:=sha256.Sum256(append(append([]byte{},master...),[]byte("/calden/calendar-subscription/v1")...));return sum[:]
}
type subscriptionInput struct{
 Name string `json:"name"`
 URL string `json:"url"`
 Color string `json:"color"`
 Enabled bool `json:"enabled"`
 Interval int `json:"interval_minutes"`
 SchoolSubject *uuid.UUID `json:"school_subject_id"`
}
type subscriptionView struct{
 ID uuid.UUID `json:"id"`
 CalendarID uuid.UUID `json:"calendar_id"`
 Name string `json:"name"`
 Color string `json:"color"`
 Enabled bool `json:"enabled"`
 Interval int `json:"interval_minutes"`
 SchoolSubject *uuid.UUID `json:"school_subject_id"`
 LastSync *time.Time `json:"last_sync"`
 LastSuccess *time.Time `json:"last_success"`
 NextSync time.Time `json:"next_sync"`
 Error string `json:"last_error"`
}
func(s *server) listCalendarSubscriptions(w http.ResponseWriter,r *http.Request){
 rows,err:=s.db.Query(r.Context(),`SELECT s.id,s.calendar_id,c.name,c.color,s.enabled,s.interval_minutes,s.school_subject_id,s.last_sync,s.last_success,s.next_sync,s.last_error
 FROM calendar_subscriptions s JOIN calendars c ON c.id=s.calendar_id ORDER BY c.name,s.id`)
 if err!=nil{writeError(w,500,"Could not load subscriptions");return};defer rows.Close()
 items:=[]subscriptionView{}
 for rows.Next(){var v subscriptionView;if err=rows.Scan(&v.ID,&v.CalendarID,&v.Name,&v.Color,&v.Enabled,&v.Interval,&v.SchoolSubject,&v.LastSync,&v.LastSuccess,&v.NextSync,&v.Error);err!=nil{break};items=append(items,v)}
 if err==nil{err=rows.Err()};if err!=nil{writeError(w,500,"Could not read subscriptions");return}
 w.Header().Set("Cache-Control","no-store");writeJSON(w,200,map[string]any{"items":items})
}
func(s *server) validateSubscriptionInput(w http.ResponseWriter,r *http.Request,in *subscriptionInput,create bool)(string,bool){
 r.Body=http.MaxBytesReader(w,r.Body,8192)
 if decode(r,in)!=nil{writeError(w,400,"Check subscription settings");return "",false}
 in.Name=strings.TrimSpace(in.Name)
 if len(in.Name)<1||len(in.Name)>100||!validColor(in.Color)||in.Interval<15||in.Interval>1440{writeError(w,400,"Choose a name, color and refresh interval of 15–1440 minutes");return "",false}
 if in.SchoolSubject!=nil{
  var ok bool
  err:=s.db.QueryRow(r.Context(),"SELECT EXISTS(SELECT 1 FROM family_care_subjects WHERE id=$1 AND kind='school' AND NOT archived)",*in.SchoolSubject).Scan(&ok)
  if err!=nil{writeError(w,500,"Could not check school record");return "",false}
  if !ok{writeError(w,400,"Choose an active school record");return "",false}
 }
 if !create&&strings.TrimSpace(in.URL)==""{return "",true}
 raw,err:=subscriptionURL(in.URL);if err!=nil{writeError(w,400,err.Error());return "",false}
 sealed,err:=secrets.Seal(subscriptionMaster(s.jwtSecret),raw);if err!=nil{writeError(w,500,"Could not secure calendar URL");return "",false}
 return sealed,true
}
func(s *server) createCalendarSubscription(w http.ResponseWriter,r *http.Request){
 var in subscriptionInput;sealed,ok:=s.validateSubscriptionInput(w,r,&in,true);if !ok{return}
 tx,err:=s.db.Begin(r.Context());if err!=nil{writeError(w,500,"Could not create subscription");return};defer tx.Rollback(r.Context())
 var calendar,id uuid.UUID;a:=currentActor(r)
 err=tx.QueryRow(r.Context(),`INSERT INTO calendars(name,color,icon,description,calendar_type,created_by)
 VALUES($1,$2,'calendar','External calendar subscription (read only)','standard',$3) RETURNING id`,in.Name,in.Color,a.ID).Scan(&calendar)
 if err==nil{err=tx.QueryRow(r.Context(),`INSERT INTO calendar_subscriptions(calendar_id,created_by,school_subject_id,sealed_url,enabled,interval_minutes)
 VALUES($1,$2,$3,$4,$5,$6) RETURNING id`,calendar,a.ID,in.SchoolSubject,sealed,in.Enabled,in.Interval).Scan(&id)}
 if err==nil{err=tx.Commit(r.Context())};if err!=nil{writeError(w,500,"Could not save subscription");return}
 s.audit(r,"create","calendar_subscription",&id,"Created read-only calendar subscription",nil)
 writeJSON(w,201,map[string]any{"id":id,"calendar_id":calendar})
}
func(s *server) updateCalendarSubscription(w http.ResponseWriter,r *http.Request){
 id,err:=uuid.Parse(r.PathValue("id"));if err!=nil{writeError(w,400,"Invalid subscription");return}
 var in subscriptionInput;sealed,ok:=s.validateSubscriptionInput(w,r,&in,false);if !ok{return}
 tx,err:=s.db.Begin(r.Context());if err!=nil{writeError(w,500,"Could not update subscription");return};defer tx.Rollback(r.Context())
 var calendar uuid.UUID
 err=tx.QueryRow(r.Context(),`UPDATE calendar_subscriptions SET school_subject_id=$2,enabled=$3,interval_minutes=$4,
 sealed_url=CASE WHEN $5='' THEN sealed_url ELSE $5 END,
 etag=CASE WHEN $5='' THEN etag ELSE '' END,last_modified=CASE WHEN $5='' THEN last_modified ELSE '' END,
 next_sync=now(),sync_token=gen_random_uuid(),updated_at=now() WHERE id=$1 RETURNING calendar_id`,id,in.SchoolSubject,in.Enabled,in.Interval,sealed).Scan(&calendar)
 if errors.Is(err,pgx.ErrNoRows){writeError(w,404,"Subscription not found");return}
 if err==nil{_,err=tx.Exec(r.Context(),"UPDATE calendars SET name=$2,color=$3,updated_at=now() WHERE id=$1",calendar,in.Name,in.Color)}
 if err==nil{err=tx.Commit(r.Context())};if err!=nil{writeError(w,500,"Could not update subscription");return}
 s.audit(r,"update","calendar_subscription",&id,"Updated calendar subscription",nil);writeJSON(w,200,map[string]any{"id":id})
}
func(s *server) deleteCalendarSubscription(w http.ResponseWriter,r *http.Request){
 id,err:=uuid.Parse(r.PathValue("id"));if err!=nil{writeError(w,400,"Invalid subscription");return}
 // The dedicated calendar belongs to the feed. Existing household calendars are untouched.
 tx,err:=s.db.Begin(r.Context());if err!=nil{writeError(w,500,"Could not remove subscription");return};defer tx.Rollback(r.Context())
 var calendar uuid.UUID
 err=tx.QueryRow(r.Context(),"SELECT calendar_id FROM calendar_subscriptions WHERE id=$1 FOR UPDATE",id).Scan(&calendar)
 if errors.Is(err,pgx.ErrNoRows){writeError(w,404,"Subscription not found");return}
 if err==nil{_,err=tx.Exec(r.Context(),"DELETE FROM event_occurrence_exceptions WHERE event_id IN (SELECT id FROM events WHERE calendar_id=$1)",calendar)}
 if err==nil{_,err=tx.Exec(r.Context(),"DELETE FROM calendars WHERE id=$1",calendar)}
 if err==nil{err=tx.Commit(r.Context())}
 if err!=nil{writeError(w,500,"Could not remove subscription");return}
 s.audit(r,"delete","calendar_subscription",&id,"Removed subscribed calendar and its imported events",nil);w.WriteHeader(204)
}
func(s *server) queueCalendarSubscription(w http.ResponseWriter,r *http.Request){
 id,err:=uuid.Parse(r.PathValue("id"));if err!=nil{writeError(w,400,"Invalid subscription");return}
 tag,err:=s.db.Exec(r.Context(),"UPDATE calendar_subscriptions SET next_sync=now() WHERE id=$1 AND enabled",id)
 if err!=nil{writeError(w,500,"Could not queue refresh");return}
 if tag.RowsAffected()!=1{writeError(w,409,"Enable this subscription before refreshing");return}
 writeJSON(w,202,map[string]bool{"queued":true})
}
func(s *server) schoolCalendarSubscriptions(w http.ResponseWriter,r *http.Request){
 kind,ok:=s.careKind(w,r);if !ok{return};if kind!="school"{writeError(w,404,"School record not found");return}
 subject,ok:=s.careSubjectAccess(w,r,kind,false);if !ok{return}
 a:=currentActor(r)
 rows,err:=s.db.Query(r.Context(),`SELECT c.id,c.name,s.enabled,s.last_success,s.last_error FROM calendar_subscriptions s JOIN calendars c ON c.id=s.calendar_id
 WHERE s.school_subject_id=$1 AND ($2 IN ('admin','planner') OR EXISTS(SELECT 1 FROM calendar_permissions p WHERE p.calendar_id=c.id AND p.user_id=$3 AND p.can_view))
 ORDER BY c.name`,subject,a.Role,a.ID)
 if err!=nil{writeError(w,500,"Could not load linked calendars");return};defer rows.Close()
 items:=[]map[string]any{}
 for rows.Next(){var id uuid.UUID;var name,detail string;var enabled bool;var success *time.Time
  if err=rows.Scan(&id,&name,&enabled,&success,&detail);err!=nil{break};items=append(items,map[string]any{"calendar_id":id,"name":name,"enabled":enabled,"last_success":success,"last_error":detail})
 }
 if err==nil{err=rows.Err()};if err!=nil{writeError(w,500,"Could not read linked calendars");return};writeJSON(w,200,map[string]any{"items":items})
}
type subscriptionJob struct{ID,CalendarID,Owner,Token uuid.UUID;SealedURL,ETag,Modified string}
func StartCalendarSubscriptionSync(ctx context.Context,db *pgxpool.Pool,master []byte){
 s:=&server{db:db,jwtSecret:master}
 go func(){
  ticker:=time.NewTicker(time.Minute);defer ticker.Stop()
  for{select{case <-ctx.Done():return;case <-ticker.C:s.processCalendarSubscriptions(ctx)}}
 }()
}
func(s *server) processCalendarSubscriptions(ctx context.Context){
 // Claim a bounded batch with a lease; concurrent workers cannot update the same lease.
 rows,err:=s.db.Query(ctx,`WITH due AS (
 SELECT s.id FROM calendar_subscriptions s JOIN users u ON u.id=s.created_by
 WHERE s.enabled AND s.next_sync<=now() AND u.active AND u.role='admin' AND NOT u.is_child
 ORDER BY s.next_sync LIMIT 3 FOR UPDATE OF s SKIP LOCKED
 ) UPDATE calendar_subscriptions s SET next_sync=now()+make_interval(mins=>s.interval_minutes),sync_token=gen_random_uuid()
 FROM due WHERE s.id=due.id RETURNING s.id,s.calendar_id,s.created_by,s.sync_token,s.sealed_url,s.etag,s.last_modified`)
 if err!=nil{return}
 jobs:=[]subscriptionJob{}
 for rows.Next(){var j subscriptionJob;if rows.Scan(&j.ID,&j.CalendarID,&j.Owner,&j.Token,&j.SealedURL,&j.ETag,&j.Modified)==nil{jobs=append(jobs,j)}}
 rows.Close()
 for _,job:=range jobs{
  if ctx.Err()!=nil{return}
  run,cancel:=context.WithTimeout(ctx,60*time.Second)
  err=s.syncCalendarSubscription(run,job);cancel()
  if err!=nil&&ctx.Err()==nil{
   // No remote response, SQL or credential is ever included in status.
   _,_=s.db.Exec(ctx,"UPDATE calendar_subscriptions SET last_sync=now(),last_error=$3 WHERE id=$1 AND sync_token=$2",job.ID,job.Token,"Refresh failed; previous calendar retained. Check the HTTPS feed URL and calendar format.")
  }
 }
}
func(s *server) syncCalendarSubscription(ctx context.Context,j subscriptionJob)error{
 raw,err:=secrets.Open(subscriptionMaster(s.jwtSecret),j.SealedURL);if err!=nil{return err}
 feed,err:=fetchSubscription(ctx,raw,j.ETag,j.Modified);if err!=nil{return err}
 var groups map[string]subscriptionGroup
 if !feed.Unchanged{groups,err=parseSubscriptionFeed(feed.Data,s.householdLocation(ctx));if err!=nil{return err}}
 tx,err:=s.db.Begin(ctx);if err!=nil{return err};defer tx.Rollback(ctx)
 var id uuid.UUID
 err=tx.QueryRow(ctx,"SELECT id FROM calendar_subscriptions WHERE id=$1 AND sync_token=$2 AND enabled FOR UPDATE",j.ID,j.Token).Scan(&id)
 if err!=nil{return err}
 if !feed.Unchanged{
  rows,err:=tx.Query(ctx,"SELECT external_uid,event_hash FROM calendar_subscription_events WHERE subscription_id=$1",j.ID);if err!=nil{return err}
  previous:=map[string]string{}
  for rows.Next(){var uid,hash string;if err=rows.Scan(&uid,&hash);err!=nil{break};previous[uid]=hash}
  if err==nil{err=rows.Err()};rows.Close();if err!=nil{return err}
  for uid,g:=range groups{
   if previous[uid]==g.Hash{continue}
   if _,err=s.importParsedCalendar(ctx,tx,j.CalendarID,g.Calendar,actor{ID:j.Owner,Role:"member"});err!=nil{return err}
   _,err=tx.Exec(ctx,`INSERT INTO calendar_subscription_events(subscription_id,external_uid,event_hash) VALUES($1,$2,$3)
   ON CONFLICT(subscription_id,external_uid) DO UPDATE SET event_hash=EXCLUDED.event_hash`,j.ID,uid,g.Hash);if err!=nil{return err}
  }
  for uid:=range previous{
   if _,ok:=groups[uid];ok{continue}
   // Recurrence overrides refer to the parent; delete exceptions explicitly.
   _,err=tx.Exec(ctx,`DELETE FROM event_occurrence_exceptions WHERE event_id IN (SELECT id FROM events WHERE calendar_id=$1 AND external_uid=$2 AND recurrence_parent_id IS NULL)`,j.CalendarID,uid);if err!=nil{return err}
   _,err=tx.Exec(ctx,`DELETE FROM events WHERE calendar_id=$1 AND recurrence_parent_id IN (SELECT id FROM events WHERE calendar_id=$1 AND external_uid=$2 AND recurrence_parent_id IS NULL)`,j.CalendarID,uid);if err!=nil{return err}
   _,err=tx.Exec(ctx,"DELETE FROM events WHERE calendar_id=$1 AND external_uid=$2 AND recurrence_parent_id IS NULL",j.CalendarID,uid);if err!=nil{return err}
   _,err=tx.Exec(ctx,"DELETE FROM calendar_subscription_events WHERE subscription_id=$1 AND external_uid=$2",j.ID,uid);if err!=nil{return err}
  }
 }
 _,err=tx.Exec(ctx,"UPDATE calendar_subscriptions SET etag=$2,last_modified=$3,last_sync=now(),last_success=now(),last_error='' WHERE id=$1",j.ID,feed.ETag,feed.Modified)
 if err!=nil{return err};return tx.Commit(ctx)
}
