package api

import(
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/url"
 "strings"
 "time"

 "github.com/gigabytegrove/calden/internal/secrets"
 "github.com/google/uuid"
 "github.com/jackc/pgx/v5/pgxpool"
)
const graphBase="https://graph.microsoft.com/v1.0"
var errGraphTooLarge=errors.New("Graph response too large")
func microsoftGraphURL(raw string,delta bool)bool{
 u,err:=url.Parse(raw)
 if err!=nil||u.Scheme!="https"||u.Host!="graph.microsoft.com"||u.User!=nil||u.Fragment!=""||len(raw)>16384{return false}
 path:=strings.ToLower(u.Path)
 if delta{return strings.HasPrefix(path,"/v1.0/me/mailfolders/")&&strings.HasSuffix(path,"/messages/delta")&&!strings.Contains(path,"..")}
 return strings.HasPrefix(path,"/v1.0/me/messages/")&&strings.HasSuffix(path,"/$value")&&!strings.Contains(path,"..")&&u.RawQuery==""
}
func microsoftGraphGet(ctx context.Context,access,target string,delta bool,limit int64)([]byte,error){
 if !microsoftGraphURL(target,delta){return nil,errors.New("Invalid Microsoft Graph URL")}
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,target,nil);if err!=nil{return nil,err}
 req.Header.Set("Authorization","Bearer "+access);req.Header.Set("Prefer",`IdType="ImmutableId"`)
 if delta{req.Header.Add("Prefer","odata.maxpagesize=5");req.Header.Set("Accept","application/json")}
 response,err:=microsoftHTTPClient(9*time.Second).Do(req);if err!=nil{return nil,errors.New("Microsoft Graph unavailable")};defer response.Body.Close()
 if response.StatusCode==http.StatusUnauthorized||response.StatusCode==http.StatusForbidden{return nil,errMicrosoftReconnect}
 if response.StatusCode==http.StatusGone&&delta{return nil,errMicrosoftDeltaExpired}
 if response.StatusCode==http.StatusNotFound&&!delta{return nil,errMicrosoftMessageGone}
 if response.StatusCode!=200{return nil,errors.New("Microsoft Graph request failed")}
 data,err:=io.ReadAll(io.LimitReader(response.Body,limit+1));if err!=nil{return nil,err};if int64(len(data))>limit{return nil,errGraphTooLarge};return data,nil
}
var errMicrosoftDeltaExpired=errors.New("Microsoft delta cursor expired")
var errMicrosoftMessageGone=errors.New("Message no longer exists")
type microsoftMailJob struct{Owner,Token uuid.UUID;Refresh,Cursor string;Since time.Time}
func StartMicrosoftPackageMailSync(ctx context.Context,db *pgxpool.Pool,master []byte){
 s:=&server{db:db,jwtSecret:master}
 go func(){ticker:=time.NewTicker(time.Minute);defer ticker.Stop();for{select{case <-ctx.Done():return;case <-ticker.C:s.processMicrosoftMail(ctx)}}}()
}
func(s *server) processMicrosoftMail(ctx context.Context){
 _,_=s.db.Exec(ctx,"DELETE FROM microsoft_mail_pending WHERE expires_at<=now()")
 config,err:=s.loadMicrosoftConfig(ctx);if err!=nil||!config.Enabled{return}
 rows,err:=s.db.Query(ctx,`WITH due AS (
 SELECT m.owner_id FROM microsoft_mail_connections m JOIN users u ON u.id=m.owner_id
 WHERE m.enabled AND m.next_scan<=now() AND u.active AND NOT u.is_child AND u.role!='restricted'
 AND COALESCE((SELECT value='true' FROM app_settings WHERE key='packages_enabled'),false)
 AND EXISTS(SELECT 1 FROM microsoft_mail_config WHERE singleton AND enabled AND generation=$1)
 ORDER BY m.next_scan LIMIT 3 FOR UPDATE OF m SKIP LOCKED
 ) UPDATE microsoft_mail_connections m SET next_scan=now()+interval '5 minutes',scan_token=gen_random_uuid()
 FROM due WHERE m.owner_id=due.owner_id
 RETURNING m.owner_id,m.scan_token,m.sealed_refresh_token,m.sealed_cursor,m.initial_since`,config.Generation)
 if err!=nil{return};jobs:=[]microsoftMailJob{}
 for rows.Next(){var j microsoftMailJob;if rows.Scan(&j.Owner,&j.Token,&j.Refresh,&j.Cursor,&j.Since)==nil{jobs=append(jobs,j)}};rows.Close()
 for _,job:=range jobs{
  if ctx.Err()!=nil{return}
  run,cancel:=context.WithTimeout(ctx,65*time.Second);err=s.scanMicrosoftMailbox(run,config,job);cancel()
  if err!=nil&&ctx.Err()==nil{
   detail:="Microsoft mailbox check failed; existing packages retained. Will retry."
   disable:=errors.Is(err,errMicrosoftReconnect)
   if disable{detail="Microsoft authorization expired or was revoked. Reconnect this mailbox."}
   if errors.Is(err,errMicrosoftDeltaExpired){
    // Reinitialize a bounded recent window. Existing tracking IDs deduplicate reimports.
    _,_=s.db.Exec(ctx,"UPDATE microsoft_mail_connections SET sealed_cursor='',initial_since=now()-interval '30 days',next_scan=now()+interval '1 minute',last_scan=now(),last_error='Microsoft cursor expired; rebuilding recent inbox index' WHERE owner_id=$1 AND scan_token=$2",job.Owner,job.Token);continue
   }
   _,_=s.db.Exec(ctx,"UPDATE microsoft_mail_connections SET last_scan=now(),last_error=$3,enabled=CASE WHEN $4 THEN false ELSE enabled END WHERE owner_id=$1 AND scan_token=$2",job.Owner,job.Token,detail,disable)
  }
 }
}
func(s *server) scanMicrosoftMailbox(ctx context.Context,c microsoftConfig,j microsoftMailJob)error{
 master:=microsoftMaster(s.jwtSecret)
 refresh,err:=secrets.Open(master,j.Refresh);if err!=nil{return err}
 token,err:=s.microsoftTokenRequest(ctx,c,url.Values{"grant_type":{"refresh_token"},"refresh_token":{refresh}});if err!=nil{return err}
 if token.RefreshToken!=""{
  sealed,err:=secrets.Seal(master,token.RefreshToken);if err!=nil{return err}
  tag,err:=s.db.Exec(ctx,"UPDATE microsoft_mail_connections SET sealed_refresh_token=$3,updated_at=now() WHERE owner_id=$1 AND scan_token=$2 AND enabled",j.Owner,j.Token,sealed)
  if err!=nil||tag.RowsAffected()!=1{return errors.New("Mailbox configuration changed")}
 }
 target:=""
 if j.Cursor!=""{target,err=secrets.Open(master,j.Cursor);if err!=nil{return err}}else{
  params:=url.Values{"$select":{"id,receivedDateTime"},"$filter":{"receivedDateTime ge "+j.Since.UTC().Format(time.RFC3339)},"changeType":{"created"}}
  target=graphBase+"/me/mailFolders/inbox/messages/delta?"+params.Encode()
 }
 raw,err:=microsoftGraphGet(ctx,token.AccessToken,target,true,2<<20);if err!=nil{return err}
 var page struct{
  Value []struct{ID string `json:"id"`;Received time.Time `json:"receivedDateTime"`;Removed json.RawMessage `json:"@removed"`} `json:"value"`
  Next string `json:"@odata.nextLink"`
  Delta string `json:"@odata.deltaLink"`
 }
 if json.Unmarshal(raw,&page)!=nil||page.Value==nil||len(page.Value)>100{return errors.New("Invalid Microsoft delta page")}
 next:=page.Next;more:=next!="";if !more{next=page.Delta}
 if !microsoftGraphURL(next,true){return errors.New("Invalid Microsoft delta cursor")}
 imported,skipped:=0,0
 for _,message:=range page.Value{
  if len(message.Removed)>0||message.ID==""||len(message.ID)>1024||(!message.Received.IsZero()&&message.Received.Before(j.Since)){continue}
  mimeData,err:=microsoftGraphGet(ctx,token.AccessToken,graphBase+"/me/messages/"+url.PathEscape(message.ID)+"/$value",false,packageMailMaxMessage)
  if errors.Is(err,errGraphTooLarge)||errors.Is(err,errMicrosoftMessageGone){skipped++;continue}
  if err!=nil{return err}
  // A malformed email must not permanently block the delta page.
  if _,_,err=extractEmailPackages(string(mimeData));err!=nil{skipped++;continue}
  result,err:=s.storePackageMailRawScoped(ctx,j.Owner,string(mimeData),&j.Token);if err!=nil{return err};imported+=result.Created
 }
 sealed,err:=secrets.Seal(master,next);if err!=nil{return err}
 detail:="";if skipped>0{detail="Oversized, unavailable or invalid messages were skipped."}
 tag,err:=s.db.Exec(ctx,`UPDATE microsoft_mail_connections SET sealed_cursor=$3,last_scan=now(),last_error=$4,last_imported=$5,
 next_scan=now()+CASE WHEN $6 THEN interval '1 minute' ELSE interval '5 minutes' END,updated_at=now()
 WHERE owner_id=$1 AND scan_token=$2 AND enabled`,j.Owner,j.Token,sealed,detail,imported,more)
 if err!=nil||tag.RowsAffected()!=1{return errors.New("Mailbox configuration changed")};return nil
}
