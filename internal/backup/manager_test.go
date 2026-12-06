package backup

import (
 "archive/tar"
 "compress/gzip"
 "os"
 "path/filepath"
 "testing"
)

func backupFixture(t *testing.T, bad string, kind byte) string {
 t.Helper()
 path:=filepath.Join(t.TempDir(),"backup.tar.gz")
 f,err:=os.Create(path);if err!=nil{t.Fatal(err)}
 gz:=gzip.NewWriter(f);tw:=tar.NewWriter(gz)
 write:=func(name,body string,typ byte){
  h:=&tar.Header{Name:name,Typeflag:typ,Mode:0600,Size:int64(len(body))}
  if typ==tar.TypeSymlink {h.Linkname="/tmp/escape";h.Size=0}
  if err:=tw.WriteHeader(h);err!=nil{t.Fatal(err)}
  if len(body)>0 {if _,err:=tw.Write([]byte(body));err!=nil{t.Fatal(err)}}
 }
 write("manifest.json",`{"format_version":1,"product":"CalDen","version":"1.5.1","database_file":"calden.dump"}`,tar.TypeReg)
 write("calden.dump","fixture",tar.TypeReg)
 write("data/uploads/example.txt","attachment",tar.TypeReg)
 if bad!=""{write(bad,"",kind)}
 if err:=tw.Close();err!=nil{t.Fatal(err)}
 if err:=gz.Close();err!=nil{t.Fatal(err)}
 if err:=f.Close();err!=nil{t.Fatal(err)}
 return path
}
func TestExtractRestoreRejectsRuntimeOverwriteAndDuplicateEntries(t *testing.T) {
 for _,name:=range []string{"data/.calden-runtime/current/calden","data/.calden-restore-pending.tar.gz","../escape","calden.dump","data/uploads/example.txt"} {
  t.Run(name,func(t *testing.T){
   dest:=t.TempDir();if err:=os.Chmod(dest,0700);err!=nil{t.Fatal(err)}
   if _,err:=ExtractRestore(backupFixture(t,name,tar.TypeReg),dest);err==nil{t.Fatal("unsafe archive accepted")}
  })
 }
}
func TestExtractRestoreRejectsSymlink(t *testing.T) {
 dest:=t.TempDir();if err:=os.Chmod(dest,0700);err!=nil{t.Fatal(err)}
 if _,err:=ExtractRestore(backupFixture(t,"data/uploads/link",tar.TypeSymlink),dest);err==nil{t.Fatal("symlink accepted")}
}
func TestExtractRestorePreservesAllowedAttachment(t *testing.T) {
 dest:=t.TempDir();if err:=os.Chmod(dest,0700);err!=nil{t.Fatal(err)}
 if _,err:=ExtractRestore(backupFixture(t,"",tar.TypeReg),dest);err!=nil{t.Fatal(err)}
 b,err:=os.ReadFile(filepath.Join(dest,"data/uploads/example.txt"));if err!=nil||string(b)!="attachment"{t.Fatalf("wrong attachment: %q %v",b,err)}
}
