package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const testConfig = `{
  "version": 1,
  "actions": {
    "porch_lights_on":  {"description": "Turn porch lights on", "phrases": ["porch lights on"], "adapter": "alexa", "target": "turn on porch lights", "operation": "command", "risk": "low", "confirmationRequired": false, "enabled": true},
    "good_night":       {"description": "Good night", "phrases": [], "adapter": "alexa", "target": "REPLACE_ME", "operation": "REPLACE", "risk": "low", "confirmationRequired": false, "enabled": false}
  }
}`

type fakeAdapter struct {
	err         error
	executeErrs []error
	calls       int
	lastAction  Action
	devices     []EchoDevice
	devicesErr  error
	askErr      error
	askCalls    int
	asks        []string
	askReplies  []string
	commands    []string
	phraseErrs  []error
	codeErrs    []error
	history      []AlexaHistoryRecord
	historyErrs  []error
	historyErr   error
	historyReads int
	prompt       string
	afterCode    string
	diag         *providerDiagnostics
}

func (f *fakeAdapter) setDiagnostics(diag *providerDiagnostics) {
	f.diag = diag
}

func (f *fakeAdapter) recordDiagnostic(ctx context.Context, actionID, call string, status int, err error) {
	if f == nil || f.diag == nil {
		return
	}
	if actionID == "" {
		actionID = diagnosticAction(ctx)
	}
	f.diag.add(providerDiagnostic{
		ActionID: actionID,
		ClientID: diagnosticClient(ctx),
		Call:     call,
		Status:   status,
		Outcome:  outcome(err),
	})
}

func diagnosticStatus(err error) int {
	if err == nil {
		return 200
	}
	return 502
}

func (f *fakeAdapter) Execute(ctx context.Context, a Action) error {
	f.calls++
	f.lastAction = a
	err := f.err
	if len(f.executeErrs) > 0 {
		err = f.executeErrs[0]
		f.executeErrs = f.executeErrs[1:]
	}
	f.recordDiagnostic(ctx, a.ID, "command", diagnosticStatus(err), err)
	return err
}

func (f *fakeAdapter) Ask(ctx context.Context, a Action, text string) (string, error) {
	f.askCalls++
	f.lastAction = a
	f.asks = append(f.asks, text)
	if f.askErr != nil {
		return "", f.askErr
	}
	if len(f.askReplies) > 0 {
		reply := f.askReplies[0]
		f.askReplies = f.askReplies[1:]
		return reply, nil
	}
	return "OK", nil
}

func (f *fakeAdapter) Command(ctx context.Context, a Action, text string) error {
	f.calls++
	f.lastAction = a
	f.commands = append(f.commands, text)
	if len(f.codeErrs) > 0 && strings.Contains(text, "one three five seven") {
		err := f.codeErrs[0]
		f.codeErrs = f.codeErrs[1:]
		f.recordDiagnostic(ctx, a.ID, "command", diagnosticStatus(err), err)
		return err
	}
	if len(f.phraseErrs) > 0 {
		err := f.phraseErrs[0]
		f.phraseErrs = f.phraseErrs[1:]
		f.recordDiagnostic(ctx, a.ID, "command", diagnosticStatus(err), err)
		return err
	}
	f.recordDiagnostic(ctx, a.ID, "command", diagnosticStatus(f.err), f.err)
	return f.err
}

func (f *fakeAdapter) History(ctx context.Context) ([]AlexaHistoryRecord, error) {
	if len(f.historyErrs) > 0 {
		err := f.historyErrs[0]
		f.historyErrs = f.historyErrs[1:]
		f.recordDiagnostic(ctx, "", "history", diagnosticStatus(err), err)
		return nil, err
	}
	if f.historyErr != nil {
		f.recordDiagnostic(ctx, "", "history", diagnosticStatus(f.historyErr), f.historyErr)
		return nil, f.historyErr
	}
	if len(f.history) > 0 {
		f.recordDiagnostic(ctx, "", "history", 200, nil)
		return f.history, nil
	}
	if len(f.commands) == 0 {
		return nil, nil
	}
	f.historyReads++
	reply := f.prompt
	if f.historyReads > 1 && f.afterCode != "" {
		reply = f.afterCode
	}
	if reply == "" {
		f.recordDiagnostic(ctx, "", "history", 200, nil)
		return nil, nil
	}
	f.recordDiagnostic(ctx, "", "history", 200, nil)
	return []AlexaHistoryRecord{{
		Timestamp:    time.Now().UnixMilli(),
		DeviceSerial: "serial-1",
		RecordKey:    "customer#1#ECHO#serial-1",
		Response:     reply,
	}}, nil
}

func (f *fakeAdapter) Devices(ctx context.Context) ([]EchoDevice, error) {
	return f.devices, f.devicesErr
}
func (f *fakeAdapter) Health(ctx context.Context) ProviderHealth { return ProviderOK }

func newTestServer(t *testing.T, ad AlexaAdapter) http.Handler {
	t.Helper()
	cat, err := ParseCatalog([]byte(testConfig))
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(ServerConfig{
		Catalog: cat, Adapter: ad, Version: "test",
		AllowedClientIDs: []string{"client-1"},
		RateLimitEnabled: true, RateLimitPerMinute: 3,
		IdempotencyEnabled: true, IdempotencyTTL: time.Minute,
	}).Routes()
}

func execReq(id, action string) *http.Request {
	body := `{"requestId":"` + id + `","actionId":"` + action + `","source":"android-debug","clientTimestamp":"2026-12-10T23:00:00Z"}`
	r := httptest.NewRequest(http.MethodPost, "/v1/actions/execute", strings.NewReader(body))
	r.Header.Set("CF-Access-Client-Id", "client-1")
	return r
}

func execDeviceReq(id, action, deviceID string) *http.Request {
	body := `{"requestId":"` + id + `","actionId":"` + action + `","deviceId":"` + deviceID + `","source":"android-debug","clientTimestamp":"2026-12-10T23:00:00Z"}`
	r := httptest.NewRequest(http.MethodPost, "/v1/actions/execute", strings.NewReader(body))
	r.Header.Set("CF-Access-Client-Id", "client-1")
	return r
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	var b struct{ Error struct{ Code string } }
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	return b.Error.Code
}

const id1 = "11111111-1111-4111-8111-111111111111"

func TestHealthIsPublic(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestServer(t, &fakeAdapter{}).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/health", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestUnauthorizedClientRejected(t *testing.T) {
	rec := httptest.NewRecorder()
	r := execReq(id1, "porch_lights_on")
	r.Header.Set("CF-Access-Client-Id", "someone-else")
	newTestServer(t, &fakeAdapter{}).ServeHTTP(rec, r)
	if rec.Code != 401 {
		t.Fatalf("want 401, got %d", rec.Code)
	}
}

func TestActionsListHidesMapping(t *testing.T) {
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/v1/actions", nil)
	r.Header.Set("CF-Access-Client-Id", "client-1")
	newTestServer(t, &fakeAdapter{}).ServeHTTP(rec, r)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "turn on porch lights") || strings.Contains(rec.Body.String(), "good_night") {
		t.Fatalf("unexpected body %s", rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"phrases":["porch lights on"]`) {
		t.Fatalf("action phrases missing from response: %s", rec.Body)
	}
}

func TestDevicesListRequiresClient(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestServer(t, &fakeAdapter{}).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/devices", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d", rec.Code)
	}
}

func TestDevicesListHidesSerial(t *testing.T) {
	device := EchoDevice{
		ID: echoDeviceID("private-serial"), Name: "Kitchen Echo",
		Family: "ECHO", Type: "ECHO_DOT", Online: true, Serial: "private-serial",
	}
	ad := &fakeAdapter{devices: []EchoDevice{device}}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/v1/devices", nil)
	r.Header.Set("CF-Access-Client-Id", "client-1")
	newTestServer(t, ad).ServeHTTP(rec, r)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"Kitchen Echo"`) ||
		strings.Contains(rec.Body.String(), "private-serial") {
		t.Fatalf("unexpected device response %d %s", rec.Code, rec.Body)
	}
}

func TestExecuteSuccess(t *testing.T) {
	ad := &fakeAdapter{}
	rec := httptest.NewRecorder()
	newTestServer(t, ad).ServeHTTP(rec, execReq(id1, "porch_lights_on"))
	if rec.Code != 200 || ad.calls != 1 || !strings.Contains(rec.Body.String(), `"accepted":true`) {
		t.Fatalf("got %d %s calls=%d", rec.Code, rec.Body, ad.calls)
	}
}

func TestExecuteUsesSelectedEchoAfterResolvingProviderInventory(t *testing.T) {
	device := EchoDevice{ID: echoDeviceID("serial-1"), Name: "Kitchen Echo", Online: true, Serial: "serial-1"}
	ad := &fakeAdapter{devices: []EchoDevice{device}}
	rec := httptest.NewRecorder()
	newTestServer(t, ad).ServeHTTP(rec, execDeviceReq(id1, "porch_lights_on", device.ID))
	if rec.Code != http.StatusOK || ad.calls != 1 || ad.lastAction.Device != "serial-1" {
		t.Fatalf("got %d %s calls=%d action=%+v", rec.Code, rec.Body, ad.calls, ad.lastAction)
	}
}

func TestDevicesListIncludesHouseholdDefault(t *testing.T) {
	device := EchoDevice{
		ID: echoDeviceID("private-serial"), Name: "Kitchen Echo",
		Family: "ECHO", Type: "ECHO_DOT", Online: true, Serial: "private-serial",
	}
	cat, err := ParseCatalog([]byte(testConfig))
	if err != nil {
		t.Fatal(err)
	}
	h := NewServer(ServerConfig{
		Catalog: cat, Adapter: &fakeAdapter{devices: []EchoDevice{device}}, Version: "test",
		AllowedClientIDs: []string{"client-1"},
		Settings:         Settings{Version: 1, DefaultDeviceID: device.ID},
	}).Routes()
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/v1/devices", nil)
	r.Header.Set("CF-Access-Client-Id", "client-1")
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"defaultDeviceId":"`+device.ID+`"`) ||
		strings.Contains(rec.Body.String(), "private-serial") {
		t.Fatalf("unexpected device response %d %s", rec.Code, rec.Body)
	}
}

func TestExecuteUsesHouseholdDefaultWhenRequestOmitsEcho(t *testing.T) {
	device := EchoDevice{ID: echoDeviceID("serial-1"), Name: "Kitchen Echo", Online: true, Serial: "serial-1"}
	ad := &fakeAdapter{devices: []EchoDevice{device}}
	cat, err := ParseCatalog([]byte(testConfig))
	if err != nil {
		t.Fatal(err)
	}
	h := NewServer(ServerConfig{
		Catalog: cat, Adapter: ad, Version: "test",
		AllowedClientIDs:   []string{"client-1"},
		Settings:           Settings{Version: 1, DefaultDeviceID: device.ID},
		IdempotencyEnabled: true, IdempotencyTTL: time.Minute,
	}).Routes()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, execReq(id1, "porch_lights_on"))
	if rec.Code != http.StatusOK || ad.calls != 1 || ad.lastAction.Device != "serial-1" {
		t.Fatalf("got %d %s calls=%d action=%+v", rec.Code, rec.Body, ad.calls, ad.lastAction)
	}
}

func TestExecuteRequestEchoOverridesHouseholdDefault(t *testing.T) {
	kitchen := EchoDevice{ID: echoDeviceID("serial-1"), Name: "Kitchen Echo", Online: true, Serial: "serial-1"}
	garage := EchoDevice{ID: echoDeviceID("serial-2"), Name: "Garage Echo", Online: true, Serial: "serial-2"}
	ad := &fakeAdapter{devices: []EchoDevice{kitchen, garage}}
	cat, err := ParseCatalog([]byte(testConfig))
	if err != nil {
		t.Fatal(err)
	}
	h := NewServer(ServerConfig{
		Catalog: cat, Adapter: ad, Version: "test",
		AllowedClientIDs:   []string{"client-1"},
		Settings:           Settings{Version: 1, DefaultDeviceID: kitchen.ID},
		IdempotencyEnabled: true, IdempotencyTTL: time.Minute,
	}).Routes()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, execDeviceReq(id1, "porch_lights_on", garage.ID))
	if rec.Code != http.StatusOK || ad.calls != 1 || ad.lastAction.Device != "serial-2" {
		t.Fatalf("got %d %s calls=%d action=%+v", rec.Code, rec.Body, ad.calls, ad.lastAction)
	}
}

func TestUnknownEchoFailsClosed(t *testing.T) {
	ad := &fakeAdapter{devices: []EchoDevice{{ID: echoDeviceID("serial-1"), Serial: "serial-1"}}}
	rec := httptest.NewRecorder()
	newTestServer(t, ad).ServeHTTP(rec, execDeviceReq(id1, "porch_lights_on", strings.Repeat("0", 64)))
	if rec.Code != http.StatusNotFound || errCode(t, rec) != "unknown_device" || ad.calls != 0 {
		t.Fatalf("got %d %s calls=%d", rec.Code, rec.Body, ad.calls)
	}
}

func TestOfflineEchoFailsClosed(t *testing.T) {
	device := EchoDevice{ID: echoDeviceID("serial-1"), Name: "Kitchen Echo", Serial: "serial-1"}
	ad := &fakeAdapter{devices: []EchoDevice{device}}
	rec := httptest.NewRecorder()
	newTestServer(t, ad).ServeHTTP(rec, execDeviceReq(id1, "porch_lights_on", device.ID))
	if rec.Code != http.StatusConflict || errCode(t, rec) != "device_unavailable" || ad.calls != 0 {
		t.Fatalf("got %d %s calls=%d", rec.Code, rec.Body, ad.calls)
	}
}

func TestUnknownActionFailsClosed(t *testing.T) {
	ad := &fakeAdapter{}
	rec := httptest.NewRecorder()
	newTestServer(t, ad).ServeHTTP(rec, execReq(id1, "unlock_front_door"))
	if rec.Code != 404 || errCode(t, rec) != "unknown_action" || ad.calls != 0 {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestDisabledActionBlocked(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestServer(t, &fakeAdapter{}).ServeHTTP(rec, execReq(id1, "good_night"))
	if rec.Code != 403 || errCode(t, rec) != "action_blocked" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestProviderFailureIsNeverSuccess(t *testing.T) {
	for _, e := range []error{ErrProviderAuthRequired, ErrProviderTimeout, ErrProviderUnavailable, ErrActionFailed} {
		rec := httptest.NewRecorder()
		newTestServer(t, &fakeAdapter{err: e}).ServeHTTP(rec, execReq(id1, "porch_lights_on"))
		if rec.Code < 500 || strings.Contains(rec.Body.String(), `"accepted":true`) {
			t.Fatalf("%v: got %d %s", e, rec.Code, rec.Body)
		}
	}
}

func TestIdempotentReplayDoesNotReexecute(t *testing.T) {
	ad := &fakeAdapter{}
	h := newTestServer(t, ad)
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, execReq(id1, "porch_lights_on"))
		if rec.Code != 200 {
			t.Fatalf("call %d: %d", i, rec.Code)
		}
	}
	if ad.calls != 1 {
		t.Fatalf("adapter called %d times", ad.calls)
	}
}

func TestIdempotencyRejectsReusingRequestForDifferentEcho(t *testing.T) {
	first := EchoDevice{ID: echoDeviceID("serial-1"), Online: true, Serial: "serial-1"}
	second := EchoDevice{ID: echoDeviceID("serial-2"), Online: true, Serial: "serial-2"}
	ad := &fakeAdapter{devices: []EchoDevice{first, second}}
	h := newTestServer(t, ad)
	for i, device := range []EchoDevice{first, second} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, execDeviceReq(id1, "porch_lights_on", device.ID))
		if i == 0 && rec.Code != http.StatusOK {
			t.Fatalf("first request: %d %s", rec.Code, rec.Body)
		}
		if i == 1 && (rec.Code != http.StatusConflict || errCode(t, rec) != "invalid_request") {
			t.Fatalf("second request: %d %s", rec.Code, rec.Body)
		}
	}
	if ad.calls != 1 {
		t.Fatalf("adapter called %d times", ad.calls)
	}
}

func TestExecuteRecordsCloudflareClientIDInDiagnostics(t *testing.T) {
	ad := &fakeAdapter{}
	srv := NewServer(ServerConfig{
		Catalog: mustCatalog(t), Adapter: ad, Version: "test",
		AllowedClientIDs: []string{"client-1"},
	})
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, execReq(id1, "porch_lights_on"))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	events := srv.diagnostics.list()
	if len(events) == 0 || events[0].ClientID != "client-1" || events[0].ActionID != "porch_lights_on" || events[0].Call != "command" {
		t.Fatalf("events=%+v", events)
	}
}

func TestOrdinaryCommandRetriesWhenAmazonRateLimits(t *testing.T) {
	ad := &fakeAdapter{executeErrs: []error{ErrProviderRateLimited}}
	h := NewServer(ServerConfig{
		Catalog: mustCatalog(t), Adapter: ad, Version: "test",
		AllowedClientIDs: []string{"client-1"},
		UnlockReplyWait:  40 * time.Millisecond,
	}).Routes()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, execReq(id1, "porch_lights_on"))
	if rec.Code != http.StatusOK || ad.calls != 2 || !strings.Contains(rec.Body.String(), `"accepted":true`) {
		t.Fatalf("got %d %s calls=%d", rec.Code, rec.Body, ad.calls)
	}
}

func TestOrdinaryCommandFailsClosedWhenRateLimitPersists(t *testing.T) {
	ad := &fakeAdapter{executeErrs: []error{ErrProviderRateLimited, ErrProviderRateLimited, ErrProviderRateLimited}}
	h := NewServer(ServerConfig{
		Catalog: mustCatalog(t), Adapter: ad, Version: "test",
		AllowedClientIDs: []string{"client-1"},
		UnlockReplyWait:  40 * time.Millisecond,
	}).Routes()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, execReq(id1, "porch_lights_on"))
	if rec.Code != http.StatusBadGateway || ad.calls != 3 || strings.Contains(rec.Body.String(), `"accepted":true`) {
		t.Fatalf("got %d %s calls=%d", rec.Code, rec.Body, ad.calls)
	}
}

func TestSecondExecuteWaitsForTheFirstProviderCall(t *testing.T) {
	ad := &blockingAdapter{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	h := NewServer(ServerConfig{
		Catalog: mustCatalog(t), Adapter: ad, Version: "test",
		AllowedClientIDs:   []string{"client-1"},
		RateLimitEnabled:   true,
		RateLimitPerMinute: 30,
	}).Routes()

	firstDone := make(chan int, 1)
	go func() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, execReq(id1, "porch_lights_on"))
		firstDone <- rec.Code
	}()
	select {
	case <-ad.started:
	case <-time.After(2 * time.Second):
		t.Fatal("first command did not reach the provider")
	}

	secondDone := make(chan int, 1)
	go func() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, execReq("22222222-2222-4222-8222-222222222222", "porch_lights_on"))
		secondDone <- rec.Code
	}()
	select {
	case code := <-secondDone:
		t.Fatalf("second command finished while the first was still running: %d", code)
	case <-time.After(50 * time.Millisecond):
	}
	if ad.maxConcurrent() != 1 {
		t.Fatalf("provider calls overlapped: %d", ad.maxConcurrent())
	}
	close(ad.release)
	if code := <-firstDone; code != http.StatusOK {
		t.Fatalf("first command: %d", code)
	}
	if code := <-secondDone; code != http.StatusOK {
		t.Fatalf("second command: %d", code)
	}
	if ad.calls() != 2 || ad.maxConcurrent() != 1 {
		t.Fatalf("calls=%d maxConcurrent=%d", ad.calls(), ad.maxConcurrent())
	}
}

func TestRateLimit(t *testing.T) {
	h := newTestServer(t, &fakeAdapter{})
	ids := []string{"a", "b", "c", "d"}
	var last int
	for _, s := range ids {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, execReq(strings.Repeat(s, 8)+"-1111-4111-8111-111111111111", "porch_lights_on"))
		last = rec.Code
	}
	if last != 429 {
		t.Fatalf("want 429 on 4th call, got %d", last)
	}
}

func TestInvalidRequestRejected(t *testing.T) {
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/v1/actions/execute", strings.NewReader(`{"actionId":"porch_lights_on","extra":1}`))
	r.Header.Set("CF-Access-Client-Id", "client-1")
	newTestServer(t, &fakeAdapter{}).ServeHTTP(rec, r)
	if rec.Code != 400 {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestPlaceholderConfigRefused(t *testing.T) {
	bad := strings.Replace(testConfig, `"turn on porch lights"`, `"REPLACE_WITH_ALEXA_TARGET"`, 1)
	if _, err := ParseCatalog([]byte(bad)); err == nil {
		t.Fatal("expected placeholder target to be rejected")
	}
}

func TestDuplicateNormalizedActionPhrasesRefused(t *testing.T) {
	bad := strings.Replace(testConfig, `"phrases": [],`, `"phrases": ["  PORCH   LIGHTS ON "],`, 1)
	if _, err := ParseCatalog([]byte(bad)); err == nil {
		t.Fatal("expected duplicate normalized action phrase to be rejected")
	}
}

func TestBlankActionPhraseRefused(t *testing.T) {
	bad := strings.Replace(testConfig, `"phrases": ["porch lights on"]`, `"phrases": ["  "]`, 1)
	if _, err := ParseCatalog([]byte(bad)); err == nil {
		t.Fatal("expected blank action phrase to be rejected")
	}
}

func TestHighRiskLockRequiresSpokenConfirmation(t *testing.T) {
	raw := `{
	  "version": 1,
	  "actions": {
	    "front_door_lock": {"description": "Lock front door", "phrases": ["lock the front door"], "adapter": "alexa", "target": "lock the front door", "operation": "command", "risk": "high", "confirmationRequired": true, "enabled": true},
	    "front_door_unlock": {"description": "Unlock front door", "phrases": ["unlock the front door"], "adapter": "alexa", "target": "unlock the front door", "operation": "command", "risk": "high", "confirmationRequired": true, "enabled": false}
	  }
	}`
	cat, err := ParseCatalog([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	ad := &fakeAdapter{}
	srv := NewServer(ServerConfig{
		Catalog: cat, Adapter: ad, Version: "test",
		AllowedClientIDs:   []string{"client-1"},
		IdempotencyEnabled: true, IdempotencyTTL: time.Minute,
	})
	h := srv.Routes()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, execReq(id1, "front_door_lock"))
	if rec.Code != http.StatusConflict || errCode(t, rec) != "confirmation_required" || ad.calls != 0 {
		t.Fatalf("challenge: %d %s calls=%d", rec.Code, rec.Body, ad.calls)
	}
	var challenge struct {
		ConfirmationID string `json:"confirmationId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &challenge); err != nil || challenge.ConfirmationID == "" {
		t.Fatalf("missing confirmation id: %s", rec.Body)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, execReq("22222222-2222-4222-8222-222222222222", "front_door_unlock"))
	if rec.Code != http.StatusForbidden || errCode(t, rec) != "action_blocked" || ad.calls != 0 {
		t.Fatalf("disabled unlock: %d %s", rec.Code, rec.Body)
	}

	confirmBody := func(requestID string) string {
		return `{"requestId":"` + requestID + `","actionId":"front_door_lock","confirmationId":"` + challenge.ConfirmationID + `","source":"android-debug","clientTimestamp":"2026-12-10T23:00:00Z"}`
	}
	confirm := httptest.NewRequest(http.MethodPost, "/v1/actions/execute", strings.NewReader(confirmBody("33333333-3333-4333-8333-333333333333")))
	confirm.Header.Set("CF-Access-Client-Id", "client-1")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, confirm)
	if rec.Code != http.StatusOK || ad.calls != 1 || ad.lastAction.Target != "lock the front door" {
		t.Fatalf("confirmed lock: %d %s calls=%d", rec.Code, rec.Body, ad.calls)
	}

	reuse := httptest.NewRequest(http.MethodPost, "/v1/actions/execute", strings.NewReader(confirmBody("44444444-4444-4444-8444-444444444444")))
	reuse.Header.Set("CF-Access-Client-Id", "client-1")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, reuse)
	if ad.calls != 1 {
		t.Fatalf("confirmation was reused, calls=%d", ad.calls)
	}
}

func unlockTestServer(t *testing.T, ad *fakeAdapter, code string) http.Handler {
	t.Helper()
	raw := `{
	  "version": 1,
	  "actions": {
	    "front_door_unlock": {"description": "Unlock front door", "phrases": ["unlock the front door"], "adapter": "alexa", "target": "unlock the front door", "operation": "command", "risk": "high", "confirmationRequired": true, "enabled": true},
	    "front_door_lock": {"description": "Lock front door", "phrases": ["lock the front door"], "adapter": "alexa", "target": "lock the front door", "operation": "command", "risk": "high", "confirmationRequired": true, "enabled": true}
	  }
	}`
	cat, err := ParseCatalog([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(ad.devices) == 0 {
		ad.devices = []EchoDevice{{
			ID: echoDeviceID("serial-1"), Name: "Garage Echo", Serial: "serial-1", Online: true,
		}}
	}
	return NewServer(ServerConfig{
		Catalog: cat, Adapter: ad, Version: "test",
		Settings:           Settings{Version: 1, UnlockVoiceCode: code},
		AllowedClientIDs:   []string{"client-1"},
		IdempotencyEnabled: true, IdempotencyTTL: time.Minute,
		UnlockReplyWait: 40 * time.Millisecond,
	}).Routes()
}

func confirmUnlock(t *testing.T, h http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	deviceID := echoDeviceID("serial-1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, execDeviceReq(id1, "front_door_unlock", deviceID))
	if rec.Code != http.StatusConflict || errCode(t, rec) != "confirmation_required" {
		t.Fatalf("challenge: %d %s", rec.Code, rec.Body)
	}
	var challenge struct {
		ConfirmationID string `json:"confirmationId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &challenge); err != nil || challenge.ConfirmationID == "" {
		t.Fatalf("missing confirmation id: %s", rec.Body)
	}
	body := `{"requestId":"22222222-2222-4222-8222-222222222222","actionId":"front_door_unlock","deviceId":"` + deviceID + `","confirmationId":"` + challenge.ConfirmationID + `","source":"android-debug","clientTimestamp":"2026-12-10T23:00:00Z"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/actions/execute", strings.NewReader(body))
	req.Header.Set("CF-Access-Client-Id", "client-1")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func confirmAction(t *testing.T, h http.Handler, actionID string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, execReq(id1, actionID))
	if rec.Code != http.StatusConflict || errCode(t, rec) != "confirmation_required" {
		t.Fatalf("challenge: %d %s", rec.Code, rec.Body)
	}
	var challenge struct {
		ConfirmationID string `json:"confirmationId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &challenge); err != nil || challenge.ConfirmationID == "" {
		t.Fatalf("missing confirmation id: %s", rec.Body)
	}
	body := `{"requestId":"22222222-2222-4222-8222-222222222222","actionId":"` + actionID + `","confirmationId":"` + challenge.ConfirmationID + `","source":"android-debug","clientTimestamp":"2026-12-10T23:00:00Z"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/actions/execute", strings.NewReader(body))
	req.Header.Set("CF-Access-Client-Id", "client-1")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestUnlockRequiresSavedVoiceCode(t *testing.T) {
	ad := &fakeAdapter{}
	rec := confirmUnlock(t, unlockTestServer(t, ad, ""))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Save the Alexa unlock voice code in admin.") ||
		ad.askCalls != 0 || ad.calls != 0 || strings.Contains(rec.Body.String(), `"accepted":true`) {
		t.Fatalf("got %d %s asks=%d calls=%d", rec.Code, rec.Body, ad.askCalls, ad.calls)
	}
}

const testUnlockCommand = "unlock the front door one three five seven"

func unlockLeaked(body string) bool {
	return strings.Contains(body, "1357") || strings.Contains(body, "one three five seven")
}

func TestUnlockSendsPhraseAndSpokenCodeTogether(t *testing.T) {
	ad := &fakeAdapter{prompt: "Unlocking hang on."}
	rec := confirmUnlock(t, unlockTestServer(t, ad, "1357"))
	if rec.Code != http.StatusOK || ad.askCalls != 0 || len(ad.commands) != 1 || ad.commands[0] != testUnlockCommand {
		t.Fatalf("got %d %s asks=%d commands=%v", rec.Code, rec.Body, ad.askCalls, ad.commands)
	}
	if unlockLeaked(rec.Body.String()) {
		t.Fatalf("voice code leaked to client: %s", rec.Body)
	}
}

func TestUnlockRetriesCombinedCommandOnlyWhenAmazonRateLimits(t *testing.T) {
	ad := &fakeAdapter{
		prompt:     "Unlocking hang on.",
		phraseErrs: []error{ErrProviderRateLimited},
	}
	rec := confirmUnlock(t, unlockTestServer(t, ad, "1357"))
	if rec.Code != http.StatusOK || len(ad.commands) != 2 ||
		ad.commands[0] != testUnlockCommand || ad.commands[1] != testUnlockCommand {
		t.Fatalf("got %d %s commands=%v", rec.Code, rec.Body, ad.commands)
	}
	if unlockLeaked(rec.Body.String()) {
		t.Fatalf("voice code leaked to client: %s", rec.Body)
	}
}

func TestUnlockDoesNotRetryPhraseAfterValidationFailure(t *testing.T) {
	ad := &fakeAdapter{phraseErrs: []error{ErrProviderUnavailable}}
	rec := confirmUnlock(t, unlockTestServer(t, ad, "1357"))
	if rec.Code != http.StatusBadGateway || len(ad.commands) != 1 || ad.commands[0] != testUnlockCommand ||
		strings.Contains(rec.Body.String(), `"accepted":true`) || unlockLeaked(rec.Body.String()) {
		t.Fatalf("got %d %s commands=%v", rec.Code, rec.Body, ad.commands)
	}
}

func TestUnlockFailsClosedWhenPhraseStaysRateLimited(t *testing.T) {
	ad := &fakeAdapter{
		phraseErrs: []error{ErrProviderRateLimited, ErrProviderRateLimited, ErrProviderRateLimited},
	}
	rec := confirmUnlock(t, unlockTestServer(t, ad, "1357"))
	if rec.Code != http.StatusBadGateway || len(ad.commands) != 3 ||
		ad.commands[0] != testUnlockCommand || ad.commands[2] != testUnlockCommand ||
		strings.Contains(rec.Body.String(), `"accepted":true`) || unlockLeaked(rec.Body.String()) {
		t.Fatalf("got %d %s commands=%v", rec.Code, rec.Body, ad.commands)
	}
}

func TestUnlockFailsClosedWhenAlexaStillAsksForVoiceCode(t *testing.T) {
	ad := &fakeAdapter{prompt: "What's your voice code?"}
	rec := confirmUnlock(t, unlockTestServer(t, ad, "1357"))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "Alexa still asked for the voice code.") ||
		strings.Contains(rec.Body.String(), `"accepted":true`) || unlockLeaked(rec.Body.String()) ||
		len(ad.commands) != 1 || ad.commands[0] != testUnlockCommand {
		t.Fatalf("got %d %s commands=%v", rec.Code, rec.Body, ad.commands)
	}
}

func TestUnlockFailsClosedWhenLockIsNotResponding(t *testing.T) {
	ad := &fakeAdapter{prompt: "Unlocking hang on.", afterCode: "Sorry, front door level lock matter is not responding."}
	rec := confirmUnlock(t, unlockTestServer(t, ad, "1357"))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "The lock is not responding.") ||
		strings.Contains(rec.Body.String(), `"accepted":true`) || unlockLeaked(rec.Body.String()) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestUnlockDoesNotSucceedWhenHistoryStaysRateLimited(t *testing.T) {
	ad := &fakeAdapter{
		prompt:     "Unlocking hang on.",
		historyErr: ErrProviderRateLimited,
	}
	rec := confirmUnlock(t, unlockTestServer(t, ad, "1357"))
	if rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), `"accepted":true`) ||
		len(ad.commands) != 1 || ad.commands[0] != testUnlockCommand || unlockLeaked(rec.Body.String()) {
		t.Fatalf("got %d %s commands=%v", rec.Code, rec.Body, ad.commands)
	}
}

func TestUnlockRetriesHistoryAfterRateLimitThenSucceeds(t *testing.T) {
	ad := &fakeAdapter{
		prompt:      "Unlocking hang on.",
		historyErrs: []error{ErrProviderRateLimited},
	}
	rec := confirmUnlock(t, unlockTestServer(t, ad, "1357"))
	if rec.Code != http.StatusOK || len(ad.commands) != 1 || ad.commands[0] != testUnlockCommand {
		t.Fatalf("got %d %s commands=%v", rec.Code, rec.Body, ad.commands)
	}
	if unlockLeaked(rec.Body.String()) {
		t.Fatalf("voice code leaked to client: %s", rec.Body)
	}
}

func TestUnlockFailsClosedWhenAlexaReplyIsMissing(t *testing.T) {
	ad := &fakeAdapter{}
	rec := confirmUnlock(t, unlockTestServer(t, ad, "1357"))
	if rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), `"accepted":true`) ||
		len(ad.commands) != 1 || ad.commands[0] != testUnlockCommand || unlockLeaked(rec.Body.String()) {
		t.Fatalf("got %d %s commands=%v", rec.Code, rec.Body, ad.commands)
	}
}

func TestLockStillUsesCommandWithoutVoiceCode(t *testing.T) {
	ad := &fakeAdapter{}
	rec := confirmAction(t, unlockTestServer(t, ad, "1357"), "front_door_lock")
	if rec.Code != http.StatusOK || ad.calls != 1 || ad.askCalls != 0 || ad.lastAction.Target != "lock the front door" {
		t.Fatalf("got %d %s calls=%d asks=%d", rec.Code, rec.Body, ad.calls, ad.askCalls)
	}
}

func TestClientEndpointsDoNotReturnUnlockVoiceCode(t *testing.T) {
	cat, err := ParseCatalog([]byte(testConfig))
	if err != nil {
		t.Fatal(err)
	}
	h := NewServer(ServerConfig{
		Catalog: cat, Adapter: &fakeAdapter{}, Version: "test",
		Settings:         Settings{Version: 1, UnlockVoiceCode: "1357"},
		AllowedClientIDs: []string{"client-1"},
	}).Routes()
	for _, path := range []string{"/v1/actions", "/v1/devices", "/v1/health"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if path != "/v1/health" {
			req.Header.Set("CF-Access-Client-Id", "client-1")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "1357") || strings.Contains(rec.Body.String(), "unlockVoiceCode") {
			t.Fatalf("%s leaked settings: %d %s", path, rec.Code, rec.Body)
		}
	}
}

func TestHighRiskCatalogRules(t *testing.T) {
	cases := []string{
		`{"version":1,"actions":{"front_door_unlock":{"description":"Unlock","phrases":["unlock the front door"],"adapter":"alexa","target":"unlock the front door","operation":"command","risk":"high","confirmationRequired":false,"enabled":true}}}`,
		`{"version":1,"actions":{"porch_lights_on":{"description":"On","phrases":["porch lights on"],"adapter":"alexa","target":"unlock the porch","operation":"command","risk":"low","confirmationRequired":false,"enabled":true}}}`,
		`{"version":1,"actions":{"front_door_on":{"description":"Open","phrases":["open the front door"],"adapter":"alexa","target":"open the front door","operation":"command","risk":"high","confirmationRequired":true,"enabled":true}}}`,
	}
	for _, raw := range cases {
		if _, err := ParseCatalog([]byte(raw)); err == nil {
			t.Fatalf("expected rejection for %s", raw)
		}
	}
}

func TestActionCatalogRejectsTrailingJSON(t *testing.T) {
	if _, err := ParseCatalog(append([]byte(testConfig), []byte(` {}`)...)); err == nil {
		t.Fatal("expected trailing JSON document to be rejected")
	}
}

func TestAlexaproxyAdapterMapsResponses(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   error
	}{
		{200, `{"ok":true}`, nil},
		{200, `{"ok":false}`, ErrActionFailed},
		{401, `{"ok":false,"login_required":true}`, ErrProviderAuthRequired},
		{401, `{"ok":false,"error":"api_key_required"}`, ErrProviderUnavailable},
		{403, `{"ok":false}`, ErrProviderUnavailable},
		{502, `{}`, ErrProviderUnavailable},
	}

	for _, c := range cases {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/command" || r.Method != "POST" {
				t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			}
			if r.Header.Get("Authorization") != "Bearer test-key" {
				t.Errorf("missing API key header")
			}
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		}))
		err := NewAlexaproxyAdapter(ts.URL, "test-key", 2*time.Second).Execute(context.Background(), Action{Operation: "command", Target: "turn on porch lights"})
		ts.Close()
		if err != c.want {
			t.Fatalf("status %d: got %v want %v", c.status, err, c.want)
		}
	}
}

func TestAlexaproxyAdapterListsEchoDevicesWithoutExposingSerial(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/devices" || r.Method != http.MethodGet {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("missing API key header")
		}
		_, _ = w.Write([]byte(`[{"name":"Kitchen Echo","serial":"serial-1","family":"ECHO","type":"ECHO_DOT","online":true}]`))
	}))
	defer ts.Close()

	devices, err := NewAlexaproxyAdapter(ts.URL, "test-key", 2*time.Second).Devices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].Name != "Kitchen Echo" || devices[0].ID != echoDeviceID("serial-1") ||
		devices[0].Serial != "serial-1" || !devices[0].Online {
		t.Fatalf("unexpected devices: %+v", devices)
	}

	encoded, err := json.Marshal(devices[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "serial-1") {
		t.Fatalf("serial leaked in public JSON: %s", encoded)
	}
}

func TestAlexaproxyAdapterAskReturnsReplyWithoutEchoingQuestion(t *testing.T) {
	var gotPath, gotAuth, gotBody string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		raw, _ := ioReadAll(r)
		gotBody = string(raw)
		_, _ = w.Write([]byte(`{"ok":true,"device":"Kitchen","question":"1357","response":"What's your voice code?"}`))
	}))
	defer ts.Close()

	reply, err := NewAlexaproxyAdapter(ts.URL, "test-key", 2*time.Second).Ask(context.Background(), Action{ID: "front_door_unlock", Device: "serial-1"}, "1357")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/ask" || gotAuth != "Bearer test-key" || reply != "What's your voice code?" {
		t.Fatalf("path=%s auth=%s reply=%q", gotPath, gotAuth, reply)
	}
	if !strings.Contains(gotBody, `"text":"1357"`) || !strings.Contains(gotBody, `"device":"serial-1"`) || !strings.Contains(gotBody, `"timeout":15`) {
		t.Fatalf("ask body: %s", gotBody)
	}
}

func TestAlexaproxyAdapterHistoryReportsAmazonRateLimitAndLogs502(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"ok":false,"error":"history API error 429: Rate exceeded 1357"}`))
	}))
	defer ts.Close()

	adapter := NewAlexaproxyAdapter(ts.URL, "test-key", 2*time.Second).(*alexaproxyAdapter)
	diag := newProviderDiagnostics(8, time.Now)
	adapter.setDiagnostics(diag)
	_, err := adapter.History(withDiagnosticAction(context.Background(), "front_door_unlock"))
	if !errors.Is(err, ErrProviderRateLimited) {
		t.Fatalf("err=%v", err)
	}
	logged := logs.String()
	if strings.Contains(logged, "1357") {
		t.Fatalf("secret leaked to logs: %s", logged)
	}
	if !strings.Contains(logged, "alexaproxy history") || !strings.Contains(logged, "status=502") ||
		!strings.Contains(logged, "history API error 429") || !strings.Contains(logged, "[redacted]") {
		t.Fatalf("missing redacted history 502 log: %s", logged)
	}
	events := diag.list()
	if len(events) != 1 || events[0].Call != "history" || events[0].Status != 502 ||
		events[0].ActionID != "front_door_unlock" || events[0].Outcome != "provider_rate_limited" ||
		strings.Contains(events[0].ProviderError, "1357") {
		t.Fatalf("events=%+v", events)
	}
}

func TestAlexaproxyAdapterHistoryReturnsReplyWithoutUtterance(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/history" || r.Method != http.MethodGet || r.URL.Query().Get("limit") != "20" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.String())
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("missing API key header")
		}
		_, _ = w.Write([]byte(`[{"recordKey":"customer#1#ECHO#serial-1","timestamp":1700000000000,"device":"serial-1","customerUtterance":"unlock front door","alexaResponse":"What's your voice code?"}]`))
	}))
	defer ts.Close()

	records, err := NewAlexaproxyAdapter(ts.URL, "test-key", 2*time.Second).History(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].DeviceSerial != "serial-1" || records[0].Response != "What's your voice code?" {
		t.Fatalf("records=%+v", records)
	}
}

func TestRedactProviderErrorHidesDigitRuns(t *testing.T) {
	got := redactProviderError("API error 400: rejected 1357")
	if got != "API error 400: rejected [redacted]" || strings.Contains(got, "1357") {
		t.Fatalf("redacted=%q", got)
	}
	got = redactProviderError("API error 400: unlock the front door one three five seven")
	if strings.Contains(got, "one three five seven") || !strings.Contains(got, "[redacted]") {
		t.Fatalf("digit words leaked: %q", got)
	}
}

func TestAlexaproxyAdapterCommandReportsAmazonRateLimit(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"ok":false,"error":"API error 429: Rate exceeded: Too many requests."}`))
	}))
	defer ts.Close()

	err := NewAlexaproxyAdapter(ts.URL, "test-key", 2*time.Second).Command(context.Background(), Action{ID: "front_door_unlock", Device: "serial-1"}, "1357")
	if !errors.Is(err, ErrProviderRateLimited) {
		t.Fatalf("err=%v", err)
	}
}

func TestAlexaproxyAdapterCommandLogsRedactedProviderError(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"ok":false,"error":"API error 400: rejected 1357"}`))
	}))
	defer ts.Close()

	err := NewAlexaproxyAdapter(ts.URL, "test-key", 2*time.Second).Command(context.Background(), Action{ID: "front_door_unlock", Device: "serial-1"}, "1357")
	if !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("err=%v", err)
	}
	logged := logs.String()
	if strings.Contains(logged, "1357") || strings.Contains(logged, "serial-1") {
		t.Fatalf("secret leaked to logs: %s", logged)
	}
	if !strings.Contains(logged, "providerError") || !strings.Contains(logged, "API error 400") || !strings.Contains(logged, "[redacted]") || !strings.Contains(logged, "status=502") {
		t.Fatalf("missing redacted provider error: %s", logged)
	}
}

func TestAlexaproxyAdapterCommandDoesNotRequireAsk(t *testing.T) {
	var gotPath, gotBody string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		raw, _ := ioReadAll(r)
		gotBody = string(raw)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer ts.Close()

	err := NewAlexaproxyAdapter(ts.URL, "test-key", 2*time.Second).Command(context.Background(), Action{ID: "front_door_unlock", Device: "serial-1"}, "unlock front door")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/command" || !strings.Contains(gotBody, `"text":"unlock front door"`) || !strings.Contains(gotBody, `"device":"serial-1"`) {
		t.Fatalf("path=%s body=%s", gotPath, gotBody)
	}
}

func ioReadAll(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(r.Body)
}

func mustCatalog(t *testing.T) *Catalog {
	t.Helper()
	cat, err := ParseCatalog([]byte(testConfig))
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

type blockingAdapter struct {
	mu         sync.Mutex
	started    chan struct{}
	release    chan struct{}
	inFlight   int
	maxSeen    int
	executeN   int
	startOnce  sync.Once
}

func (b *blockingAdapter) Execute(ctx context.Context, a Action) error {
	b.mu.Lock()
	b.inFlight++
	if b.inFlight > b.maxSeen {
		b.maxSeen = b.inFlight
	}
	b.executeN++
	b.mu.Unlock()
	b.startOnce.Do(func() { close(b.started) })
	select {
	case <-b.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	b.mu.Lock()
	b.inFlight--
	b.mu.Unlock()
	return nil
}

func (b *blockingAdapter) Ask(ctx context.Context, a Action, text string) (string, error) {
	return "OK", nil
}
func (b *blockingAdapter) Command(ctx context.Context, a Action, text string) error { return nil }
func (b *blockingAdapter) History(ctx context.Context) ([]AlexaHistoryRecord, error) {
	return nil, nil
}
func (b *blockingAdapter) Devices(ctx context.Context) ([]EchoDevice, error) { return nil, nil }
func (b *blockingAdapter) Health(ctx context.Context) ProviderHealth         { return ProviderOK }

func (b *blockingAdapter) maxConcurrent() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.maxSeen
}

func (b *blockingAdapter) calls() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.executeN
}

func TestAlexaproxyAdapterDevicesReportsAmazonRateLimit(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"ok":false,"error":"API error 429: Rate exceeded: Too many requests."}`))
	}))
	defer ts.Close()

	_, err := NewAlexaproxyAdapter(ts.URL, "test-key", 2*time.Second).Devices(context.Background())
	if !errors.Is(err, ErrProviderRateLimited) {
		t.Fatalf("err=%v", err)
	}
}
