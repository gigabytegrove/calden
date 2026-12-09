package api
import("testing";"github.com/google/uuid")
func TestHomeAssistantAuthorization(t *testing.T){
 id:=uuid.New()
 good:=haGrant{EntityID:"light.kitchen",Label:"Kitchen",ViewUsers:[]uuid.UUID{id},ControlUsers:[]uuid.UUID{id}}
 if !validHAGrant(good){t.Fatal("valid grant rejected")}
 good.EntityID="lock.front_door";if validHAGrant(good){t.Fatal("lock control permitted")}
 good.EntityID="switch.kitchen";good.ViewUsers=nil;if validHAGrant(good){t.Fatal("control without viewing permission")}
 if haEntityDomain("../api/config")!=""||haCanControl("script.unlock"){t.Fatal("arbitrary service permitted")}
}
