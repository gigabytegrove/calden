package dbconfig

import (
 "context"
 "errors"
 "fmt"
 "net"
 "net/url"
 "os"
 "os/exec"
 "strconv"
 "strings"
 "unicode"

 "github.com/jackc/pgx/v5/pgxpool"
)

func env(key, fallback string) string {
 if value:=strings.TrimSpace(os.Getenv(key));value!=""{return value}
 return fallback
}

// URL is the single source of truth for the server and PostgreSQL tools.
func URL() (string,error) {
 if value:=strings.TrimSpace(os.Getenv("CALDEN_DATABASE_URL"));value!=""{return value,nil}
 password:=strings.TrimSpace(os.Getenv("CALDEN_DB_PASSWORD"))
 if name:=strings.TrimSpace(os.Getenv("CALDEN_DB_PASSWORD_FILE"));name!=""{
  raw,err:=os.ReadFile(name);if err!=nil{return "",fmt.Errorf("read database password file: %w",err)}
  password=strings.TrimSpace(string(raw))
 }
 if password==""{password="calden"} // Existing deployment-compatible default.
 u:=url.URL{Scheme:"postgres",User:url.UserPassword(env("CALDEN_DB_USER","calden"),password),
  Host:net.JoinHostPort(env("CALDEN_DB_HOST","localhost"),env("CALDEN_DB_PORT","5432")),
  Path:"/"+env("CALDEN_DB_NAME","calden")}
 q:=u.Query();q.Set("sslmode",env("CALDEN_DB_SSLMODE","disable"));u.RawQuery=q.Encode()
 return u.String(),nil
}

// Parse keyword DSNs with the documented libpq quoting and escape grammar.
func keywords(value string)(map[string]string,error){
 out:=map[string]string{}
 i:=0
 space:=func(){for i<len(value)&&unicode.IsSpace(rune(value[i])){i++}}
 for {
  space();if i==len(value){return out,nil}
  start:=i
  for i<len(value)&&((value[i]>='a'&&value[i]<='z')||(value[i]>='A'&&value[i]<='Z')||(value[i]>='0'&&value[i]<='9')||value[i]=='_'){i++}
  if i==start{return nil,errors.New("invalid database connection option")}
  key:=value[start:i];space()
  if i==len(value)||value[i]!='='{return nil,errors.New("invalid database connection option")}
  i++;space()
  quoted:=i<len(value)&&value[i]=='\''
  if quoted{i++}
  var b strings.Builder
  closed:=!quoted
  for i<len(value){
   ch:=value[i]
   if ch=='\\'{i++;if i==len(value){return nil,errors.New("invalid database connection escape")};b.WriteByte(value[i]);i++;continue}
   if quoted&&ch=='\''{i++;closed=true;break}
   if !quoted&&unicode.IsSpace(rune(ch)){break}
   b.WriteByte(ch);i++
  }
  if !closed||(quoted&&i<len(value)&&!unicode.IsSpace(rune(value[i]))){return nil,errors.New("invalid quoted database connection option")}
  out[key]=b.String()
 }
}

func options(dsn string)(map[string]string,error){
 if !strings.HasPrefix(dsn,"postgres://")&&!strings.HasPrefix(dsn,"postgresql://"){return keywords(dsn)}
 u,err:=url.Parse(dsn);if err!=nil{return nil,errors.New("invalid PostgreSQL URL")}
 // pgx below resolves the URI's host, port, credentials and defaults.
 out:=map[string]string{}
 for key,values:=range u.Query(){if len(values)>0{out[key]=values[len(values)-1]}}
 return out,nil
}

// Command uses the same pgx-resolved database identity as the server. The
// libpq service file is private; credentials never appear in command arguments.
// Unsupported libpq options fail the operation instead of selecting a default DB.
func Command(ctx context.Context, dsn, program string, args ...string)(*exec.Cmd,func(),error){
 cfg,err:=pgxpool.ParseConfig(dsn)
 if err!=nil{return nil,nil,errors.New("database connection configuration is invalid")}
 raw,err:=options(dsn);if err!=nil{return nil,nil,err}
 c:=cfg.ConnConfig
 // A separate backup/restore connection must not select an alternate cluster.
 // TLS negotiation fallbacks on the same host/port are permitted.
 for _,fallback:=range c.Fallbacks{
  if fallback.Host!=c.Host||fallback.Port!=c.Port{return nil,nil,errors.New("backup/restore requires an unambiguous PostgreSQL host")}
 }
 params:=map[string]string{"host":c.Host,"port":strconv.Itoa(int(c.Port)),"dbname":c.Database,"user":c.User}
 // Pass connection/TLS settings without translating or weakening them.
 for _,key:=range []string{"sslmode","sslrootcert","sslcert","sslkey","sslpassword","sslcrl","sslcrldir","connect_timeout","application_name","target_session_attrs","options","gssencmode","channel_binding","ssl_min_protocol_version","ssl_max_protocol_version"}{
  if value,ok:=raw[key];ok{params[key]=value}
 }
 if _,ok:=params["sslmode"];!ok{params["sslmode"]=env("PGSSLMODE","prefer")}
 f,err:=os.CreateTemp("","calden-pgservice-*.conf");if err!=nil{return nil,nil,err}
 cleanup:=func(){_ = os.Remove(f.Name())}
 fail:=func(err error)(*exec.Cmd,func(),error){_ = f.Close();cleanup();return nil,nil,err}
 if _,err=f.WriteString("[calden]\n");err!=nil{return fail(err)}
 for key,value:=range params{
  if strings.ContainsAny(value,"\x00\r\n")||strings.TrimSpace(value)!=value{return fail(errors.New("unsupported control characters or surrounding whitespace in database connection setting"))}
  if _,err=fmt.Fprintf(f,"%s=%s\n",key,value);err!=nil{return fail(err)}
 }
 if err=f.Close();err!=nil{cleanup();return nil,nil,err}
 command:=exec.CommandContext(ctx,program,append([]string{"--dbname=service=calden","--no-password"},args...)...)
 command.Env=[]string{}
 for _,value:=range os.Environ(){
  key,_,_:=strings.Cut(value,"=")
  switch key{
  case "PGSERVICE","PGSERVICEFILE","PGHOST","PGHOSTADDR","PGPORT","PGUSER","PGDATABASE","PGPASSWORD","PGPASSFILE":continue
  }
  command.Env=append(command.Env,value)
 }
 command.Env=append(command.Env,"PGSERVICEFILE="+f.Name(),"PGPASSWORD="+c.Password)
 return command,cleanup,nil
}
