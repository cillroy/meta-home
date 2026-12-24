package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSettingsMissingFileIsEmpty(t *testing.T) {
	settings, err := LoadSettings(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil || settings.Version != 1 || settings.DefaultDeviceID != "" || settings.AutoUpdate {
		t.Fatalf("got %+v %v", settings, err)
	}
}

func TestParseSettingsAcceptsAutoUpdate(t *testing.T) {
	settings, err := ParseSettings([]byte(`{"version":1,"autoUpdate":true}`))
	if err != nil || !settings.AutoUpdate {
		t.Fatalf("got %+v %v", settings, err)
	}
	settings, err = ParseSettings([]byte(`{"version":1}`))
	if err != nil || settings.AutoUpdate {
		t.Fatalf("missing autoUpdate should stay off: %+v %v", settings, err)
	}
}

func TestParseSettingsRejectsUnknownFieldsAndBadIDs(t *testing.T) {
	if _, err := ParseSettings([]byte(`{"version":1,"defaultDeviceId":"short"}`)); err == nil {
		t.Fatal("expected short Echo id to fail")
	}
	if _, err := ParseSettings([]byte(`{"version":1,"extra":true}`)); err == nil {
		t.Fatal("expected unknown field to fail")
	}
	id := strings.Repeat("a", 64)
	settings, err := ParseSettings([]byte(`{"version":1,"defaultDeviceId":"` + id + `"}`))
	if err != nil || settings.DefaultDeviceID != id {
		t.Fatalf("got %+v %v", settings, err)
	}
}

func TestParseSettingsAcceptsFourDigitUnlockVoiceCode(t *testing.T) {
	settings, err := ParseSettings([]byte(`{"version":1,"unlockVoiceCode":"1357"}`))
	if err != nil || settings.UnlockVoiceCode != "1357" || !settings.unlockVoiceCodeSet() {
		t.Fatalf("got %+v %v", settings, err)
	}
	if _, err := ParseSettings([]byte(`{"version":1,"unlockVoiceCode":"12"}`)); err == nil {
		t.Fatal("expected short unlock voice code to fail")
	}
	if _, err := ParseSettings([]byte(`{"version":1,"unlockVoiceCode":"12ab"}`)); err == nil {
		t.Fatal("expected non-digit unlock voice code to fail")
	}
	if !asksForVoiceCode("What's your voice code for Front Door?") || asksForVoiceCode("Unlocking the front door.") {
		t.Fatal("voice-code reply detection failed")
	}
	words, ok := spokenUnlockVoiceCode("1057")
	if !ok || words != "one zero five seven" {
		t.Fatalf("spoken code = %q ok=%v", words, ok)
	}
	text, ok := unlockCommandText("unlock the front door", "1057")
	if !ok || text != "unlock the front door one zero five seven" {
		t.Fatalf("unlock command = %q ok=%v", text, ok)
	}
	if !unlockReplyStarted("Unlocking hang on.") || !unlockReplyFailed("Sorry, front door level lock matter is not responding.") {
		t.Fatal("unlock reply classification failed")
	}
}

func TestLoadSettingsReadsSavedDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	id := strings.Repeat("b", 64)
	if err := os.WriteFile(path, []byte(`{"version":1,"defaultDeviceId":"`+id+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	settings, err := LoadSettings(path)
	if err != nil || settings.DefaultDeviceID != id {
		t.Fatalf("got %+v %v", settings, err)
	}
}
