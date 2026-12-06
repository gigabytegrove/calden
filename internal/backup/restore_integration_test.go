package backup

import (
 "context"
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "net/url"
 "os"
 "os/exec"
 "path/filepath"
 "testing"
 "time"

 "github.com/jackc/pgx/v5"
)

func TestRestoreTransactionAndAttachmentRecovery(t *testing.T){
 base:=os.Getenv("CALDEN_TEST_DATABASE_URL")
 if base==""{t.Skip("requires isolated PostgreSQL")}
 for _,tool:=range []string{"pg_dump","pg_restore","psql"}{
  if _,err:=exec.LookPath(tool);err!=nil{t.Fatalf("required PostgreSQL client %s: %v",tool,err)}
 }
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Minute);defer cancel()
 admin,err:=pgx.Connect(ctx,base);if err!=nil{t.Fatal(err)}
 defer admin.Close(context.Background())
 for _,fail:=range []bool{false,true}{
  name:="success";if fail{name="failed"}
  t.Run(name,func(t *testing.T){
   token:=make([]byte,8);if _,err:=rand.Read(token);err!=nil{t.Fatal(err)}
   database:="calden_restore_"+hex.EncodeToString(token)
   ident:=pgx.Identifier{database}.Sanitize()
   if _,err:=admin.Exec(ctx,"CREATE DATABASE "+ident);err!=nil{t.Fatal(err)}
   defer admin.Exec(context.Background(),"DROP DATABASE "+ident+" WITH (FORCE)")
   u,err:=url.Parse(base);if err!=nil{t.Fatal(err)}
   u.Path="/"+database;dsn:=u.String()
   db,err:=pgx.Connect(ctx,dsn);if err!=nil{t.Fatal(err)}
   defer db.Close(context.Background())
   if _,err=db.Exec(ctx,"CREATE TABLE restore_fixture(id integer PRIMARY KEY, value text); INSERT INTO restore_fixture VALUES(1,'snapshot')");err!=nil{t.Fatal(err)}
   dir:=t.TempDir();m:=New(dir,"1.5.1")
   uploads:=filepath.Join(dir,"uploads")
   if err=os.Mkdir(uploads,0700);err!=nil{t.Fatal(err)}
   if err=os.WriteFile(filepath.Join(uploads,"snapshot.txt"),[]byte("snapshot attachment"),0600);err!=nil{t.Fatal(err)}
   path,_,err:=m.createBundle(ctx,dsn);if err!=nil{t.Fatal(err)}
   if _,err=db.Exec(ctx,"UPDATE restore_fixture SET value='current'");err!=nil{t.Fatal(err)}
   if err=os.Remove(filepath.Join(uploads,"snapshot.txt"));err!=nil{t.Fatal(err)}
   if err=os.WriteFile(filepath.Join(uploads,"current.txt"),[]byte("current attachment"),0600);err!=nil{t.Fatal(err)}
   if fail{
    // A target-only foreign key makes the snapshot's DROP TABLE fail.
    // This is a real PostgreSQL restore failure after the file swap.
    if _,err=db.Exec(ctx,"CREATE TABLE dependent_fixture(id integer REFERENCES restore_fixture(id)); INSERT INTO dependent_fixture VALUES(1)");err!=nil{t.Fatal(err)}
   }
   raw,err:=os.ReadFile(path);if err!=nil{t.Fatal(err)}
   if err=os.WriteFile(filepath.Join(dir,PendingRestoreName),raw,0600);err!=nil{t.Fatal(err)}
   if err=m.ApplyPending(ctx,dsn);err!=nil{t.Fatal(err)}
   var value string
   if err=db.QueryRow(ctx,"SELECT value FROM restore_fixture WHERE id=1").Scan(&value);err!=nil{t.Fatal(err)}
   expected,attachment,status:="snapshot","snapshot.txt","success"
   absent:="current.txt"
   if fail{expected,attachment,status="current","current.txt","failed_rolled_back";absent="snapshot.txt"}
   if value!=expected{t.Fatalf("wrong database value %q",value)}
   body,err:=os.ReadFile(filepath.Join(uploads,attachment));if err!=nil||string(body)!=expected+" attachment"{t.Fatalf("attachment not restored: %q %v",body,err)}
   if _,err=os.Stat(filepath.Join(uploads,absent));!os.IsNotExist(err){t.Fatal("stale attachment retained")}
   raw,err=os.ReadFile(filepath.Join(dir,RestoreResultName));if err!=nil{t.Fatal(err)}
   var result map[string]string
   if err=json.Unmarshal(raw,&result);err!=nil{t.Fatal(err)}
   if result["status"]!=status{t.Fatalf("restore result %+v",result)}
   if _,err=os.Stat(filepath.Join(dir,"backups",result["safety_backup"]));err!=nil{t.Fatal("complete safety bundle missing")}
   if _,err=os.Stat(filepath.Join(dir,restoreJournalName));!os.IsNotExist(err){t.Fatal("restore journal not finalized")}
   if fail{var n int;if err=db.QueryRow(ctx,"SELECT count(*) FROM dependent_fixture").Scan(&n);err!=nil||n!=1{t.Fatal("transaction did not preserve target-only row")}}
   t.Log("verified real PostgreSQL and attachment restore:",status)
  })
 }
}
