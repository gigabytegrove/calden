package api
import "testing"
func TestMicrosoftMailOAuthBoundaries(t *testing.T){
 for _,raw:=range []string{"http://calden.example/api/packages/microsoft/callback","https://calden.example/other","https://calden.example/api/packages/microsoft/callback?secret=1"}{if _,err:=microsoftRedirect(raw);err==nil{t.Fatal("accepted",raw)}}
 if _,err:=microsoftRedirect("https://calden.example/api/packages/microsoft/callback");err!=nil{t.Fatal(err)}
 if _,ok:=microsoftTenant("../token");ok{t.Fatal("invalid tenant")}
 if !microsoftGraphURL("https://graph.microsoft.com/v1.0/me/mailFolders/inbox/messages/delta?$deltatoken=test",true){t.Fatal("valid cursor rejected")}
 for _,raw:=range []string{"https://evil.example/v1.0/me/mailFolders/inbox/messages/delta","https://graph.microsoft.com.evil.example/v1.0/me/mailFolders/inbox/messages/delta","https://graph.microsoft.com/v1.0/users/other/messages/delta"}{if microsoftGraphURL(raw,true){t.Fatal("allowed",raw)}}
 if microsoftChallenge("abc")!="ungWv48Bz-pBQUDeXa4iI7ADYaOWF3qctBD_YfIAFa0"{t.Fatal("PKCE S256 mismatch")}
}
