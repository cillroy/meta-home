package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

var unlockVoiceCodePattern = regexp.MustCompile(`^[0-9]{4}$`)

// Settings is host-persisted household configuration outside the action catalog.
// The default Echo ID is the same opaque ID returned by GET /v1/devices.
// UnlockVoiceCode is the Alexa lock voice code. It stays on the server and is
// never returned to Android or to the admin page.
type Settings struct {
	Version         int    `json:"version"`
	DefaultDeviceID string `json:"defaultDeviceId,omitempty"`
	UnlockVoiceCode string `json:"unlockVoiceCode,omitempty"`
	AutoUpdate      bool   `json:"autoUpdate"`
}

func emptySettings() Settings {
	return Settings{Version: 1}
}

func (s Settings) unlockVoiceCodeSet() bool {
	return unlockVoiceCodePattern.MatchString(s.UnlockVoiceCode)
}

// LoadSettings reads household settings. A missing file is an empty default.
func LoadSettings(path string) (Settings, error) {
	if strings.TrimSpace(path) == "" {
		return emptySettings(), nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return emptySettings(), nil
	}
	if err != nil {
		return Settings{}, err
	}
	return ParseSettings(raw)
}

func ParseSettings(raw []byte) (Settings, error) {
	var settings Settings
	dec := json.NewDecoder(bytesReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&settings); err != nil {
		return Settings{}, fmt.Errorf("parse settings: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return Settings{}, fmt.Errorf("parse settings: expected one JSON document")
	}
	if settings.Version != 1 {
		return Settings{}, fmt.Errorf("unsupported settings version %d", settings.Version)
	}
	settings.DefaultDeviceID = strings.TrimSpace(settings.DefaultDeviceID)
	if settings.DefaultDeviceID != "" && !echoDeviceIDPattern.MatchString(settings.DefaultDeviceID) {
		return Settings{}, fmt.Errorf("defaultDeviceId must be a 64-character Echo id")
	}
	settings.UnlockVoiceCode = strings.TrimSpace(settings.UnlockVoiceCode)
	if settings.UnlockVoiceCode != "" && !unlockVoiceCodePattern.MatchString(settings.UnlockVoiceCode) {
		return Settings{}, fmt.Errorf("unlockVoiceCode must be four digits")
	}
	return settings, nil
}

func encodeSettings(settings Settings) ([]byte, error) {
	settings.Version = 1
	raw, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func asksForVoiceCode(reply string) bool {
	return strings.Contains(strings.ToLower(reply), "voice code")
}

func unlockReplyStarted(reply string) bool {
	lower := strings.ToLower(reply)
	return strings.Contains(lower, "unlocking") || strings.Contains(lower, "unlocked")
}

func unlockReplyFailed(reply string) bool {
	lower := strings.ToLower(reply)
	return strings.Contains(lower, "not responding") || strings.Contains(lower, "unable to unlock")
}

var unlockDigitWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}

// spokenUnlockVoiceCode turns the stored four-digit code into the digit-word
// form Amazon accepted with the unlock phrase. The returned text is never logged.
func spokenUnlockVoiceCode(code string) (string, bool) {
	if !unlockVoiceCodePattern.MatchString(code) {
		return "", false
	}
	words := make([]string, 0, 4)
	for _, digit := range code {
		words = append(words, unlockDigitWords[digit-'0'])
	}
	return strings.Join(words, " "), true
}

func unlockCommandText(target, code string) (string, bool) {
	words, ok := spokenUnlockVoiceCode(code)
	if !ok {
		return "", false
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return "", false
	}
	return target + " " + words, true
}
