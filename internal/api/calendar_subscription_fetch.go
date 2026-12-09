package api

import(
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "strings"
 "time"

 calical "github.com/gigabytegrove/calden/internal/ical"
)

const maxSubscriptionBytes=10<<20
var subscriptionPrivateRanges=[]netip.Prefix{
 netip.MustParsePrefix("100.64.0.0/10"),netip.MustParsePrefix("192.0.0.0/24"),
 netip.MustParsePrefix("192.0.2.0/24"),netip.MustParsePrefix("198.18.0.0/15"),
 netip.MustParsePrefix("198.51.100.0/24"),netip.MustParsePrefix("203.0.113.0/24"),
 netip.MustParsePrefix("240.0.0.0/4"),netip.MustParsePrefix("2001:db8::/32"),
 netip.MustParsePrefix("64:ff9b::/96"),netip.MustParsePrefix("64:ff9b:1::/48"),
 netip.MustParsePrefix("2002::/16"),netip.MustParsePrefix("2001::/32"),
}
func subscriptionPublicIP(ip netip.Addr)bool{
 ip=ip.Unmap()
 if !ip.IsValid()||!ip.IsGlobalUnicast()||ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast(){return false}
 for _,prefix:=range subscriptionPrivateRanges{if prefix.Contains(ip){return false}}
 return true
}
func subscriptionURL(raw string)(string,error){
 raw=strings.TrimSpace(raw)
 if strings.HasPrefix(strings.ToLower(raw),"webcal://"){raw="https://"+raw[len("webcal://"):]}
 if len(raw)>4096{return "",errors.New("Calendar URL is too long")}
 u,err:=url.Parse(raw)
 if err!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.Fragment!=""||(u.Port()!=""&&u.Port()!="443")||strings.ContainsAny(u.Host,"\\\r\n"){
  return "",errors.New("Use an HTTPS or webcal calendar feed URL on port 443")
 }
 if ip,err:=netip.ParseAddr(u.Hostname());err==nil&&!subscriptionPublicIP(ip){return "",errors.New("Private and local addresses are not allowed")}
 host:=strings.ToLower(strings.TrimSuffix(u.Hostname(),"."))
 if host=="localhost"||strings.HasSuffix(host,".localhost")||strings.HasSuffix(host,".local")||!strings.Contains(host,".")&& !strings.Contains(host,":"){return "",errors.New("Use a public calendar provider")}
 return u.String(),nil
}
func subscriptionDial(ctx context.Context,network,address string)(net.Conn,error){
 host,port,err:=net.SplitHostPort(address)
 if err!=nil||port!="443"{return nil,errors.New("Invalid feed address")}
 ips,err:=net.DefaultResolver.LookupNetIP(ctx,"ip",host)
 if err!=nil||len(ips)==0{return nil,errors.New("Feed host could not be resolved")}
 for _,ip:=range ips{if !subscriptionPublicIP(ip){return nil,errors.New("Feed resolves to a prohibited address")}}
 dialer:=net.Dialer{Timeout:5*time.Second}
 for _,ip:=range ips{
  conn,err:=dialer.DialContext(ctx,network,net.JoinHostPort(ip.String(),port))
  if err==nil{return conn,nil}
 }
 return nil,errors.New("Feed host could not be reached")
}
type subscriptionFeed struct{Data []byte;ETag,Modified string;Unchanged bool}
func fetchSubscription(ctx context.Context,raw,etag,modified string)(subscriptionFeed,error){
 target,err:=subscriptionURL(raw);if err!=nil{return subscriptionFeed{},err}
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,target,nil);if err!=nil{return subscriptionFeed{},errors.New("Invalid calendar request")}
 req.Header.Set("Accept","text/calendar, application/ics")
 if etag!=""{req.Header.Set("If-None-Match",etag)}
 if modified!=""{req.Header.Set("If-Modified-Since",modified)}
 transport:=&http.Transport{DialContext:subscriptionDial,TLSHandshakeTimeout:5*time.Second,ResponseHeaderTimeout:10*time.Second,MaxResponseHeaderBytes:64<<10}
 defer transport.CloseIdleConnections()
 client:=http.Client{Transport:transport,Timeout:20*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 res,err:=client.Do(req);if err!=nil{return subscriptionFeed{},errors.New("Calendar provider could not be reached securely")}
 defer res.Body.Close()
 if res.StatusCode==304{return subscriptionFeed{Unchanged:true,ETag:etag,Modified:modified},nil}
 if res.StatusCode!=200{return subscriptionFeed{},errors.New("Calendar provider did not return a valid feed; redirects are not followed")}
 data,err:=io.ReadAll(io.LimitReader(res.Body,maxSubscriptionBytes+1))
 if err!=nil||len(data)>maxSubscriptionBytes{return subscriptionFeed{},errors.New("Calendar feed is too large or incomplete")}
 return subscriptionFeed{Data:data,ETag:cleanText(res.Header.Get("ETag"),1024),Modified:cleanText(res.Header.Get("Last-Modified"),256)},nil
}
type subscriptionGroup struct{UID,Hash string;Calendar calical.Calendar}
func parseSubscriptionFeed(data []byte,loc *time.Location)(map[string]subscriptionGroup,error){
 // Reject incomplete documents before authorizing deletion of any previous UID.
 text:=strings.TrimSpace(strings.ReplaceAll(string(data),"\r\n","\n"))
 if !strings.HasPrefix(text,"BEGIN:VCALENDAR\n")||!strings.HasSuffix(text,"\nEND:VCALENDAR")||
 strings.Count(text,"BEGIN:VCALENDAR")!=1||strings.Count(text,"END:VCALENDAR")!=1{return nil,errors.New("Incomplete calendar document")}
 parsed,err:=calical.Parse(bytes.NewReader(data),loc)
 if err!=nil||len(parsed.Events)>10000{return nil,errors.New("Calendar feed could not be parsed")}
 groups:=map[string]subscriptionGroup{}
 parents:=map[string]int{}
 cancelled:=map[string]bool{}
 for _,e:=range parsed.Events{
  uid:=strings.TrimSpace(e.UID)
  if uid==""||len(uid)>1024{return nil,errors.New("Feed event is missing a stable UID")}
  if e.RecurrenceID==nil{parents[uid]++;cancelled[uid]=e.Cancelled}
  e.UID=uid
  group:=groups[uid];group.UID=uid;group.Calendar.Events=append(group.Calendar.Events,e);groups[uid]=group
 }
 for uid,g:=range groups{
  if parents[uid]!=1{return nil,errors.New("Feed contains duplicate or orphaned event UIDs")}
  if cancelled[uid]{delete(groups,uid);continue}
  payload,err:=json.Marshal(g.Calendar.Events);if err!=nil{return nil,err}
  hash:=sha256.Sum256(payload);g.Hash=hex.EncodeToString(hash[:]);groups[uid]=g
 }
 return groups,nil
}
