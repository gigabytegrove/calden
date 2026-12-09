package api

import("testing";"time";"github.com/google/uuid")
func TestRoutineOccurrenceOverrides(t *testing.T){
 monday,_:=time.Parse("2006-01-02","2026-12-07")
 if routineScheduled([]int16{1},monday,"skip"){t.Fatal("skip ignored")}
 if !routineScheduled([]int16{1},monday.AddDate(0,0,1),"extra"){t.Fatal("extra date ignored")}
 today:=monday.AddDate(0,0,2)
 got:=routineStreak(today,today,[]int16{1,2,3},true,func(day time.Time)(string,string,bool){
  if day.Equal(today){return "normal","pending",false}
  if day.Equal(today.AddDate(0,0,-1)){return "skip","pending",false}
  if day.Equal(monday){return "normal","approved",true}
  return "normal","pending",false
 })
 if got!=1{t.Fatalf("streak=%d",got)}
}
func TestRoutineReviewerBoundary(t *testing.T){
 person:=uuid.New()
 if routineReviewer(actor{ID:person,Role:"admin"},false,false,person){t.Fatal("self approval")}
 if routineReviewer(actor{ID:uuid.New(),Role:"planner"},true,false,person){t.Fatal("non-guardian")}
 if !routineReviewer(actor{ID:uuid.New(),Role:"member"},true,true,person){t.Fatal("guardian rejected")}
}
