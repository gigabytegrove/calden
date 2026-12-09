package api

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/url"
 "os"
 "regexp"
 "strings"
 "time"

 "github.com/gigabytegrove/calden/internal/secrets"
 "github.com/google/uuid"
 "github.com/jackc/pgx/v5"
)

var haEntityPattern=regexp.MustCompile(`^[a-z_][a-z0-9_]*\.[a-z0-9_]+$`)
func haEntityDomain(id string)string{
 if len(id)>255||!haEntityPattern.MatchString(id){return ""}
 domain,_,_:=strings.Cut(id,".")
 switch domain{case "light","switch","fan","sensor","binary_sensor","climate","weather","cover","lock":return domain}
 return ""
}
func haCanControl(id string)bool{switch haEntityDomain(id){case "light","switch","fan":return true};return false}
func haOrigin(raw string)(string,error){
 raw=strings.TrimSpace(raw);u,err:=url.Parse(raw)
 if err!=nil||u.Hostname()==""||u.User!=nil||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||(u.Path!=""&&u.Path!="/")||strings.ContainsAny(u.Host,"\\\r\n")||len(raw)>2048{return "",errors.New("Enter a Home Assistant server origin, without a path or credentials")}
 if u.Scheme!="https"&&!(u.Scheme=="http"&&os.Getenv("CALDEN_HOME_ASSISTANT_ALLOW_HTTP")=="true"){return "",errors.New("HTTPS is required unless the server administrator explicitly permits private HTTP")}
 return strings.TrimRight(raw,"/"),nil
}
func haMaster(master []byte)[]byte{if len(master)<32{return nil};sum:=sha256.Sum256(append(append([]byte{},master...),[]byte("/calden/home-assistant/v1")...));return sum[:]}
type haConnection struct{Origin,SealedToken string;Enabled bool;Generation uuid.UUID}
type haGrant struct{EntityID string `json:"entity_id"`;Label string `json:"label"`;ViewUsers []uuid.UUID `json:"view_users"`;ControlUsers []uuid.UUID `json:"control_users"`}
type haState struct{EntityID string `json:"entity_id"`;State string `json:"state"`;LastChanged string `json:"last_changed"`;Attributes struct{FriendlyName string `json:"friendly_name"`;Unit string `json:"unit_of_measurement"`} `json:"attributes"`}
func(s *server) loadHAConnection(ctx context.Context)(haConnection,error){
 var c haConnection
 err:=s.db.QueryRow(ctx,"SELECT origin,sealed_token,enabled,generation FROM home_assistant_config WHERE singleton").Scan(&c.Origin,&c.SealedToken,&c.Enabled,&c.Generation)
 return c,err
}
func(s *server) haGrants(ctx context.Context)([]haGrant,error){
 rows,err:=s.db.Query(ctx,"SELECT entity_id,label,view_users,control_users FROM home_assistant_grants ORDER BY label,entity_id");if err!=nil{return nil,err};defer rows.Close()
 items:=[]haGrant{}
 for rows.Next(){var g haGrant;if err=rows.Scan(&g.EntityID,&g.Label,&g.ViewUsers,&g.ControlUsers);err!=nil{break};items=append(items,g)}
 if err==nil{err=rows.Err()};return items,err
}
func haRequest(ctx context.Context,origin,token,method,path string,payload []byte)([]byte,error){
 checked,err:=haOrigin(origin);if err!=nil{return nil,err}
 req,err:=http.NewRequestWithContext(ctx,method,checked+path,bytes.NewReader(payload));if err!=nil{return nil,errors.New("Could not prepare Home Assistant request")}
 req.Header.Set("Authorization","Bearer "+token);req.Header.Set("Accept","application/json")
 if payload!=nil{req.Header.Set("Content-Type","application/json")}
 // No redirects and no environment proxy: the credential is sent only to the configured origin.
 transport:=&http.Transport{TLSHandshakeTimeout:5*time.Second,ResponseHeaderTimeout:8*time.Second,MaxResponseHeaderBytes:64<<10}
 defer transport.CloseIdleConnections()
 client:=http.Client{Transport:transport,Timeout:10*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 res,err:=client.Do(req);if err!=nil{return nil,errors.New("Home Assistant connection failed")}
 defer res.Body.Close()
 if res.StatusCode<200||res.StatusCode>=300{return nil,errors.New("Home Assistant rejected the request")}
 data,err:=io.ReadAll(io.LimitReader(res.Body,(8<<20)+1));if err!=nil||len(data)>8<<20||!json.Valid(data){return nil,errors.New("Invalid Home Assistant response")}
 return data,nil
}
func(s *server) haToken(c haConnection)(string,error){return secrets.Open(haMaster(s.jwtSecret),c.SealedToken)}
func(s *server) homeAssistantConfig(w http.ResponseWriter,r *http.Request){
 c,err:=s.loadHAConnection(r.Context())
 if errors.Is(err,pgx.ErrNoRows){writeJSON(w,200,map[string]any{"configured":false,"enabled":false,"grants":[]haGrant{}});return}
 if err!=nil{writeError(w,500,"Could not load Home Assistant configuration");return}
 grants,err:=s.haGrants(r.Context());if err!=nil{writeError(w,500,"Could not load device grants");return}
 w.Header().Set("Cache-Control","no-store");writeJSON(w,200,map[string]any{"configured":true,"origin":c.Origin,"enabled":c.Enabled,"grants":grants})
}
func(s *server) saveHomeAssistantConfig(w http.ResponseWriter,r *http.Request){
 var in struct{Origin string `json:"origin"`;Token string `json:"token"`;Enabled bool `json:"enabled"`}
 r.Body=http.MaxBytesReader(w,r.Body,8192)
 if decode(r,&in)!=nil||len(in.Token)>4096||strings.ContainsAny(in.Token,"\r\n\x00"){writeError(w,400,"Check connection details");return}
 origin,err:=haOrigin(in.Origin);if err!=nil{writeError(w,400,err.Error());return}
 old,err:=s.loadHAConnection(r.Context());if err!=nil&&!errors.Is(err,pgx.ErrNoRows){writeError(w,500,"Could not load connection");return}
 if in.Token==""{if old.Origin!=origin{writeError(w,400,"Enter a new access token for the new origin");return};in.Token,err=s.haToken(old);if err!=nil{writeError(w,400,"Enter a new access token");return}}
 if in.Token==""{writeError(w,400,"Enter a Home Assistant access token");return}
 raw,err:=haRequest(r.Context(),origin,in.Token,http.MethodGet,"/api/",nil)
 var check struct{Message string `json:"message"`}
 if err!=nil||json.Unmarshal(raw,&check)!=nil||check.Message!="API running."{writeError(w,502,"Home Assistant could not be verified; previous configuration retained");return}
 sealed,err:=secrets.Seal(haMaster(s.jwtSecret),in.Token);if err!=nil{writeError(w,500,"Could not secure token");return}
 tx,err:=s.db.Begin(r.Context());if err!=nil{writeError(w,500,"Could not save connection");return};defer tx.Rollback(r.Context())
 // The optimistic generation prevents a concurrent admin update from silently replacing this configuration.
 var generation uuid.UUID
 if old.Generation!=uuid.Nil{
  err=tx.QueryRow(r.Context(),`UPDATE home_assistant_config SET origin=$1,sealed_token=$2,enabled=$3,generation=gen_random_uuid(),updated_at=now()
  WHERE singleton AND generation=$4 RETURNING generation`,origin,sealed,in.Enabled,old.Generation).Scan(&generation)
 }else{
  err=tx.QueryRow(r.Context(),"INSERT INTO home_assistant_config(origin,sealed_token,enabled) VALUES($1,$2,$3) ON CONFLICT DO NOTHING RETURNING generation",origin,sealed,in.Enabled).Scan(&generation)
 }
 if err!=nil{writeError(w,409,"Connection changed; refresh before saving");return}
 if old.Origin!=""&&old.Origin!=origin{if _,err=tx.Exec(r.Context(),"DELETE FROM home_assistant_grants");err!=nil{writeError(w,500,"Could not reset previous device grants");return}}
 if err=tx.Commit(r.Context());err!=nil{writeError(w,500,"Could not save connection");return}
 s.audit(r,"update","integration",nil,"Updated Home Assistant connection",nil);s.homeAssistantConfig(w,r)
}
func(s *server) deleteHomeAssistantConfig(w http.ResponseWriter,r *http.Request){
 tx,err:=s.db.Begin(r.Context());if err!=nil{writeError(w,500,"Could not disconnect");return};defer tx.Rollback(r.Context())
 if _,err=tx.Exec(r.Context(),"DELETE FROM home_assistant_config");err==nil{_,err=tx.Exec(r.Context(),"DELETE FROM home_assistant_grants")}
 if err==nil{err=tx.Commit(r.Context())};if err!=nil{writeError(w,500,"Could not disconnect");return}
 s.audit(r,"delete","integration",nil,"Disconnected Home Assistant and removed grants",nil);w.WriteHeader(204)
}
func(s *server) haStates(ctx context.Context,c haConnection)([]haState,error){
 token,err:=s.haToken(c);if err!=nil{return nil,err}
 data,err:=haRequest(ctx,c.Origin,token,http.MethodGet,"/api/states",nil);if err!=nil{return nil,err}
 var states []haState;if json.Unmarshal(data,&states)!=nil||len(states)>20000{return nil,errors.New("Invalid Home Assistant states")}
 return states,nil
}
func(s *server) discoverHomeAssistant(w http.ResponseWriter,r *http.Request){
 c,err:=s.loadHAConnection(r.Context());if err!=nil{writeError(w,409,"Configure Home Assistant first");return}
 states,err:=s.haStates(r.Context(),c);if err!=nil{writeError(w,502,"Could not discover Home Assistant devices");return}
 items:=[]map[string]any{}
 for _,item:=range states{if haEntityDomain(item.EntityID)==""{continue};items=append(items,map[string]any{"entity_id":item.EntityID,"name":cleanText(item.Attributes.FriendlyName,120),"controllable":haCanControl(item.EntityID)})}
 w.Header().Set("Cache-Control","no-store");writeJSON(w,200,map[string]any{"items":items})
}
func haHasUser(users []uuid.UUID,id uuid.UUID)bool{for _,user:=range users{if user==id{return true}};return false}
func validHAGrant(g haGrant)bool{
 if haEntityDomain(g.EntityID)==""||len(strings.TrimSpace(g.Label))<1||len(g.Label)>120||len(g.ViewUsers)>100||len(g.ControlUsers)>100||len(g.ControlUsers)>0&&!haCanControl(g.EntityID){return false}
 for _,users:=range [][]uuid.UUID{g.ViewUsers,g.ControlUsers}{seen:=map[uuid.UUID]bool{};for _,id:=range users{if id==uuid.Nil||seen[id]{return false};seen[id]=true}}
 for _,id:=range g.ControlUsers{if !haHasUser(g.ViewUsers,id){return false}}
 return true
}
func(s *server) saveHomeAssistantGrant(w http.ResponseWriter,r *http.Request){
 var g haGrant;r.Body=http.MaxBytesReader(w,r.Body,16384)
 if decode(r,&g)!=nil{writeError(w,400,"Check the device grant");return}
 g.EntityID=r.PathValue("entity");g.Label=strings.TrimSpace(g.Label)
 if g.ViewUsers==nil{g.ViewUsers=[]uuid.UUID{}};if g.ControlUsers==nil{g.ControlUsers=[]uuid.UUID{}}
 if !validHAGrant(g){writeError(w,400,"Choose a supported device, label and valid permissions");return}
 c,err:=s.loadHAConnection(r.Context());if err!=nil{writeError(w,409,"Configure Home Assistant first");return}
 var valid int
 err=s.db.QueryRow(r.Context(),"SELECT count(*) FROM users WHERE id=ANY($1::uuid[]) AND active AND NOT is_child AND role!='restricted'",g.ViewUsers).Scan(&valid)
 if err!=nil||valid!=len(g.ViewUsers){writeError(w,400,"Choose active adult household members");return}
 token,err:=s.haToken(c);if err!=nil{writeError(w,502,"Home Assistant token unavailable");return}
 if _,err=haRequest(r.Context(),c.Origin,token,http.MethodGet,"/api/states/"+g.EntityID,nil);err!=nil{writeError(w,502,"Could not verify this device");return}
 tx,err:=s.db.Begin(r.Context());if err!=nil{writeError(w,500,"Could not save permissions");return};defer tx.Rollback(r.Context())
 var generation uuid.UUID
 err=tx.QueryRow(r.Context(),"SELECT generation FROM home_assistant_config WHERE singleton FOR UPDATE").Scan(&generation)
 if err!=nil||generation!=c.Generation{writeError(w,409,"Connection changed; refresh before saving");return}
 var count int
 if err=tx.QueryRow(r.Context(),"SELECT count(*) FROM home_assistant_grants WHERE entity_id<>$1",g.EntityID).Scan(&count);err!=nil||count>=64{writeError(w,409,"At most 64 devices can be configured");return}
 _,err=tx.Exec(r.Context(),`INSERT INTO home_assistant_grants(entity_id,label,view_users,control_users) VALUES($1,$2,$3,$4)
 ON CONFLICT(entity_id) DO UPDATE SET label=EXCLUDED.label,view_users=EXCLUDED.view_users,control_users=EXCLUDED.control_users,updated_at=now()`,g.EntityID,g.Label,g.ViewUsers,g.ControlUsers)
 if err==nil{err=tx.Commit(r.Context())};if err!=nil{writeError(w,500,"Could not save permissions");return}
 s.audit(r,"permissions","integration",nil,"Updated Home Assistant device permissions",map[string]any{"entity_id":g.EntityID});writeJSON(w,200,g)
}
func(s *server) deleteHomeAssistantGrant(w http.ResponseWriter,r *http.Request){
 id:=r.PathValue("entity")
 if haEntityDomain(id)==""{writeError(w,400,"Invalid device");return}
 tag,err:=s.db.Exec(r.Context(),"DELETE FROM home_assistant_grants WHERE entity_id=$1",id)
 if err!=nil{writeError(w,500,"Could not revoke device access");return};if tag.RowsAffected()!=1{writeError(w,404,"Device grant not found");return}
 s.audit(r,"permissions","integration",nil,"Revoked Home Assistant device permissions",map[string]any{"entity_id":id});w.WriteHeader(204)
}
func(s *server) homeAssistantDevices(w http.ResponseWriter,r *http.Request){
 a:=currentActor(r);if a.IsChild||a.Role=="restricted"{writeError(w,403,"Device access requires an adult account");return}
 c,err:=s.loadHAConnection(r.Context())
 if errors.Is(err,pgx.ErrNoRows)||(err==nil&&!c.Enabled){writeJSON(w,200,map[string]any{"enabled":false,"items":[]any{}});return}
 if err!=nil{writeError(w,500,"Could not load devices");return}
 grants,err:=s.haGrants(r.Context());if err!=nil{writeError(w,500,"Could not load device grants");return}
 allowed:=[]haGrant{};for _,g:=range grants{if haHasUser(g.ViewUsers,a.ID){allowed=append(allowed,g)}}
 if len(allowed)==0{writeJSON(w,200,map[string]any{"enabled":true,"items":[]any{}});return}
 states,err:=s.haStates(r.Context(),c);if err!=nil{writeError(w,502,"Home Assistant is unavailable");return}
 byID:=map[string]haState{};for _,v:=range states{byID[v.EntityID]=v}
 items:=[]map[string]any{}
 for _,g:=range allowed{
  v,ok:=byID[g.EntityID];value:="unavailable";if ok{value=cleanText(v.State,120)}
  items=append(items,map[string]any{"entity_id":g.EntityID,"label":g.Label,"state":value,"unit":cleanText(v.Attributes.Unit,40),"last_changed":v.LastChanged,"can_control":haCanControl(g.EntityID)&&haHasUser(g.ControlUsers,a.ID)&&ok&&value!="unavailable"&&value!="unknown"})
 }
 w.Header().Set("Cache-Control","no-store");writeJSON(w,200,map[string]any{"enabled":true,"items":items})
}
func(s *server) homeAssistantAction(w http.ResponseWriter,r *http.Request){
 a:=currentActor(r);id:=r.PathValue("entity")
 if a.IsChild||a.Role=="restricted"||!haCanControl(id){writeError(w,403,"Device control is not permitted");return}
 var in struct{Action string `json:"action"`};r.Body=http.MaxBytesReader(w,r.Body,1024)
 if decode(r,&in)!=nil||(in.Action!="turn_on"&&in.Action!="turn_off"){writeError(w,400,"Choose Turn on or Turn off");return}
 c,err:=s.loadHAConnection(r.Context());if err!=nil||!c.Enabled{writeError(w,403,"Home Assistant is not enabled");return}
 var allowed bool
 err=s.db.QueryRow(r.Context(),"SELECT EXISTS(SELECT 1 FROM home_assistant_grants WHERE entity_id=$1 AND $2=ANY(control_users) AND $2=ANY(view_users))",id,a.ID).Scan(&allowed)
 if err!=nil||!allowed{writeError(w,403,"You are not authorized to control this device");return}
 token,err:=s.haToken(c);if err!=nil{writeError(w,502,"Home Assistant credentials unavailable");return}
 payload,_:=json.Marshal(map[string]string{"entity_id":id})
 if _,err=haRequest(r.Context(),c.Origin,token,http.MethodPost,"/api/services/"+haEntityDomain(id)+"/"+in.Action,payload);err!=nil{writeError(w,502,"Device command could not be confirmed; refresh its state before retrying");return}
 s.audit(r,"update","integration",nil,"Requested Home Assistant device action",map[string]any{"entity_id":id,"action":in.Action});writeJSON(w,200,map[string]bool{"accepted":true})
}
