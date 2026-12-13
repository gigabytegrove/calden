package api

import (
    "testing"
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
