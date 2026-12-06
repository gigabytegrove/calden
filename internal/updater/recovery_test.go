package updater

import (
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"
)
func TestAtomicRuntimeSelectionAndFailedExecRecovery(t *testing.T) {
 dir:=t.TempDir()
 m:=New(dir,"1.5.1")
 if err:=os.MkdirAll(m.RuntimeDir,0700);err!=nil{t.Fatal(err)}
 old:=filepath.Join(m.RuntimeDir,"releases","1.5.1")
 next:=filepath.Join(m.RuntimeDir,"releases","1.5.2")
 if err:=selectRuntime(m.RuntimeDir,old);err!=nil{t.Fatal(err)}
 m.Exec=func(_ string,_ []string,_ []string)error{return errors.New("exec denied")}
 m.activateAndExec(next,filepath.Join(next,"calden"),filepath.Join(next,"web"),"1.5.2",time.Now())
 got,err:=os.Readlink(filepath.Join(m.RuntimeDir,"current"))
 if err!=nil||got!=old{t.Fatalf("lost previous selection: %q %v",got,err)}
 if m.Status().State!="failed"{t.Fatal("exec failure not recorded")}
}
func TestInterruptedStateReconcilesOnProcessStartup(t *testing.T) {
 dir:=t.TempDir()
 m:=New(dir,"1.5.1")
 for _,state:=range []string{"preparing","backup","downloading","verifying","installing","restarting"} {
  if err:=m.writeStatus(Status{State:state,Version:"1.5.2"});err!=nil{t.Fatal(err)}
  if got:=New(dir,"1.5.1").Status().State;got!="failed"{t.Fatalf("%s remains %s",state,got)}
 }
 if err:=m.writeStatus(Status{State:"restarting",Version:"1.5.0"});err!=nil{t.Fatal(err)}
 if got:=New(dir,"1.5.0").Status().State;got!="completed"{t.Fatalf("exact rollback not completed: %s",got)}
}
func TestRuntimeSelectionRefusesRegularFile(t *testing.T) {
 dir:=t.TempDir()
 path:=filepath.Join(dir,"current")
 if err:=os.WriteFile(path,[]byte("keep"),0600);err!=nil{t.Fatal(err)}
 if err:=selectRuntime(dir,"next");err==nil{t.Fatal("regular file overwritten")}
 data,_:=os.ReadFile(path);if string(data)!="keep"{t.Fatal("old file lost")}
}
