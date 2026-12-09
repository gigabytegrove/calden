package api
import("net/netip";"testing";"time")
func TestSubscriptionURLBoundary(t *testing.T){
 for _,raw:=range []string{"http://example.com/feed","https://127.0.0.1/feed","https://169.254.169.254/","https://[::1]/","https://10.0.0.1/feed","https://example.com:8443/feed","https://user:pass@example.com/feed"}{if _,err:=subscriptionURL(raw);err==nil{t.Fatal("allowed",raw)}}
 if _,err:=subscriptionURL("webcal://example.com/feed");err!=nil{t.Fatal(err)}
 for _,raw:=range []string{"100.64.1.2","::ffff:127.0.0.1","64:ff9b::a00:1","2002:0a00:1::"}{if subscriptionPublicIP(netip.MustParseAddr(raw)){t.Fatal("allowed",raw)}}
}
func TestSubscriptionFeedGrouping(t *testing.T){
 raw:="BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\nUID:one\nDTSTART:20261209T140000Z\nDTEND:20261209T150000Z\nSUMMARY:Test\nEND:VEVENT\nEND:VCALENDAR"
 got,err:=parseSubscriptionFeed([]byte(raw),time.UTC);if err!=nil||len(got)!=1||got["one"].Hash==""{t.Fatal(got,err)}
 if _,err=parseSubscriptionFeed([]byte("BEGIN:VCALENDAR\n"),time.UTC);err==nil{t.Fatal("accepted incomplete feed")}
}
