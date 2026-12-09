package api

import (
    "encoding/json"
    "net/http"
    "errors"
    "strings"
    "github.com/google/uuid"

    "github.com/jackc/pgx/v5"
)

type dashboardPreferences struct {
    Appearance string   `json:"appearance"`
    Layout     string   `json:"layout"`
    Widgets    []string `json:"widgets"`
}

var dashboardWidgets = map[string]bool{
    "calendar": true, "notifications": true, "shopping": true, "routines": true, "rewards": true, "tasks": true,
    "chores": true, "bills": true, "agenda": true,
}

func childDashboardAllowed(widget string,modules []string)bool{
    switch widget {
    case "calendar","agenda":return childModuleAllowed(modules,"calendar")
    case "chores","tasks":return childModuleAllowed(modules,widget)
    case "routines","rewards","shopping":return childModuleAllowed(modules,widget)
    case "notifications":return childModuleAllowed(modules,"notifications")
    default:return false // bills, and future widgets, are never child-permitted
    }
}
func sanitizeChildDashboard(p dashboardPreferences,a actor) dashboardPreferences{
    if !a.IsChild{return p}
    p.Layout=a.ChildLayout
    filtered:=[]string{}
    for _,w:=range p.Widgets{if childDashboardAllowed(w,a.ChildModules){filtered=append(filtered,w)}}
    if len(filtered)==0{filtered=[]string{}}
    p.Widgets=filtered
    return p
}
func defaultDashboardPreferences() dashboardPreferences {
    return dashboardPreferences{Appearance:"system",Layout:"standard",Widgets:[]string{"calendar","notifications"}}
}

func validateDashboardPreferences(in dashboardPreferences) bool {
    if in.Appearance!="system" && in.Appearance!="light" && in.Appearance!="dark" {return false}
    if in.Layout!="standard" && in.Layout!="simple" {return false}
    if len(in.Widgets)>len(dashboardWidgets) {return false}
    seen:=make(map[string]bool,len(in.Widgets))
    for _,widget:=range in.Widgets {
        if !dashboardWidgets[widget] || seen[widget] {return false}
        seen[widget]=true
    }
    return true
}

// A browser profile identifier is a preference selector, never an authorization credential.
func dashboardDeviceID(r *http.Request)(uuid.UUID,error){
    value:=strings.TrimSpace(r.Header.Get("X-Calden-Dashboard-Device"))
    if value=="" {return uuid.Nil,nil}
    id,err:=uuid.Parse(value)
    if err!=nil||id==uuid.Nil{return uuid.Nil,errors.New("Invalid dashboard device")}
    return id,nil
}

// A person's dashboard is private: never accept a user ID from the client.
func (s *server) getDashboardPreferences(w http.ResponseWriter,r *http.Request) {
    out:=defaultDashboardPreferences()
    var raw []byte
    device,err:=dashboardDeviceID(r)
    if err!=nil{writeError(w,400,err.Error());return}
    if device!=uuid.Nil{
        err=s.db.QueryRow(r.Context(),
            "SELECT appearance,layout,widgets FROM member_dashboard_device_preferences WHERE user_id=$1 AND device_id=$2",
            currentActor(r).ID,device).Scan(&out.Appearance,&out.Layout,&raw)
        if err==nil {
            if json.Unmarshal(raw,&out.Widgets)!=nil || !validateDashboardPreferences(out) {
                writeError(w,500,"Could not load your dashboard");return
            }
            writeJSON(w,200,sanitizeChildDashboard(out,currentActor(r)));return
        }
        if !errors.Is(err,pgx.ErrNoRows){writeError(w,500,"Could not load your dashboard");return}
    }
    err=s.db.QueryRow(r.Context(),
        "SELECT appearance,layout,widgets FROM member_dashboard_preferences WHERE user_id=$1",
        currentActor(r).ID).Scan(&out.Appearance,&out.Layout,&raw)
    if errors.Is(err,pgx.ErrNoRows) {
        writeJSON(w,200,sanitizeChildDashboard(defaultDashboardPreferences(),currentActor(r)));return
    }
    if err!=nil {writeError(w,500,"Could not load your dashboard");return}
    if json.Unmarshal(raw,&out.Widgets)!=nil || !validateDashboardPreferences(out) {
        writeError(w,500,"Could not load your dashboard");return
    }
    writeJSON(w,200,sanitizeChildDashboard(out,currentActor(r)))
}

func (s *server) saveDashboardPreferences(w http.ResponseWriter,r *http.Request) {
    var in dashboardPreferences
    if decode(r,&in)!=nil || !validateDashboardPreferences(in) {
        writeError(w,400,"Choose a valid appearance, layout and widgets");return
    }
    device,deviceErr:=dashboardDeviceID(r)
    if deviceErr!=nil{writeError(w,400,deviceErr.Error());return}
    a:=currentActor(r)
    if a.IsChild {
      if in.Layout!=a.ChildLayout {writeError(w,403,"A guardian controls your layout");return}
      for _,widget:=range in.Widgets{
        if !childDashboardAllowed(widget,a.ChildModules){
          writeError(w,403,"This dashboard item is not enabled for your account");return
        }
      }
    }
    raw,err:=json.Marshal(in.Widgets)
    if err!=nil {writeError(w,500,"Could not save your dashboard");return}
    if device!=uuid.Nil{
        _,err=s.db.Exec(r.Context(),`
            INSERT INTO member_dashboard_device_preferences(user_id,device_id,appearance,layout,widgets)
            VALUES($1,$2,$3,$4,$5::jsonb)
            ON CONFLICT(user_id,device_id) DO UPDATE SET
                appearance=EXCLUDED.appearance,layout=EXCLUDED.layout,
                widgets=EXCLUDED.widgets,updated_at=now()`,
            currentActor(r).ID,device,in.Appearance,in.Layout,string(raw))
        if err!=nil{writeError(w,500,"Could not save your dashboard");return}
        s.audit(r,"update","settings",nil,"Updated dashboard on this device",nil)
        writeJSON(w,200,in);return
    }
    _,err=s.db.Exec(r.Context(),`
        INSERT INTO member_dashboard_preferences(user_id,appearance,layout,widgets)
        VALUES($1,$2,$3,$4::jsonb)
        ON CONFLICT(user_id) DO UPDATE SET
            appearance=EXCLUDED.appearance, layout=EXCLUDED.layout,
            widgets=EXCLUDED.widgets,updated_at=now()`,
        currentActor(r).ID,in.Appearance,in.Layout,string(raw))
    if err!=nil {writeError(w,500,"Could not save your dashboard");return}
    s.audit(r,"update","settings",nil,"Updated personal dashboard preferences",nil)
    writeJSON(w,200,in)
}
