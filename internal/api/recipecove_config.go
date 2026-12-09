package api

import (
 "context"
 "crypto/sha256"
 "encoding/json"
 "errors"
 "net/http"
 "net/http/httptest"
 "strings"

 "github.com/gigabytegrove/calden/internal/secrets"
 "github.com/jackc/pgx/v5"
)

const coveConfigSetting="recipecove_integration_v1"

type coveStoredConfig struct {
 Origin string `json:"origin"`
 SealedKey string `json:"sealed_key"`
 Enabled bool `json:"enabled"`
}
type coveConfigRequest struct {
 Origin string `json:"origin"`
 Key string `json:"key"`
 Mode string `json:"mode"`
}
type covePublicConfig struct {
 Origin string `json:"origin"`
 Configured bool `json:"configured"`
 HasKey bool `json:"has_key"`
 Mode string `json:"mode"`
}

func coveMaster(master []byte)[]byte{
 if len(master)<32{return nil}
 h:=sha256.New()
 _,_=h.Write(master);_,_=h.Write([]byte("/calden/recipecove-config/v1"))
 return h.Sum(nil)
}
func (s *server) storedRecipeCoveConfig(ctx context.Context)(*coveStoredConfig,error){
 var raw string
 err:=s.db.QueryRow(ctx,"SELECT value FROM app_settings WHERE key=$1",coveConfigSetting).Scan(&raw)
 if errors.Is(err,pgx.ErrNoRows){return nil,nil}
 if err!=nil{return nil,err}
 var value coveStoredConfig
 if err=json.Unmarshal([]byte(raw),&value);err!=nil{return nil,err}
 return &value,nil
}
func (s *server) effectiveRecipeCoveConfig(ctx context.Context)(string,string,error){
 stored,err:=s.storedRecipeCoveConfig(ctx)
 if err!=nil{return "","",err}
 if stored==nil{return recipeCoveConfig()}
 if !stored.Enabled{return "","",errors.New("RecipeCove integration disabled")}
 if !strings.HasPrefix(stored.SealedKey,"enc:v1:"){return "","",errors.New("Invalid stored RecipeCove credential")}
 key,err:=secrets.Open(coveMaster(s.jwtSecret),stored.SealedKey)
 if err!=nil{return "","",err}
 return validateRecipeCoveConfig(stored.Origin,key)
}
func (s *server) covePublic(ctx context.Context)(covePublicConfig,error){
 stored,err:=s.storedRecipeCoveConfig(ctx)
 if err!=nil{return covePublicConfig{},err}
 if stored==nil{
  origin,key,err:=recipeCoveConfig()
  return covePublicConfig{Origin:origin,Configured:err==nil,HasKey:key!="",Mode:"deployment"},nil
 }
 if !stored.Enabled{return covePublicConfig{Mode:"disabled"},nil}
 origin,key,err:=s.effectiveRecipeCoveConfig(ctx)
 if err!=nil{return covePublicConfig{Origin:stored.Origin,Mode:"managed",HasKey:stored.SealedKey!=""},nil}
 return covePublicConfig{Origin:origin,Configured:true,HasKey:key!="",Mode:"managed"},nil
}
func (s *server) coveAdminConfig(w http.ResponseWriter,r *http.Request){
 view,err:=s.covePublic(r.Context())
 if err!=nil{writeError(w,500,"Could not load RecipeCove configuration");return}
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,200,view)
}
func verifyCoveConnection(r *http.Request,origin,key string)bool{
 result:=httptest.NewRecorder()
 recipeCoveProxyConfigured(result,r,origin,key,"GET","/recipes",nil)
 if result.Code!=200{return false}
 var body struct{Items []json.RawMessage `json:"items"`}
 return json.Unmarshal(result.Body.Bytes(),&body)==nil&&body.Items!=nil
}
func (s *server) coveAdminTest(w http.ResponseWriter,r *http.Request){
 origin,key,err:=s.effectiveRecipeCoveConfig(r.Context())
 if err!=nil||!verifyCoveConnection(r,origin,key){writeError(w,502,"RecipeCove could not be verified; check the origin and integration key");return}
 writeJSON(w,200,map[string]bool{"verified":true})
}
func (s *server) coveAdminSave(w http.ResponseWriter,r *http.Request){
 var in coveConfigRequest
 r.Body=http.MaxBytesReader(w,r.Body,4096)
 if decode(r,&in)!=nil{writeError(w,400,"Check the RecipeCove configuration");return}
 ctx:=r.Context()
 switch in.Mode{
 case "deployment":
  if _,err:=s.db.Exec(ctx,"DELETE FROM app_settings WHERE key=$1",coveConfigSetting);err!=nil{writeError(w,500,"Could not restore deployment configuration");return}
 case "disabled","managed":
  stored:=coveStoredConfig{Enabled:in.Mode=="managed"}
  if stored.Enabled{
   origin,key:=strings.TrimSpace(in.Origin),strings.TrimSpace(in.Key)
   if key==""{
    oldOrigin,oldKey,err:=s.effectiveRecipeCoveConfig(ctx)
    if err!=nil||strings.TrimRight(origin,"/")!=oldOrigin{writeError(w,400,"Enter a new integration key when changing the RecipeCove origin");return}
    key=oldKey
   }
   origin,key,err:=validateRecipeCoveConfig(origin,key)
   if err!=nil{writeError(w,400,err.Error());return}
   if !verifyCoveConnection(r,origin,key){writeError(w,502,"RecipeCove connection verification failed; previous configuration was retained");return}
   sealed,err:=secrets.Seal(coveMaster(s.jwtSecret),key)
   if err!=nil{writeError(w,500,"Could not secure the integration credential");return}
   stored.Origin=origin;stored.SealedKey=sealed
  }
  raw,err:=json.Marshal(stored)
  if err!=nil{writeError(w,500,"Could not prepare configuration");return}
  if _,err=s.db.Exec(ctx,"INSERT INTO app_settings(key,value) VALUES($1,$2) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value,updated_at=now()",coveConfigSetting,string(raw));err!=nil{writeError(w,500,"Could not save RecipeCove configuration");return}
 default:writeError(w,400,"Choose managed, deployment, or disabled configuration");return
 }
 s.audit(r,"update","integration",nil,"Updated RecipeCove integration",map[string]any{"mode":in.Mode})
 s.coveAdminConfig(w,r)
}
