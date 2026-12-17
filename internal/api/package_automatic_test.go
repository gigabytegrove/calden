package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gigabytegrove/calden/internal/secrets"
	"github.com/gigabytegrove/calden/internal/store"
	"github.com/google/uuid"
)

func packageFixture(sender, subject, body string, date time.Time) string {
	return fmt.Sprintf("From: %s\r\nSubject: %s\r\nDate: %s\r\n\r\n%s", sender, subject, date.Format(time.RFC1123Z), body)
}
func TestPackageAutomaticObservation(t *testing.T) {
	now := time.Now()
	cases := []struct{ sender, subject, body, want string }{
		{"alerts@ups.com", "Your package is out for delivery", "1Z999AA10123456784", "out_for_delivery"},
		{"alerts@fedex.com", "Your package has been delivered", "Tracking number 123456789012", "delivered"},
		{"alerts@usps.com", "Delivery exception", "9400111899223856922204", "exception"},
		{"alerts@ups.com.evil.example", "Your package has been delivered", "1Z999AA10123456784", ""},
		{"alerts@ups.com", "Your package will be delivered to you", "1Z999AA10123456784", ""},
		{"alerts@ups.com", "Your package has been delivered", "1Z999AA10123456784 1Z999AA10123456785", ""},
		{"alerts@usps.com", "Informed Delivery: package delivered", "9400111899223856922204", ""},
	}
	for _, c := range cases {
		raw := packageFixture(c.sender, c.subject, c.body, now)
		_, found, err := extractEmailPackages(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := observePackageMail(raw, found, false).Status; got != c.want {
			t.Errorf("%s %s: got %q want %q", c.sender, c.subject, got, c.want)
		}
	}
}
func packageDigestFixture(t *testing.T, date time.Time) string {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 250, 100)), nil); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("From: digest@email.informeddelivery.usps.com\r\nSubject: Your Informed Delivery Daily Digest\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; boundary=x\r\n\r\n--x\r\nContent-Type: text/html\r\n\r\n<html><img src=\"https://evil.invalid/tracking.png\"></html>\r\n--x\r\nContent-Type: image/jpeg\r\nContent-Transfer-Encoding: base64\r\nContent-ID: <envelope>\r\n\r\n%s\r\n--x--\r\n", date.Format(time.RFC1123Z), base64.StdEncoding.EncodeToString(b.Bytes()))
}
func TestPackageDigestPreviews(t *testing.T) {
	raw := packageDigestFixture(t, time.Now())
	_, found, err := extractEmailPackages(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatal("image-only digest produced package IDs")
	}
	if got := observePackageMail(raw, found, false); len(got.Images) != 0 {
		t.Fatal("private previews saved without opt-in")
	}
	got := observePackageMail(raw, found, true)
	if len(got.Images) != 1 || got.DigestDate == "" {
		t.Fatalf("missing preview: %#v", got)
	}
	if _, err = jpeg.Decode(bytes.NewReader(got.Images[0])); err != nil {
		t.Fatal(err)
	}
	forged := strings.Replace(raw, "digest@email.informeddelivery.usps.com", "digest@evil.example", 1)
	if got = observePackageMail(forged, nil, true); len(got.Images) != 0 {
		t.Fatal("unrelated email image accepted")
	}
}

type packageRoundTrip func(*http.Request) (*http.Response, error)

func (f packageRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestPackageShip24Contract(t *testing.T) {
	j := packageProviderJob{ID: uuid.New(), Carrier: "usps", Number: "9400111899223856922204"}
	clientID := uuid.NewSHA1(j.ID, []byte(j.Carrier+":"+j.Number)).String()
	client := &http.Client{Transport: packageRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != ship24Endpoint || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatal("unexpected provider request")
		}
		body, _ := io.ReadAll(r.Body)
		for _, want := range []string{j.Number, clientID, "us-post", "restrictTrackingToCourierCode"} {
			if !strings.Contains(string(body), want) {
				t.Fatalf("missing %s", want)
			}
		}
		raw := fmt.Sprintf(`{"data":{"trackings":[{"tracker":{"trackingNumber":%q,"clientTrackerId":%q},"shipment":{"statusMilestone":"out_for_delivery","delivery":{"estimatedDeliveryDate":"2026-12-17T17:00:00"}}}]}}`, j.Number, clientID)
		return &http.Response{StatusCode: 201, Body: io.NopCloser(strings.NewReader(raw)), Header: make(http.Header)}, nil
	})}
	status, date, _, err := ship24Track(context.Background(), client, "test-key", j)
	if err != nil || status != "out_for_delivery" || date != "2026-12-17" {
		t.Fatalf("unexpected result %q %q %v", status, date, err)
	}
}
func TestPackageDatabaseIntegrationAutomatic(t *testing.T) {
	uri := os.Getenv("CALDEN_TEST_DATABASE_URL")
	if uri == "" {
		t.Skip("set CALDEN_TEST_DATABASE_URL to isolated PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := store.Open(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	owner, other := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{owner, other} {
		if _, err = db.Exec(ctx, "INSERT INTO users(id,username,display_name,password_hash,initials,role) VALUES($1,$2,'Tester','test','T','admin')", id, id.String()); err != nil {
			t.Fatal(err)
		}
		defer db.Exec(ctx, "DELETE FROM users WHERE id=$1", id)
	}
	if _, err = db.Exec(ctx, "UPDATE app_settings SET value='true' WHERE key='packages_enabled'"); err != nil {
		t.Fatal(err)
	}
	s := &server{db: db, jwtSecret: []byte(strings.Repeat("a", 48))}
	tracking := "1Z999AA10123456784"
	now := time.Now().Truncate(time.Second)
	ingest := func(subject string, date time.Time) packageImportResult {
		t.Helper()
		out, e := s.storePackageMailRaw(ctx, owner, packageFixture("notify@ups.com", subject, tracking, date))
		if e != nil {
			t.Fatal(e)
		}
		return out
	}
	if got := ingest("Your shipment is in transit", now.Add(-3*time.Hour)); got.Created != 1 {
		t.Fatalf("creation %#v", got)
	}
	if got := ingest("Your package is out for delivery", now.Add(-time.Hour)); got.Updated != 1 {
		t.Fatalf("update %#v", got)
	}
	if got := ingest("Your package is out for delivery", now); got.Updated != 0 {
		t.Fatalf("duplicate status %#v", got)
	}
	if got := ingest("Your shipment is in transit", now.Add(-30*time.Minute)); got.Updated != 0 {
		t.Fatalf("stale status %#v", got)
	}
	var status string
	if err = db.QueryRow(ctx, "SELECT status FROM package_shipments WHERE owner_id=$1", owner).Scan(&status); err != nil || status != "out_for_delivery" {
		t.Fatalf("status %s %v", status, err)
	}
	if _, err = db.Exec(ctx, "UPDATE package_shipments SET status_source='manual' WHERE owner_id=$1", owner); err != nil {
		t.Fatal(err)
	}
	if got := ingest("Your package has been delivered", now.Add(time.Minute)); got.Updated != 0 {
		t.Fatal("manual update overwritten")
	}
	var alerts int
	if err = db.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='package_update'", owner).Scan(&alerts); err != nil || alerts != 1 {
		t.Fatalf("expected one notification: %d %v", alerts, err)
	}
	if _, err = db.Exec(ctx, "INSERT INTO package_mail_preferences(owner_id,mail_previews) VALUES($1,true)", owner); err != nil {
		t.Fatal(err)
	}
	raw := packageDigestFixture(t, now)
	got, err := s.storePackageMailRaw(ctx, owner, raw)
	if err != nil || got.Images != 1 {
		t.Fatalf("preview import %#v %v", got, err)
	}
	got, err = s.storePackageMailRaw(ctx, owner, raw)
	if err != nil || got.Images != 0 {
		t.Fatalf("preview dedup %#v %v", got, err)
	}
	var id uuid.UUID
	if err = db.QueryRow(ctx, "SELECT id FROM package_mail_previews WHERE owner_id=$1", owner).Scan(&id); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("GET", "/api/packages/mail-previews/image/"+id.String(), nil).WithContext(withActor(ctx, actor{ID: other, Role: "admin"}))
	request.SetPathValue("id", id.String())
	rec := httptest.NewRecorder()
	s.getPackageMailPreview(rec, request)
	if rec.Code != 404 {
		t.Fatalf("other user can read preview: %d", rec.Code)
	}
	request = request.WithContext(withActor(ctx, actor{ID: owner, Role: "admin"}))
	rec = httptest.NewRecorder()
	s.getPackageMailPreview(rec, request)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "jpeg_base64") {
		t.Fatalf("owner preview: %d %s", rec.Code, rec.Body.String())
	}
	// Provider and user preferences round-trip; no real network calls.
	req := httptest.NewRequest("PUT", "/api/packages/mail-preferences", strings.NewReader(`{"carriers":["ups","usps"],"mail_previews":false,"provider_tracking":true}`)).WithContext(withActor(ctx, actor{ID: owner, Role: "admin"}))
	rec = httptest.NewRecorder()
	s.savePackageMailPreferences(rec, req)
	if rec.Code != 200 {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body.String())
	}
	if err = db.QueryRow(ctx, "SELECT count(*) FROM package_mail_previews WHERE owner_id=$1", owner).Scan(&alerts); err != nil || alerts != 0 {
		t.Fatal("disabling previews did not erase images")
	}
}

func TestPackageDatabaseIntegrationProvider(t *testing.T) {
	uri := os.Getenv("CALDEN_TEST_DATABASE_URL")
	if uri == "" {
		t.Skip("set CALDEN_TEST_DATABASE_URL")
	}
	ctx := context.Background()
	db, err := store.Open(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	owner := uuid.New()
	if _, err = db.Exec(ctx, "INSERT INTO users(id,username,display_name,password_hash,initials,role) VALUES($1,$2,'Tester','test','T','admin')", owner, owner.String()); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DELETE FROM users WHERE id=$1", owner)
	if _, err = db.Exec(ctx, "UPDATE app_settings SET value='true' WHERE key='packages_enabled'"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, "INSERT INTO package_mail_preferences(owner_id,provider_tracking) VALUES($1,true)", owner); err != nil {
		t.Fatal(err)
	}
	var c packageProviderConfig
	if err = db.QueryRow(ctx, "INSERT INTO package_provider_config(sealed_api_key,enabled) VALUES('test',true) ON CONFLICT(singleton) DO UPDATE SET enabled=true,generation=gen_random_uuid() RETURNING generation").Scan(&c.Generation); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DELETE FROM package_provider_config")
	var j packageProviderJob
	j.Owner = owner
	j.Carrier = "ups"
	j.Number = "1Z999AA10123456784"
	if err = db.QueryRow(ctx, "INSERT INTO package_shipments(owner_id,label,carrier,tracking_number,status,status_source) VALUES($1,'Test','ups',$2,'in_transit','email') RETURNING id,updated_at", owner, j.Number).Scan(&j.ID, &j.Updated); err != nil {
		t.Fatal(err)
	}
	s := &server{db: db, jwtSecret: []byte(strings.Repeat("a", 48))}
	if err = s.applyPackageProvider(ctx, c, j, "out_for_delivery", "2026-12-17", "09:00–12:00"); err != nil {
		t.Fatal(err)
	}
	var status, source, date string
	if err = db.QueryRow(ctx, "SELECT status,status_source,expected_date::text FROM package_shipments WHERE id=$1", j.ID).Scan(&status, &source, &date); err != nil || status != "out_for_delivery" || source != "provider" || date != "2026-12-17" {
		t.Fatalf("provider state %q %q %q %v", status, source, date, err)
	}
	if err = s.applyPackageProvider(ctx, c, j, "delivered", "", ""); err == nil {
		t.Fatal("stale provider job overwrote newer shipment")
	}
	// Gmail OAuth configuration and authorize URL use the real documented scope.
	body := `{"client_id":"123.apps.googleusercontent.com","redirect_uri":"https://calden.example/api/packages/gmail/callback","client_secret":"test-secret","enabled":true}`
	req := httptest.NewRequest("PUT", "/api/integrations/gmail-mail/config", strings.NewReader(body)).WithContext(withActor(ctx, actor{ID: owner, Role: "admin"}))
	rec := httptest.NewRecorder()
	s.saveGmailMailConfig(rec, req)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "test-secret") {
		t.Fatalf("gmail config %d %s", rec.Code, rec.Body.String())
	}
	defer db.Exec(ctx, "DELETE FROM gmail_mail_config")
	req = httptest.NewRequest("POST", "/api/packages/gmail/authorize", nil).WithContext(withActor(ctx, actor{ID: owner, Role: "admin"}))
	req.Header.Set("Origin", "https://calden.example")
	rec = httptest.NewRecorder()
	s.authorizeGmailMail(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "accounts.google.com") || !strings.Contains(rec.Body.String(), "gmail.readonly") || !strings.Contains(rec.Body.String(), "code_challenge") {
		t.Fatalf("gmail auth %d %s", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) != 1 || !rec.Result().Cookies()[0].HttpOnly || !rec.Result().Cookies()[0].Secure {
		t.Fatal("oauth binding not secured")
	}
}

func TestPackageDatabaseIntegrationDeliveryImages(t *testing.T) {
	uri := os.Getenv("CALDEN_TEST_DATABASE_URL")
	if uri == "" {
		t.Skip("set CALDEN_TEST_DATABASE_URL to isolated PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, e := store.Open(ctx, uri)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = store.Migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	owner, other := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{owner, other} {
		if _, e = db.Exec(ctx, "INSERT INTO users(id,username,display_name,password_hash,initials,role) VALUES($1,$2,'Tester','test','T','admin')", id, id.String()); e != nil {
			t.Fatal(e)
		}
		defer db.Exec(ctx, "DELETE FROM users WHERE id=$1", id)
	}
	if _, e = db.Exec(ctx, "UPDATE app_settings SET value='true' WHERE key='packages_enabled'"); e != nil {
		t.Fatal(e)
	}
	s := &server{db: db, jwtSecret: []byte(strings.Repeat("a", 48))}
	raw := strings.ReplaceAll(packageDigestFixture(t, time.Now()), "digest@email.informeddelivery.usps.com", "notify@ups.com")
	raw = strings.Replace(raw, "Your Informed Delivery Daily Digest", "Your package has been delivered", 1)
	raw = strings.Replace(raw, "<html>", "<html>Tracking: 1Z999AA10123456784 ", 1)
	got, e := s.storePackageMailRaw(ctx, owner, raw)
	if e != nil || got.Created != 1 || got.Images != 0 {
		t.Fatalf("without opt-in: %#v %v", got, e)
	}
	if _, e = db.Exec(ctx, "INSERT INTO package_mail_preferences(owner_id,delivery_photos) VALUES($1,true)", owner); e != nil {
		t.Fatal(e)
	}
	got, e = s.storePackageMailRaw(ctx, owner, raw)
	if e != nil || got.Images != 1 {
		t.Fatalf("with opt-in: %#v %v", got, e)
	}
	got, e = s.storePackageMailRaw(ctx, owner, raw)
	if e != nil || got.Images != 0 {
		t.Fatalf("duplicate: %#v %v", got, e)
	}
	var id, photo uuid.UUID
	if e = db.QueryRow(ctx, "SELECT s.id,p.id FROM package_shipments s JOIN package_delivery_photos p ON p.shipment_id=s.id WHERE s.owner_id=$1", owner).Scan(&id, &photo); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(ctx, "UPDATE package_shipments SET shared=true WHERE id=$1", id); e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct {
		user uuid.UUID
		code int
	}{{other, 404}, {owner, 200}} {
		req := httptest.NewRequest("GET", "/api/packages/"+id.String()+"/delivery-photos/"+photo.String(), nil).WithContext(withActor(ctx, actor{ID: test.user, Role: "admin"}))
		req.SetPathValue("id", id.String())
		req.SetPathValue("photo", photo.String())
		rec := httptest.NewRecorder()
		s.getPackageDeliveryPhoto(rec, req)
		if rec.Code != test.code {
			t.Fatalf("privacy: expected %d got %d", test.code, rec.Code)
		}
	}
	req := httptest.NewRequest("PUT", "/api/packages/mail-preferences", strings.NewReader(`{"carriers":["ups"],"delivery_photos":false}`)).WithContext(withActor(ctx, actor{ID: owner, Role: "admin"}))
	rec := httptest.NewRecorder()
	s.savePackageMailPreferences(rec, req)
	var count int
	if rec.Code != 200 {
		t.Fatalf("disable: %d %s", rec.Code, rec.Body.String())
	}
	if e = db.QueryRow(ctx, "SELECT count(*) FROM package_delivery_photos WHERE shipment_id=$1", id).Scan(&count); e != nil || count != 0 {
		t.Fatalf("photo deletion: %d %v", count, e)
	}
}

func TestPackageDatabaseIntegrationMonita(t *testing.T) {
	uri := os.Getenv("CALDEN_TEST_DATABASE_URL")
	if uri == "" {
		t.Skip("set CALDEN_TEST_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, e := store.Open(ctx, uri)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = store.Migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	owner := uuid.New()
	if _, e = db.Exec(ctx, "INSERT INTO users(id,username,display_name,password_hash,initials,role) VALUES($1,$2,'Tester','test','T','admin')", owner, owner.String()); e != nil {
		t.Fatal(e)
	}
	defer db.Exec(ctx, "DELETE FROM users WHERE id=$1", owner)
	if _, e = db.Exec(ctx, "UPDATE app_settings SET value='true' WHERE key='packages_enabled'"); e != nil {
		t.Fatal(e)
	}
	messages := make(chan string, 5)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/service/application/42/message" || r.Header.Get("Authorization") != "Bearer SA.test" {
			w.WriteHeader(400)
			return
		}
		messages <- string(data)
		w.WriteHeader(200)
	}))
	defer mock.Close()
	s := &server{db: db, jwtSecret: []byte(strings.Repeat("a", 48))}
	token, e := secrets.Seal(s.jwtSecret, "SA.test")
	if e != nil {
		t.Fatal(e)
	}
	cfg, _ := json.Marshal(monitaSettings{ServerURL: mock.URL, Token: token, ChannelID: 42, Enabled: true})
	integration := uuid.New()
	if _, e = db.Exec(ctx, "INSERT INTO integrations(id,kind,name,config,enabled) VALUES($1,'monita','Test Monita',$2,true)", integration, cfg); e != nil {
		t.Fatal(e)
	}
	defer db.Exec(ctx, "DELETE FROM integrations WHERE id=$1", integration)
	notify := func(status string) {
		t.Helper()
		tx, e := db.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		if e = packageNotify(ctx, tx, owner, status, false); e != nil {
			t.Fatal(e)
		}
		if e = tx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
	}
	notify("out_for_delivery")
	s.processPackageMonita(ctx)
	if len(messages) != 0 {
		t.Fatal("sent without consent")
	}
	if _, e = db.Exec(ctx, "INSERT INTO package_mail_preferences(owner_id,monita_alerts) VALUES($1,true)", owner); e != nil {
		t.Fatal(e)
	}
	notify("delivered")
	s.processPackageMonita(ctx)
	s.processPackageMonita(ctx)
	if len(messages) != 1 {
		t.Fatalf("expected one submission, got %d", len(messages))
	}
	if data := <-messages; !strings.Contains(data, "Package delivered") || strings.Contains(data, owner.String()) {
		t.Fatalf("unexpected alert: %s", data)
	}
	var outcome string
	if e = db.QueryRow(ctx, "SELECT outcome FROM package_monita_outbox WHERE owner_id=$1", owner).Scan(&outcome); e != nil || outcome != "sent" {
		t.Fatalf("outbox: %q %v", outcome, e)
	}
}
