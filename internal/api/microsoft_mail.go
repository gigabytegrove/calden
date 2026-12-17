package api

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/url"
 "strings"
 "time"

 "github.com/gigabytegrove/calden/internal/secrets"
 "github.com/google/uuid"
 "github.com/jackc/pgx/v5"
)

const microsoftCallbackPath="/api/packages/microsoft/callback"
const microsoftCookie="calden_microsoft_oauth"
const microsoftScope="offline_access https://graph.microsoft.com/Mail.Read"
func microsoftMaster(master []byte)[]byte{if len(master)<32{return nil};sum:=sha256.Sum256(append(append([]byte{},master...),[]byte("/calden/microsoft-mail/v1")...));return sum[:]}
func microsoftRandom()(string,error){raw:=make([]byte,32);if _,err:=rand.Read(raw);err!=nil{return "",err};return base64.RawURLEncoding.EncodeToString(raw),nil}
func microsoftHash(s string)string{sum:=sha256.Sum256([]byte(s));return hex.EncodeToString(sum[:])}
func microsoftChallenge(s string)string{sum:=sha256.Sum256([]byte(s));return base64.RawURLEncoding.EncodeToString(sum[:])}
func microsoftTenant(raw string)(string,bool){
 raw=strings.ToLower(strings.TrimSpace(raw))
 switch raw{case "common","organizations","consumers":return raw,true}
 id,err:=uuid.Parse(raw);if err!=nil||id==uuid.Nil{return "",false};return id.String(),true
}
func microsoftRedirect(raw string)(string,error){
 raw=strings.TrimSpace(raw);u,err:=url.Parse(raw)
 if err!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.Path!=microsoftCallbackPath||u.RawPath!=""||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||strings.ContainsAny(u.Host,"\\\r\n")||len(raw)>2048{return "",errors.New("Use an HTTPS Calden URL ending in "+microsoftCallbackPath)}
 return u.String(),nil
}
type microsoftConfig struct{ClientID,Generation uuid.UUID;Tenant,RedirectURI,SealedSecret string;Enabled bool}
func(s *server) loadMicrosoftConfig(ctx context.Context)(microsoftConfig,error){
 var c microsoftConfig
 err:=s.db.QueryRow(ctx,"SELECT client_id,tenant,redirect_uri,sealed_client_secret,enabled,generation FROM microsoft_mail_config WHERE singleton").Scan(&c.ClientID,&c.Tenant,&c.RedirectURI,&c.SealedSecret,&c.Enabled,&c.Generation)
 return c,err
}
func(s *server) microsoftMailConfig(w http.ResponseWriter,r *http.Request){
 c,err:=s.loadMicrosoftConfig(r.Context())
 if errors.Is(err,pgx.ErrNoRows){writeJSON(w,200,map[string]any{"configured":false,"enabled":false});return}
 if err!=nil{writeError(w,500,"Could not load Microsoft OAuth configuration");return}
 w.Header().Set("Cache-Control","no-store");writeJSON(w,200,map[string]any{"configured":true,"client_id":c.ClientID,"tenant":c.Tenant,"redirect_uri":c.RedirectURI,"enabled":c.Enabled})
}
func(s *server) saveMicrosoftMailConfig(w http.ResponseWriter,r *http.Request){
 var in struct{ClientID uuid.UUID `json:"client_id"`;Tenant string `json:"tenant"`;RedirectURI string `json:"redirect_uri"`;Secret string `json:"client_secret"`;Enabled bool `json:"enabled"`}
 r.Body=http.MaxBytesReader(w,r.Body,8192)
 if decode(r,&in)!=nil||in.ClientID==uuid.Nil||len(in.Secret)>4096||strings.ContainsAny(in.Secret,"\r\n\x00"){writeError(w,400,"Check the Microsoft app registration");return}
 tenant,ok:=microsoftTenant(in.Tenant);if !ok{writeError(w,400,"Use common, organizations, consumers or a tenant UUID");return}
 redirect,err:=microsoftRedirect(in.RedirectURI);if err!=nil{writeError(w,400,err.Error());return}
 old,err:=s.loadMicrosoftConfig(r.Context());if err!=nil&&!errors.Is(err,pgx.ErrNoRows){writeError(w,500,"Could not load Microsoft configuration");return}
 changed:=old.Generation!=uuid.Nil&&(old.ClientID!=in.ClientID||old.Tenant!=tenant)
 sealed:=old.SealedSecret
 if in.Secret!=""{sealed,err=secrets.Seal(microsoftMaster(s.jwtSecret),in.Secret);if err!=nil{writeError(w,500,"Could not secure client secret");return}}else if sealed==""||changed{writeError(w,400,"Enter the app registration client secret");return}
 tx,err:=s.db.Begin(r.Context());if err!=nil{writeError(w,500,"Could not save Microsoft configuration");return};defer tx.Rollback(r.Context())
 var generation uuid.UUID
 if old.Generation!=uuid.Nil{
  err=tx.QueryRow(r.Context(),`UPDATE microsoft_mail_config SET client_id=$1,tenant=$2,redirect_uri=$3,sealed_client_secret=$4,enabled=$5,generation=gen_random_uuid(),updated_at=now()
   WHERE singleton AND generation=$6 RETURNING generation`,in.ClientID,tenant,redirect,sealed,in.Enabled,old.Generation).Scan(&generation)
 }else{
  err=tx.QueryRow(r.Context(),"INSERT INTO microsoft_mail_config(client_id,tenant,redirect_uri,sealed_client_secret,enabled) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING RETURNING generation",in.ClientID,tenant,redirect,sealed,in.Enabled).Scan(&generation)
 }
 if err!=nil{writeError(w,409,"Configuration changed; reload before saving");return}
 if _,err=tx.Exec(r.Context(),"DELETE FROM microsoft_mail_pending");err!=nil{writeError(w,500,"Could not reset pending authorization");return}
 if changed{_,err=tx.Exec(r.Context(),"DELETE FROM microsoft_mail_connections")}else{_,err=tx.Exec(r.Context(),"UPDATE microsoft_mail_connections SET scan_token=gen_random_uuid(),next_scan=now()")}
 if err!=nil{writeError(w,500,"Could not update mailbox connections");return}
 if err=tx.Commit(r.Context());err!=nil{writeError(w,500,"Could not save Microsoft configuration");return}
 s.audit(r,"update","integration",nil,"Updated Microsoft mailbox OAuth registration",nil);s.microsoftMailConfig(w,r)
}
func(s *server) requireMicrosoftMail(w http.ResponseWriter,r *http.Request)bool{
 if !s.requirePackages(w,r){return false};if !packageCanWrite(r){writeError(w,403,"Mailboxes require an adult account");return false};return true
}
func(s *server) microsoftMailStatus(w http.ResponseWriter,r *http.Request){
 if !s.requireMicrosoftMail(w,r){return}
 c,err:=s.loadMicrosoftConfig(r.Context())
 if err!=nil&&!errors.Is(err,pgx.ErrNoRows){writeError(w,500,"Could not load Microsoft mailbox");return}
 var enabled bool;var last *time.Time;var detail string;var count int
 err=s.db.QueryRow(r.Context(),"SELECT enabled,last_scan,last_error,last_imported FROM microsoft_mail_connections WHERE owner_id=$1",currentActor(r).ID).Scan(&enabled,&last,&detail,&count)
 connected:=err==nil
 if err!=nil&&!errors.Is(err,pgx.ErrNoRows){writeError(w,500,"Could not load Microsoft mailbox");return}
 w.Header().Set("Cache-Control","no-store");writeJSON(w,200,map[string]any{"available":c.Enabled,"connected":connected,"enabled":enabled,"last_scan":last,"last_error":detail,"last_imported":count})
}
func(s *server) authorizeMicrosoftMail(w http.ResponseWriter,r *http.Request){
 if !s.requireMicrosoftMail(w,r){return}
 c,err:=s.loadMicrosoftConfig(r.Context());if err!=nil||!c.Enabled{writeError(w,409,"Ask your administrator to configure Microsoft OAuth");return}
 redirect,err:=url.Parse(c.RedirectURI);if err!=nil{writeError(w,500,"Invalid registered redirect URL");return}
 if r.Header.Get("Origin")!=redirect.Scheme+"://"+redirect.Host{writeError(w,400,"Open Calden using its registered HTTPS address before connecting Microsoft");return}
 state,e1:=microsoftRandom();browser,e2:=microsoftRandom();verifier,e3:=microsoftRandom()
 if e1!=nil||e2!=nil||e3!=nil{writeError(w,500,"Could not create secure authorization");return}
 sealed,err:=secrets.Seal(microsoftMaster(s.jwtSecret),verifier);if err!=nil{writeError(w,500,"Could not prepare secure authorization");return}
 _,err=s.db.Exec(r.Context(),`INSERT INTO microsoft_mail_pending(owner_id,state_hash,browser_hash,sealed_verifier,config_generation,expires_at)
 VALUES($1,$2,$3,$4,$5,now()+interval '10 minutes')
 ON CONFLICT(owner_id) DO UPDATE SET state_hash=EXCLUDED.state_hash,browser_hash=EXCLUDED.browser_hash,sealed_verifier=EXCLUDED.sealed_verifier,
 config_generation=EXCLUDED.config_generation,expires_at=EXCLUDED.expires_at,claimed=false`,currentActor(r).ID,microsoftHash(state),microsoftHash(browser),sealed,c.Generation)
 if err!=nil{writeError(w,500,"Could not start Microsoft authorization");return}
 http.SetCookie(w,&http.Cookie{Name:microsoftCookie,Value:browser,Path:microsoftCallbackPath,Secure:true,HttpOnly:true,SameSite:http.SameSiteLaxMode,MaxAge:600})
 values:=url.Values{"client_id":{c.ClientID.String()},"response_type":{"code"},"response_mode":{"query"},"redirect_uri":{c.RedirectURI},"scope":{microsoftScope},"state":{state},"code_challenge":{microsoftChallenge(verifier)},"code_challenge_method":{"S256"},"prompt":{"select_account"}}
 w.Header().Set("Cache-Control","no-store");writeJSON(w,200,map[string]string{"authorization_url":"https://login.microsoftonline.com/"+c.Tenant+"/oauth2/v2.0/authorize?"+values.Encode()})
}
type microsoftToken struct{AccessToken string `json:"access_token"`;RefreshToken string `json:"refresh_token"`;TokenType string `json:"token_type"`;Error string `json:"error"`}
var errMicrosoftReconnect=errors.New("Microsoft authorization must be renewed")
func microsoftHTTPClient(timeout time.Duration)*http.Client{
 return &http.Client{Timeout:timeout,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
}
func(s *server) microsoftTokenRequest(ctx context.Context,c microsoftConfig,values url.Values)(microsoftToken,error){
 var result microsoftToken
 secret,err:=secrets.Open(microsoftMaster(s.jwtSecret),c.SealedSecret);if err!=nil{return result,err}
 values.Set("client_id",c.ClientID.String());values.Set("client_secret",secret);values.Set("scope",microsoftScope)
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,"https://login.microsoftonline.com/"+c.Tenant+"/oauth2/v2.0/token",strings.NewReader(values.Encode()));if err!=nil{return result,err}
 req.Header.Set("Content-Type","application/x-www-form-urlencoded");req.Header.Set("Accept","application/json")
 res,err:=microsoftHTTPClient(12*time.Second).Do(req);if err!=nil{return result,errors.New("Microsoft token service unavailable")};defer res.Body.Close()
 data,err:=io.ReadAll(io.LimitReader(res.Body,(128<<10)+1))
 if err!=nil||len(data)>128<<10||json.Unmarshal(data,&result)!=nil{return microsoftToken{},errors.New("Invalid Microsoft token response")}
 if res.StatusCode!=200{
  if result.Error=="invalid_grant"||result.Error=="interaction_required"||result.Error=="consent_required"{return microsoftToken{},errMicrosoftReconnect}
  return microsoftToken{},errors.New("Microsoft token exchange failed")
 }
 if !strings.EqualFold(result.TokenType,"Bearer")||result.AccessToken==""||len(result.AccessToken)>32768||len(result.RefreshToken)>32768{return microsoftToken{},errors.New("Invalid Microsoft access token")}
 return result,nil
}
func(s *server) microsoftMailCallback(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store");w.Header().Set("Referrer-Policy","no-referrer")
 cookie,err:=r.Cookie(microsoftCookie)
 http.SetCookie(w,&http.Cookie{Name:microsoftCookie,Value:"",Path:microsoftCallbackPath,Secure:true,HttpOnly:true,SameSite:http.SameSiteLaxMode,MaxAge:-1})
 finish:=func(status string){http.Redirect(w,r,"/packages?microsoft="+status,http.StatusSeeOther)}
 state:=r.URL.Query().Get("state")
 if err!=nil||len(state)!=43||len(cookie.Value)!=43{finish("failed");return}
 var owner,generation uuid.UUID;var sealed string
 err=s.db.QueryRow(r.Context(),`UPDATE microsoft_mail_pending SET claimed=true WHERE state_hash=$1 AND browser_hash=$2 AND NOT claimed AND expires_at>now()
 RETURNING owner_id,config_generation,sealed_verifier`,microsoftHash(state),microsoftHash(cookie.Value)).Scan(&owner,&generation,&sealed)
 if err!=nil{finish("failed");return}
 code:=r.URL.Query().Get("code")
 if r.URL.Query().Get("error")!=""||code==""||len(code)>8192{finish("cancelled");return}
 c,err:=s.loadMicrosoftConfig(r.Context());if err!=nil||!c.Enabled||c.Generation!=generation{finish("failed");return}
 verifier,err:=secrets.Open(microsoftMaster(s.jwtSecret),sealed);if err!=nil{finish("failed");return}
 tokens,err:=s.microsoftTokenRequest(r.Context(),c,url.Values{"grant_type":{"authorization_code"},"code":{code},"redirect_uri":{c.RedirectURI},"code_verifier":{verifier}})
 if err!=nil||tokens.RefreshToken==""{finish("failed");return}
 refresh,err:=secrets.Seal(microsoftMaster(s.jwtSecret),tokens.RefreshToken);if err!=nil{finish("failed");return}
 tx,err:=s.db.Begin(r.Context());if err!=nil{finish("failed");return};defer tx.Rollback(r.Context())
 var current uuid.UUID
 err=tx.QueryRow(r.Context(),"SELECT generation FROM microsoft_mail_config WHERE singleton AND enabled FOR SHARE").Scan(&current)
 if err!=nil||current!=generation{finish("failed");return}
 // Disconnect or a newer authorization invalidates the claimed flow before tokens are saved.
 tag,err:=tx.Exec(r.Context(),"DELETE FROM microsoft_mail_pending WHERE owner_id=$1 AND state_hash=$2 AND claimed AND expires_at>now()",owner,microsoftHash(state))
 if err!=nil||tag.RowsAffected()!=1{finish("failed");return}
 tag,err=tx.Exec(r.Context(),`INSERT INTO microsoft_mail_connections(owner_id,sealed_refresh_token)
 SELECT $1,$2 WHERE EXISTS(SELECT 1 FROM users WHERE id=$1 AND active AND NOT is_child AND role!='restricted')
 AND COALESCE((SELECT value='true' FROM app_settings WHERE key='packages_enabled'),false)
 ON CONFLICT(owner_id) DO UPDATE SET sealed_refresh_token=EXCLUDED.sealed_refresh_token,sealed_cursor='',initial_since=now()-interval '30 days',
 enabled=true,next_scan=now(),scan_token=gen_random_uuid(),last_error='',last_scan=NULL,last_imported=0,updated_at=now()`,owner,refresh)
 if err!=nil||tag.RowsAffected()!=1{finish("failed");return}
 if err=tx.Commit(r.Context());err!=nil{finish("failed");return}
 finish("connected")
}
func(s *server) setMicrosoftMailEnabled(w http.ResponseWriter,r *http.Request){
 if !s.requireMicrosoftMail(w,r){return}
 var in struct{Enabled *bool `json:"enabled"`}
 if decode(r,&in)!=nil||in.Enabled==nil{writeError(w,400,"Choose whether to enable mailbox scans");return}
 tag,err:=s.db.Exec(r.Context(),"UPDATE microsoft_mail_connections SET enabled=$2,scan_token=gen_random_uuid(),next_scan=now() WHERE owner_id=$1",currentActor(r).ID,*in.Enabled)
 if err!=nil{writeError(w,500,"Could not update mailbox");return};if tag.RowsAffected()!=1{writeError(w,404,"Connect a Microsoft mailbox first");return}
 writeJSON(w,200,map[string]bool{"enabled":*in.Enabled})
}
func(s *server) disconnectMicrosoftMail(w http.ResponseWriter,r *http.Request){
 if !s.requireMicrosoftMail(w,r){return}
 tx,err:=s.db.Begin(r.Context());if err!=nil{writeError(w,500,"Could not disconnect mailbox");return};defer tx.Rollback(r.Context())
 _,err=tx.Exec(r.Context(),"DELETE FROM microsoft_mail_pending WHERE owner_id=$1",currentActor(r).ID)
 if err==nil{_,err=tx.Exec(r.Context(),"DELETE FROM microsoft_mail_connections WHERE owner_id=$1",currentActor(r).ID)}
 if err==nil{err=tx.Commit(r.Context())};if err!=nil{writeError(w,500,"Could not disconnect mailbox");return}
 s.audit(r,"delete","integration",nil,"Disconnected own Microsoft package mailbox",nil);w.WriteHeader(204)
}
func(s *server) queueMicrosoftMail(w http.ResponseWriter,r *http.Request){
 if !s.requireMicrosoftMail(w,r){return}
 tag,err:=s.db.Exec(r.Context(),"UPDATE microsoft_mail_connections SET next_scan=now() WHERE owner_id=$1 AND enabled",currentActor(r).ID)
 if err!=nil{writeError(w,500,"Could not queue mailbox scan");return};if tag.RowsAffected()!=1{writeError(w,409,"Enable or reconnect your mailbox first");return}
 writeJSON(w,202,map[string]bool{"queued":true})
}
