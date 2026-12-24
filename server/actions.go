package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
)

var actionIDPattern = regexp.MustCompile(`^[a-z0-9_]+$`)

// Operations the server knows how to map to alexaproxy. Anything else is rejected
// at startup so a typo can never turn into free-form provider text.
var allowedOperations = map[string]bool{
	"command": true, // alexaproxy POST /command (fixed text, as if spoken)
}

// Action is one allow-listed entry from config/actions.json.
// The mapping (operation/target/device) is server-side only and never sent to clients.
type Action struct {
	ID                   string   `json:"-"`
	Description          string   `json:"description"`
	Phrases              []string `json:"phrases"`
	Adapter              string   `json:"adapter"`
	Target               string   `json:"target"`
	Device               string   `json:"device,omitempty"`
	Operation            string   `json:"operation"`
	Risk                 string   `json:"risk"`
	ConfirmationRequired bool     `json:"confirmationRequired"`
	Enabled              bool     `json:"enabled"`
}

type Catalog struct {
	Version int
	Actions map[string]Action
}

type catalogFile struct {
	Version int               `json:"version"`
	Actions map[string]Action `json:"actions"`
}

// LoadCatalog reads and validates the allow-list. Invalid config fails closed.
func LoadCatalog(path string) (*Catalog, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseCatalog(raw)
}

func ParseCatalog(raw []byte) (*Catalog, error) {
	var f catalogFile
	dec := json.NewDecoder(bytesReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("parse action config: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse action config: expected one JSON document")
	}
	if f.Version != 1 {
		return nil, fmt.Errorf("unsupported action config version %d", f.Version)
	}
	c := &Catalog{Version: f.Version, Actions: map[string]Action{}}
	phraseOwners := map[string]string{}
	for id, a := range f.Actions {
		if !actionIDPattern.MatchString(id) {
			return nil, fmt.Errorf("action %q: id must match ^[a-z0-9_]+$", id)
		}
		if a.Risk != "low" && a.Risk != "high" {
			return nil, fmt.Errorf("action %q: risk must be low or high", id)
		}
		if a.Risk == "high" && !a.ConfirmationRequired {
			return nil, fmt.Errorf("action %q: lock, unlock, open, and close require confirmation", id)
		}
		if a.Risk == "low" && a.ConfirmationRequired {
			return nil, fmt.Errorf("action %q: confirmation is only for lock, unlock, open, and close", id)
		}
		for _, phrase := range a.Phrases {
			normalized := normalizePhrase(phrase)
			if normalized == "" {
				return nil, fmt.Errorf("action %q: phrase must not be blank", id)
			}
			if owner, ok := phraseOwners[normalized]; ok {
				return nil, fmt.Errorf("action %q: phrase %q is already assigned to action %q", id, phrase, owner)
			}
			phraseOwners[normalized] = id
		}
		a.ID = id
		if !a.Enabled {
			c.Actions[id] = a // kept so it reports action_blocked rather than unknown_action
			continue
		}
		if a.Adapter != "alexa" {
			return nil, fmt.Errorf("action %q: unsupported adapter %q", id, a.Adapter)
		}
		if !allowedOperations[a.Operation] {
			return nil, fmt.Errorf("action %q: unsupported operation %q", id, a.Operation)
		}
		if a.Target == "" || containsPlaceholder(a.Target) {
			return nil, fmt.Errorf("action %q: target is empty or still a placeholder", id)
		}
		verb := physicalVerb(a.Target)
		if a.Risk == "high" {
			if !a.ConfirmationRequired {
				return nil, fmt.Errorf("action %q: lock, unlock, open, and close require confirmation", id)
			}
			if verb == "" || !strings.HasSuffix(id, "_"+verb) {
				return nil, fmt.Errorf("action %q: a high-risk action must lock, unlock, open, or close one named device", id)
			}
		} else if a.Risk != "low" {
			return nil, fmt.Errorf("action %q: risk must be low or high", id)
		} else if a.ConfirmationRequired || verb != "" {
			return nil, fmt.Errorf("action %q: lock, unlock, open, and close must be high-risk actions", id)
		}
		c.Actions[id] = a
	}
	return c, nil
}

func normalizePhrase(phrase string) string {
	return strings.Join(strings.Fields(strings.ToLower(phrase)), " ")
}

// Enabled returns enabled actions sorted by id for GET /v1/actions.
func (c *Catalog) Enabled() []Action {
	var out []Action
	for _, a := range c.Actions {
		if a.Enabled {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func containsPlaceholder(s string) bool {
	return len(s) >= 8 && s[:8] == "REPLACE_"
}

func physicalVerb(target string) string {
	fields := strings.Fields(strings.ToLower(target))
	if len(fields) < 2 {
		return ""
	}
	switch fields[0] {
	case "lock", "unlock", "open", "close":
		return fields[0]
	default:
		return ""
	}
}
