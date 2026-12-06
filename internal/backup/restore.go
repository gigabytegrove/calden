package backup

import (
 "context"
 "crypto/rand"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "os/exec"
 "path/filepath"
 "regexp"
 "strings"
 "time"

 "github.com/gigabytegrove/calden/internal/dbconfig"
 "github.com/jackc/pgx/v5"
)

const restoreJournalName=".calden-restore-journal.json"
const restoreAdvisoryLock int64=431577201498
var restoreTokenPattern=regexp.MustCompile("^[a-f0-9]{32}$")

type restoreEntry struct {
 Name string
 HadOld bool
}
type restoreJournal struct {
 Token string
 Pending string
 Safety string
 Entries []restoreEntry
}

func exists(path string)(bool,error){
 _,err:=os.Lstat(path)
 if errors.Is(err,os.ErrNotExist){return false,nil}
 return err==nil,err
}
func syncDirectory(path string)error{
 f,err:=os.Open(path);if err!=nil{return err};defer f.Close();return f.Sync()
}
func syncTree(path string)error{
 return filepath.Walk(path,func(name string,info os.FileInfo,err error)error{
  if err!=nil{return err}
  if info.IsDir(){return syncDirectory(name)}
  if !info.Mode().IsRegular(){return errors.New("unexpected restore staging entry")}
  f,err:=os.Open(name);if err!=nil{return err};defer f.Close();return f.Sync()
 })
}
func atomicRestoreJSON(path string,value any)error{
 raw,err:=json.Marshal(value);if err!=nil{return err}
 f,err:=os.CreateTemp(filepath.Dir(path),".restore-state-");if err!=nil{return err}
 name:=f.Name();defer os.Remove(name)
 if _,err=f.Write(append(raw,'\n'));err!=nil{f.Close();return err}
 if err=f.Sync();err!=nil{f.Close();return err}
 if err=f.Close();err!=nil{return err}
 if err=os.Rename(name,path);err!=nil{return err}
 return syncDirectory(filepath.Dir(path))
}
func (m *Manager) result(status,safety string)error{
 return atomicRestoreJSON(filepath.Join(m.DataDir,RestoreResultName),map[string]string{
  "status":status,"completed_at":time.Now().UTC().Format(time.RFC3339),"safety_backup":safety})
}
func validRestoreJournal(j restoreJournal)bool{
 if !restoreTokenPattern.MatchString(j.Token)||(j.Pending!=PendingRestoreName&&j.Pending!=LegacyPendingRestoreName)||
  j.Safety!=filepath.Base(j.Safety)||!(strings.HasPrefix(j.Safety,"pre-restore-")||strings.HasPrefix(j.Safety,"calden-backup-"))||!strings.HasSuffix(j.Safety,".tar.gz"){return false}
 seen:=map[string]bool{}
 for _,e:=range j.Entries{
  if seen[e.Name]|| (e.Name!="uploads"&&e.Name!=".jwt-secret"&&e.Name!=".calden-update-preferences.json"){return false}
  seen[e.Name]=true
 }
 return seen["uploads"]
}
func (m *Manager) work(j restoreJournal)string{return filepath.Join(m.DataDir,".restore-apply-"+j.Token)}
func (m *Manager) quarantine(pending,token string)error{
 present,err:=exists(filepath.Join(m.DataDir,pending));if err!=nil||!present{return err}
 target:=filepath.Join(m.DataDir,"backups","failed-restore-"+token+".tar.gz")
 if err=os.MkdirAll(filepath.Dir(target),0700);err!=nil{return err}
 if yes,err:=exists(target);err!=nil||yes{return errors.New("restore quarantine destination is unavailable")}
 if err=os.Rename(filepath.Join(m.DataDir,pending),target);err!=nil{return err}
 if err=syncDirectory(filepath.Dir(target));err!=nil{return err}
 return syncDirectory(m.DataDir)
}

// The commit record is written in the SAME PostgreSQL transaction as the dump.
// Recovery waits for that transaction's lock and never guesses from process
// exit status whether a database commit occurred.
func restoreCommitted(ctx context.Context,dsn,token string)(bool,error){
 db,err:=pgx.Connect(ctx,dsn);if err!=nil{return false,err};defer db.Close(context.Background())
 tx,err:=db.Begin(ctx);if err!=nil{return false,err};defer tx.Rollback(context.Background())
 if _,err=tx.Exec(ctx,"SELECT pg_advisory_xact_lock($1)",restoreAdvisoryLock);err!=nil{return false,err}
 var table bool
 if err=tx.QueryRow(ctx,"SELECT to_regclass('calden_restore_control.applied') IS NOT NULL").Scan(&table);err!=nil{return false,err}
 if !table{return false,nil}
 var committed bool
 err=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM calden_restore_control.applied WHERE token=$1)",token).Scan(&committed)
 return committed,err
}
func (m *Manager) rollbackRestoreFiles(j restoreJournal)error{
 original:=filepath.Join(m.work(j),"original")
 for _,e:=range j.Entries{
  saved:=filepath.Join(original,e.Name)
  dest:=filepath.Join(m.DataDir,e.Name)
  present,err:=exists(saved);if err!=nil{return err}
  if present{
   if err=os.RemoveAll(dest);err!=nil{return err}
   if err=os.Rename(saved,dest);err!=nil{return err}
  }else if !e.HadOld{
   if err=os.RemoveAll(dest);err!=nil{return err}
  }else{
   present,err=exists(dest);if err!=nil||!present{return errors.New("original restore file is missing; refusing to start")}
  }
 }
 if err:=syncDirectory(original);err!=nil{return err}
 return syncDirectory(m.DataDir)
}
func (m *Manager) finishRestore(j restoreJournal,committed bool)error{
 if !committed{
  if err:=m.rollbackRestoreFiles(j);err!=nil{return err}
  if err:=m.quarantine(j.Pending,j.Token);err!=nil{return err}
  if err:=m.result("failed_rolled_back",j.Safety);err!=nil{return err}
 }else{
  if err:=os.Remove(filepath.Join(m.DataDir,j.Pending));err!=nil&&!errors.Is(err,os.ErrNotExist){return err}
  if err:=m.result("success",j.Safety);err!=nil{return err}
 }
 if err:=os.Remove(filepath.Join(m.DataDir,restoreJournalName));err!=nil{return err}
 if err:=syncDirectory(m.DataDir);err!=nil{return err}
 // Original files are also in the retained complete pre-restore bundle.
 _=os.RemoveAll(m.work(j))
 return nil
}
func (m *Manager) reconcileRestore(ctx context.Context,dsn string)(bool,error){
 path:=filepath.Join(m.DataDir,restoreJournalName)
 info,err:=os.Lstat(path)
 if errors.Is(err,os.ErrNotExist){return false,nil}
 if err!=nil{return true,err}
 if !info.Mode().IsRegular()||info.Size()>16384{return true,errors.New("invalid restore recovery journal")}
 raw,err:=os.ReadFile(path);if err!=nil{return true,err}
 var j restoreJournal
 if json.Unmarshal(raw,&j)!=nil||!validRestoreJournal(j){return true,errors.New("invalid restore recovery journal")}
 committed,err:=restoreCommitted(ctx,dsn,j.Token)
 if err!=nil{return true,errors.New("could not establish whether the interrupted restore committed")}
 return true,m.finishRestore(j,committed)
}

func (m *Manager) ApplyPending(ctx context.Context,dsn string)error{
 if handled,err:=m.reconcileRestore(ctx,dsn);handled||err!=nil{return err}
 pending:=""
 for _,name:=range []string{PendingRestoreName,LegacyPendingRestoreName}{
  present,err:=exists(filepath.Join(m.DataDir,name));if err!=nil{return err}
  if present{
   if pending!=""{return errors.New("multiple pending restore archives require administrator review")}
   pending=name
  }
 }
 if pending==""{return nil}
 nonce:=make([]byte,16);if _,err:=rand.Read(nonce);err!=nil{return err}
 j:=restoreJournal{Token:hex.EncodeToString(nonce),Pending:pending}
 work:=m.work(j)
 if err:=os.Mkdir(work,0700);err!=nil{return err}
 journalWritten:=false
 defer func(){if !journalWritten{_ = os.RemoveAll(work)}}()
 stage:=filepath.Join(work,"staged")
 original:=filepath.Join(work,"original")
 for _,p:=range []string{stage,original}{if err:=os.Mkdir(p,0700);err!=nil{return err}}
 invalid:=func()error{
  if err:=m.quarantine(pending,j.Token);err!=nil{return err}
  return m.result("failed_validation","")
 }
 path:=filepath.Join(m.DataDir,pending)
 info,err:=os.Lstat(path)
 if err!=nil||!info.Mode().IsRegular()||info.Size()>4<<30{return invalid()}
 if _,err:=ExtractRestore(path,stage);err!=nil{return invalid()}
 data:=filepath.Join(stage,"data")
 if err:=os.MkdirAll(filepath.Join(data,"uploads"),0700);err!=nil{return err}
 for _,name:=range []string{".jwt-secret",".calden-update-preferences.json"}{
  raw,err:=os.ReadFile(filepath.Join(data,name))
  if errors.Is(err,os.ErrNotExist){continue}
  if err!=nil{return invalid()}
  if name==".jwt-secret"{
   value,err:=base64.RawURLEncoding.DecodeString(strings.TrimSpace(string(raw)))
   if err!=nil||len(value)<32{return invalid()}
  }else if !json.Valid(raw){return invalid()}
 }
 // Materialize the SQL before changing any persistent application files.
 // pg_restore validates the dump data; psql wraps that SQL and the receipt
 // in a single transaction. Exclude internal restore receipts.
 sqlPath:=filepath.Join(work,"restore.sql")
 sql,err:=os.OpenFile(sqlPath,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if err!=nil{return err}
 cmd:=exec.CommandContext(ctx,"pg_restore","--clean","--if-exists","--no-owner","--no-privileges","--exclude-schema=calden_restore_control","--file=-",filepath.Join(stage,"calden.dump"))
 cmd.Stdout=sql
 if err=cmd.Run();err!=nil{sql.Close();return invalid()}
 if err=sql.Sync();err!=nil{sql.Close();return err}
 if err=sql.Close();err!=nil{return err}
 // A complete safety bundle preserves PostgreSQL AND every exported attachment.
 safetyPath,safety,err:=m.createBundle(ctx,dsn)
 if err!=nil{return m.result("failed_safety_backup","")}
 j.Safety="pre-restore-"+strings.TrimPrefix(safety,"calden-backup-")
 if err=os.Rename(safetyPath,filepath.Join(m.DataDir,"backups",j.Safety));err!=nil{return err}
 if err=syncDirectory(filepath.Join(m.DataDir,"backups"));err!=nil{return err}
 for _,name:=range []string{"uploads",".jwt-secret",".calden-update-preferences.json"}{
  present,err:=exists(filepath.Join(data,name));if err!=nil{return err}
  if !present{continue}
  old,err:=exists(filepath.Join(m.DataDir,name));if err!=nil{return err}
  if old {
   info,err:=os.Lstat(filepath.Join(m.DataDir,name));if err!=nil{return err}
   if (name=="uploads"&&!info.IsDir())||(name!="uploads"&&!info.Mode().IsRegular()){return errors.New("unexpected existing application data type")}
  }
  j.Entries=append(j.Entries,restoreEntry{Name:name,HadOld:old})
 }
 if err=syncTree(stage);err!=nil{return err}
 if err=syncDirectory(work);err!=nil{return err}
 if err=atomicRestoreJSON(filepath.Join(m.DataDir,restoreJournalName),j);err!=nil{return err}
 journalWritten=true
 for _,e:=range j.Entries{
  dest:=filepath.Join(m.DataDir,e.Name)
  if e.HadOld{if err=os.Rename(dest,filepath.Join(original,e.Name));err!=nil{return err}}
  if err=os.Rename(filepath.Join(data,e.Name),dest);err!=nil{return err}
  if err=syncDirectory(original);err!=nil{return err}
  if err=syncDirectory(data);err!=nil{return err}
  if err=syncDirectory(m.DataDir);err!=nil{return err}
 }
 marker:="CREATE SCHEMA IF NOT EXISTS calden_restore_control; CREATE TABLE IF NOT EXISTS calden_restore_control.applied(token text PRIMARY KEY); INSERT INTO calden_restore_control.applied(token) VALUES ('"+j.Token+"');"
 lock:=fmt.Sprintf("SELECT pg_advisory_xact_lock(%d)",restoreAdvisoryLock)
 apply,cleanup,err:=dbconfig.Command(ctx,dsn,"psql","--no-psqlrc","--single-transaction","--set=ON_ERROR_STOP=1","--command="+lock,"--file="+sqlPath,"--command="+marker)
 if err!=nil{return err};defer cleanup()
 configureRestoreChild(apply)
 // No SQL contents or credentials in application logs.
 _=apply.Run()
 // Even if psql returned an error (network failure after COMMIT), the
 // committed receipt is authoritative. Never roll back files on a guess.
 verifyCtx,cancel:=context.WithTimeout(context.Background(),2*time.Minute);defer cancel()
 committed,err:=restoreCommitted(verifyCtx,dsn,j.Token)
 if err!=nil{return errors.New("restore commit could not be verified; retained recovery journal")}
 return m.finishRestore(j,committed)
}

