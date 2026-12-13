package api

import (
    "context"
    "crypto/hmac"
    "crypto/sha256"
    "encoding/base64"
    "encoding/hex"
    "errors"
    "net/http"
    "strings"
    "time"

    "github.com/golang-jwt/jwt/v5"
    "github.com/google/uuid"
    "github.com/jackc/pgx/v5"
)

const sessionIdle = 180 * 24 * time.Hour
const sessionAccess = 15 * time.Minute
const sessionGrace = 2 * time.Minute
const sessionCookie = "calden-refresh"

var errSessionInvalid = errors.New("invalid persistent session")
var errSessionRefresh = errors.New("access renewal required")

type sessionRow struct {
    ID uuid.UUID
    UserID uuid.UUID
    RefreshHash string
    PreviousHash *string
    PreviousUntil *time.Time
    AccessHash string
    AccessExpires time.Time
    IdleExpires time.Time
    Created time.Time
    Revoked bool
}

const sessionColumns = "id,user_id,refresh_hash,previous_refresh_hash,previous_refresh_until,access_hash,access_expires,idle_expires,created_at,revoked"

func sessionDigest(raw string) string {
    sum := sha256.Sum256([]byte(raw))
    return hex.EncodeToString(sum[:])
}

func (s *server) sessionProof(label, raw string) string {
    mac := hmac.New(sha256.New, s.jwtSecret)
    mac.Write([]byte("calden/session/v1/" + label + "\x00" + raw))
    return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *server) accessProof(refresh string, sid uuid.UUID) string {
    return "cda." + sid.String() + "." + s.sessionProof("access", refresh)
}

func (s *server) nextRefresh(refresh string, sid uuid.UUID) string {
    return "cdr." + sid.String() + "." + s.sessionProof("rotate", refresh)
}

func sessionID(raw, prefix string) (uuid.UUID, error) {
    parts := strings.Split(raw, ".")
    if len(parts) != 3 || parts[0] != prefix || len(parts[2]) != 43 {
        return uuid.Nil, errSessionInvalid
    }
    id, err := uuid.Parse(parts[1])
    if err != nil { return uuid.Nil, errSessionInvalid }
    return id, nil
}

func sameSessionDigest(a, b string) bool { return hmac.Equal([]byte(a), []byte(b)) }

func scanSession(row pgx.Row) (sessionRow, error) {
    var r sessionRow
    err := row.Scan(&r.ID, &r.UserID, &r.RefreshHash, &r.PreviousHash, &r.PreviousUntil,
        &r.AccessHash, &r.AccessExpires, &r.IdleExpires, &r.Created, &r.Revoked)
    return r, err
}

func nullableSessionTime(t time.Time) any {
    if t.IsZero() { return nil }
    return t
}

func (s *server) legacyIdentity(raw string) (uuid.UUID, time.Time, time.Time, error) {
    token, err := jwt.Parse(raw, func(t *jwt.Token) (any, error) {
        if t.Method != jwt.SigningMethodHS256 { return nil, errSessionInvalid }
        return s.jwtSecret, nil
    }, jwt.WithExpirationRequired(), jwt.WithIssuedAt())
    if err != nil || token == nil || !token.Valid { return uuid.Nil, time.Time{}, time.Time{}, errSessionInvalid }
    claims, ok := token.Claims.(jwt.MapClaims)
    if !ok { return uuid.Nil, time.Time{}, time.Time{}, errSessionInvalid }
    id, err := uuid.Parse(asString(claims["sub"]))
    expiry, e1 := claims.GetExpirationTime()
    issued, e2 := claims.GetIssuedAt()
    if err != nil || e1 != nil || e2 != nil || expiry == nil || issued == nil {
        return uuid.Nil, time.Time{}, time.Time{}, errSessionInvalid
    }
    return id, expiry.Time, issued.Time, nil
}

func (s *server) sessionIdentity(ctx context.Context, raw string) (uuid.UUID, time.Time, time.Time, string, error) {
    if strings.HasPrefix(raw, "cda.") {
        sid, err := sessionID(raw, "cda")
        if err != nil { return uuid.Nil, time.Time{}, time.Time{}, "", err }
        var user uuid.UUID
        var expiry *time.Time
        digest := sessionDigest(raw)
        err = s.db.QueryRow(ctx, `SELECT user_id,CASE WHEN access_hash=$2 THEN access_expires
            WHEN previous_access_hash=$2 THEN previous_access_expires ELSE NULL END
            FROM user_sessions WHERE id=$1 AND NOT revoked AND idle_expires>now()`, sid, digest).Scan(&user,&expiry)
        if errors.Is(err,pgx.ErrNoRows) { err = errSessionInvalid }
        if err != nil { return uuid.Nil,time.Time{},time.Time{},"",err }
        if expiry==nil || !time.Now().Before(*expiry) { return uuid.Nil,time.Time{},time.Time{},"",errSessionRefresh }
        return user,*expiry,time.Time{},sid.String(),nil
    }
    id, expiry, issued, err := s.legacyIdentity(raw)
    if err != nil { return uuid.Nil,time.Time{},time.Time{},"",err }
    var valid bool
    err = s.db.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND active
        AND (session_not_before IS NULL OR session_not_before<=$2))
        AND NOT EXISTS(SELECT 1 FROM user_sessions WHERE legacy_hash=$3)`,id,issued,sessionDigest(raw)).Scan(&valid)
    if err != nil { return uuid.Nil,time.Time{},time.Time{},"",err }
    if !valid { return uuid.Nil,time.Time{},time.Time{},"",errSessionInvalid }
    return id,expiry,issued,"",nil
}

func (s *server) issueSession(ctx context.Context, raw string) (sessionRow,string,string,error) {
    var zero sessionRow
    now := time.Now().UTC()
    tx, err := s.db.Begin(ctx)
    if err != nil { return zero,"","",err }
    defer tx.Rollback(ctx)
    var r sessionRow
    var refresh string
    if strings.HasPrefix(raw,"cdr.") {
        sid, e := sessionID(raw,"cdr")
        if e != nil { return zero,"","",e }
        r, err = scanSession(tx.QueryRow(ctx,"SELECT "+sessionColumns+" FROM user_sessions WHERE id=$1 FOR UPDATE",sid))
        refresh = raw
    } else {
        id, _, issued, e := s.legacyIdentity(raw)
        if e != nil { return zero,"","",e }
        var active bool
        var notBefore *time.Time
        e = tx.QueryRow(ctx,"SELECT active,session_not_before FROM users WHERE id=$1 FOR UPDATE",id).Scan(&active,&notBefore)
        if errors.Is(e,pgx.ErrNoRows) || e == nil && (!active || notBefore != nil && issued.Before(*notBefore)) {
            return zero,"","",errSessionInvalid
        }
        if e != nil { return zero,"","",e }
        legacy := sessionDigest(raw)
        r, err = scanSession(tx.QueryRow(ctx,"SELECT "+sessionColumns+" FROM user_sessions WHERE legacy_hash=$1 FOR UPDATE",legacy))
        if errors.Is(err,pgx.ErrNoRows) {
            sid := uuid.New()
            refresh = "cdr." + sid.String() + "." + s.sessionProof("migration",raw)
            access := s.accessProof(refresh,sid)
            r, err = scanSession(tx.QueryRow(ctx,`INSERT INTO user_sessions
                (id,user_id,legacy_hash,refresh_hash,access_hash,access_expires,idle_expires,created_at)
                VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING `+sessionColumns,
                sid,id,legacy,sessionDigest(refresh),sessionDigest(access),now.Add(sessionAccess),now.Add(sessionIdle),now))
        } else if err == nil {
            if now.After(r.Created.Add(sessionGrace)) { return zero,"","",errSessionInvalid }
            refresh = "cdr." + r.ID.String() + "." + s.sessionProof("migration",raw)
        }
    }
    if errors.Is(err,pgx.ErrNoRows) { return zero,"","",errSessionInvalid }
    if err != nil { return zero,"","",err }
    if r.Revoked || !now.Before(r.IdleExpires) { return zero,"","",errSessionInvalid }
    digest := sessionDigest(refresh)
    if !sameSessionDigest(digest,r.RefreshHash) {
        if r.PreviousHash == nil || !sameSessionDigest(digest,*r.PreviousHash) {
            return zero,"","",errSessionInvalid
        }
        if r.PreviousUntil == nil || now.After(*r.PreviousUntil) {
            if _,err = tx.Exec(ctx,"UPDATE user_sessions SET revoked=TRUE WHERE id=$1",r.ID);err!=nil{return zero,"","",err}
            if err=tx.Commit(ctx);err!=nil{return zero,"","",err}
            return zero,"","",errSessionInvalid
        }
        refresh = s.nextRefresh(refresh,r.ID)
        if !sameSessionDigest(sessionDigest(refresh),r.RefreshHash) { return zero,"","",errSessionInvalid }
    } else if !now.Add(time.Minute).Before(r.AccessExpires) {
        next := s.nextRefresh(refresh,r.ID)
        access := s.accessProof(next,r.ID)
        r,err=scanSession(tx.QueryRow(ctx,`UPDATE user_sessions SET
            previous_refresh_hash=refresh_hash,previous_refresh_until=$2,
            previous_access_hash=access_hash,previous_access_expires=access_expires,
            refresh_hash=$3,access_hash=$4,access_expires=$5,idle_expires=$6
            WHERE id=$1 RETURNING `+sessionColumns,r.ID,now.Add(sessionGrace),sessionDigest(next),sessionDigest(access),now.Add(sessionAccess),now.Add(sessionIdle)))
        if err!=nil{return zero,"","",err}
        refresh=next
    }
    access:=s.accessProof(refresh,r.ID)
    if !sameSessionDigest(sessionDigest(access),r.AccessHash) { return zero,"","",errSessionInvalid }
    if err=tx.Commit(ctx);err!=nil{return zero,"","",err}
    return r,access,refresh,nil
}

func browserSessionRequest(r *http.Request) bool { return r.Header.Get("X-Calden-Browser-Session") == "1" }
func validBrowserSessionRequest(r *http.Request) bool {
    site:=r.Header.Get("Sec-Fetch-Site")
    return site=="" || site=="same-origin" || site=="none"
}
func sessionSecure(r *http.Request) bool { return r.TLS!=nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"),"https") }
func sessionBearer(r *http.Request) string {
    header:=r.Header.Get("Authorization")
    if !strings.HasPrefix(header,"Bearer "){return ""}
    return strings.TrimSpace(strings.TrimPrefix(header,"Bearer "))
}
func sessionRefreshCredential(r *http.Request) string {
    raw:=sessionBearer(r)
    if strings.HasPrefix(raw,"browser:") {
        if !browserSessionRequest(r) || !validBrowserSessionRequest(r) {return ""}
        c,err:=r.Cookie(sessionCookie)
        if err!=nil{return ""}
        id,e:=sessionID(c.Value,"cdr")
        if e!=nil || "browser:"+id.String()!=raw{return ""}
        return c.Value
    }
    return raw
}
func setSessionCookie(w http.ResponseWriter,r *http.Request,value string,maxAge int) {
    http.SetCookie(w,&http.Cookie{Name:sessionCookie,Value:value,Path:"/api/session",HttpOnly:true,
        Secure:sessionSecure(r),SameSite:http.SameSiteStrictMode,MaxAge:maxAge})
}
func (s *server) loginSession(w http.ResponseWriter,r *http.Request,legacy string)(string,error){
    if !browserSessionRequest(r) && r.Header.Get("X-Calden-Session-Protocol")!="2"{return legacy,nil}
    if browserSessionRequest(r) && !validBrowserSessionRequest(r){return "",errSessionInvalid}
    row,_,refresh,err:=s.issueSession(r.Context(),legacy)
    if err!=nil{return "",err}
    w.Header().Set("Cache-Control","no-store")
    if browserSessionRequest(r){
        setSessionCookie(w,r,refresh,int(time.Until(row.IdleExpires).Seconds()))
        return "browser:"+row.ID.String(),nil
    }
    return refresh,nil
}

func (s *server) refreshSession(w http.ResponseWriter,r *http.Request) {
    w.Header().Set("Cache-Control","no-store")
    browser:=browserSessionRequest(r)
    if browser && !validBrowserSessionRequest(r) { writeError(w,403,"Cross-origin session renewal is not allowed");return }
    raw:=sessionRefreshCredential(r)
    if raw=="" || len(raw)>4096 {invalidSession(w,"Session expired. Please sign in again");return}
    row,access,refresh,err:=s.issueSession(r.Context(),raw)
    if errors.Is(err,errSessionInvalid){invalidSession(w,"Session expired. Please sign in again");return}
    if err!=nil{writeError(w,503,"Session renewal is temporarily unavailable. Please retry.");return}
    result:=map[string]any{"token":access,"session_id":row.ID.String(),"expires_in":int(time.Until(row.AccessExpires).Seconds())}
    if browser {setSessionCookie(w,r,refresh,int(time.Until(row.IdleExpires).Seconds()))}else{result["refresh_token"]=refresh}
    writeJSON(w,200,result)
}

func (s *server) logoutSession(w http.ResponseWriter,r *http.Request) {
    w.Header().Set("Cache-Control","no-store")
    if browserSessionRequest(r) && !validBrowserSessionRequest(r) {writeError(w,403,"Cross-origin logout is not allowed");return}
    raw:=sessionRefreshCredential(r)
    var err error
    if strings.HasPrefix(raw,"cdr.") || strings.HasPrefix(raw,"cda.") {
        digest:=sessionDigest(raw)
        _,err=s.db.Exec(r.Context(),`UPDATE user_sessions SET revoked=TRUE WHERE
            refresh_hash=$1 OR (previous_refresh_hash=$1 AND previous_refresh_until>now())
            OR (access_hash=$1 AND access_expires>now()) OR (previous_access_hash=$1 AND previous_access_expires>now())`,digest)
    } else if id,expiry,_,e:=s.legacyIdentity(raw);e==nil{
        digest:=sessionDigest(raw)
        _,err=s.db.Exec(r.Context(),`INSERT INTO user_sessions
            (id,user_id,legacy_hash,refresh_hash,access_hash,access_expires,idle_expires,revoked)
            VALUES($1,$2,$3,$4,$5,$6,$6,TRUE) ON CONFLICT(legacy_hash) DO UPDATE SET revoked=TRUE`,
            uuid.New(),id,digest,"revoked:"+digest,"revoked:"+digest,expiry)
    }
    if err!=nil{writeError(w,503,"Session logout is temporarily unavailable.");return}
    if browserSessionRequest(r){setSessionCookie(w,r,"",-1)}
    writeJSON(w,200,map[string]bool{"success":true})
}
