package api

import (
    "testing"
    "context"
    "errors"
    "os"
    "strings"
    "time"
    "github.com/gigabytegrove/calden/internal/store"
    "github.com/jackc/pgx/v5/pgxpool"
    "github.com/google/uuid"
)

func TestPersistentSessionProofs(t *testing.T) {
    s := &server{jwtSecret: []byte("test-only-session-secret")}
    id := uuid.New()
    raw := "cdr."+id.String()+"."+s.sessionProof("migration","legacy")
    if got,err:=sessionID(raw,"cdr");err!=nil||got!=id{t.Fatalf("session ID: %v %v",got,err)}
    next:=s.nextRefresh(raw,id)
    if next==raw || next!=s.nextRefresh(raw,id){t.Fatal("rotation must be distinct and retry-safe")}
    access:=s.accessProof(next,id)
    if access==next || sessionDigest(access)==sessionDigest(next){t.Fatal("access and refresh must be distinct")}
    if _,err:=sessionID(access,"cdr");err==nil{t.Fatal("access is not a refresh credential")}
}

func TestPersistentSessionLifecycle(t *testing.T) {
    raw:=strings.TrimSpace(os.Getenv("CALDEN_TEST_DATABASE_URL"))
    if raw==""{t.Skip("Set CALDEN_TEST_DATABASE_URL to an isolated test database")}
    cfg,err:=pgxpool.ParseConfig(raw)
    if err!=nil{t.Fatal(err)}
    if cfg.ConnConfig.Database!="calden_test"&&!strings.HasPrefix(cfg.ConnConfig.Database,"calden_test_"){t.Fatal("Refusing to migrate non-test database")}
    ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
    db,err:=store.Open(ctx,raw);if err!=nil{t.Fatal(err)};defer db.Close()
    if err=store.Migrate(ctx,db);err!=nil{t.Fatal(err)}
    var uid uuid.UUID
    err=db.QueryRow(ctx,`INSERT INTO users(username,display_name,password_hash,role,initials)
        VALUES($1,'Session Test','test-only','member','ST') RETURNING id`,"persistent_test_"+uuid.NewString()).Scan(&uid)
    if err!=nil{t.Fatal(err)}
    defer db.Exec(context.Background(),"DELETE FROM users WHERE id=$1",uid)
    s:=&server{db:db,jwtSecret:[]byte("test-only-persistent-session-secret")}
    legacy,err:=s.token(uid,"member");if err!=nil{t.Fatal(err)}
    row,access,refresh,err:=s.issueSession(ctx,legacy);if err!=nil{t.Fatal(err)}
    if row.IdleExpires.Sub(row.Created)!=sessionIdle{t.Fatalf("Unexpected idle expiration: %v",row.IdleExpires)}
    if id,_,_,_,err:=s.sessionIdentity(ctx,access);err!=nil||id!=uid{t.Fatalf("Access failed: %v %v",id,err)}
    if _,_,_,_,err:=s.sessionIdentity(ctx,legacy);!errors.Is(err,errSessionInvalid){t.Fatalf("Legacy token survived exchange: %v",err)}
    if _,err=db.Exec(ctx,"UPDATE user_sessions SET access_expires=now()-interval '1 second' WHERE id=$1",row.ID);err!=nil{t.Fatal(err)}
    if _,_,_,_,err:=s.sessionIdentity(ctx,access);!errors.Is(err,errSessionRefresh){t.Fatalf("Expired access: %v",err)}
    _,nextAccess,nextRefresh,err:=s.issueSession(ctx,refresh);if err!=nil{t.Fatal(err)}
    if nextRefresh==refresh||nextAccess==access{t.Fatal("Refresh did not rotate")}
    _,retryAccess,retryRefresh,err:=s.issueSession(ctx,refresh)
    if err!=nil||retryRefresh!=nextRefresh||retryAccess!=nextAccess{t.Fatalf("Retry failed: %v",err)}
    if _,err=db.Exec(ctx,"UPDATE user_sessions SET previous_refresh_until=now()-interval '1 second' WHERE id=$1",row.ID);err!=nil{t.Fatal(err)}
    if _,_,_,err=s.issueSession(ctx,refresh);!errors.Is(err,errSessionInvalid){t.Fatalf("Replay accepted: %v",err)}
    if _,_,_,_,err=s.sessionIdentity(ctx,nextAccess);!errors.Is(err,errSessionInvalid){t.Fatalf("Replay did not revoke session: %v",err)}
    newLegacy,err:=s.token(uid,"member");if err!=nil{t.Fatal(err)}
    _,newAccess,newRefresh,err:=s.issueSession(ctx,newLegacy);if err!=nil{t.Fatal(err)}
    if _,err=db.Exec(ctx,"UPDATE users SET password_hash='changed-test-password' WHERE id=$1",uid);err!=nil{t.Fatal(err)}
    if _,_,_,err=s.issueSession(ctx,newRefresh);!errors.Is(err,errSessionInvalid){t.Fatalf("Password change did not revoke refresh: %v",err)}
    if _,_,_,_,err=s.sessionIdentity(ctx,newAccess);!errors.Is(err,errSessionInvalid){t.Fatalf("Password change did not revoke access: %v",err)}
}
