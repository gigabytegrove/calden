package api

import (
 "net/http/httptest"
 "testing"
 "github.com/google/uuid"
)

func TestDashboardDeviceHeader(t *testing.T){
 r:=httptest.NewRequest("GET","/api/me/dashboard",nil)
 if id,err:=dashboardDeviceID(r);err!=nil||id!=uuid.Nil{t.Fatal(id,err)}
 want:=uuid.New()
 r.Header.Set("X-Calden-Dashboard-Device",want.String())
 if id,err:=dashboardDeviceID(r);err!=nil||id!=want{t.Fatal(id,err)}
 for _,bad:=range []string{"not-a-device",uuid.Nil.String()}{
  r.Header.Set("X-Calden-Dashboard-Device",bad)
  if _,err:=dashboardDeviceID(r);err==nil{t.Fatal("accepted invalid device",bad)}
 }
}
