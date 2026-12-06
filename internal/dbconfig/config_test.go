package dbconfig

import (
 "context"
 "os"
 "strings"
 "testing"
)

func TestDatabaseCommandKeepsCredentialsOutOfArguments(t *testing.T){
 for _,dsn:=range []string{
  "postgres://user:p%40ss@127.0.0.1:5433/actual?sslmode=disable",
  "host=127.0.0.1 port=5433 user=user password='p@ss' dbname=actual sslmode=disable",
 }{
  cmd,cleanup,err:=Command(context.Background(),dsn,"pg_dump","--format=custom")
  if err!=nil{t.Fatal(err)}
  if strings.Contains(strings.Join(cmd.Args," "),"p@ss"){t.Fatal("password leaked into argv")}
  var file string
  for _,v:=range cmd.Env{if strings.HasPrefix(v,"PGSERVICEFILE="){file=strings.TrimPrefix(v,"PGSERVICEFILE=")}}
  info,err:=os.Stat(file);if err!=nil||info.Mode().Perm()!=0600{t.Fatalf("unsafe service file %v",err)}
  body,err:=os.ReadFile(file);if err!=nil{t.Fatal(err)}
  for _,part:=range []string{"host=127.0.0.1\n","port=5433\n","dbname=actual\n","sslmode=disable\n"}{
   if !strings.Contains(string(body),part){t.Fatalf("missing %s",part)}
  }
  if strings.Contains(string(body),"p@ss"){t.Fatal("database password persisted")}
  cleanup()
  if _,err:=os.Stat(file);!os.IsNotExist(err){t.Fatal("service file was not removed")}
 }
}
