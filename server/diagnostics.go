package main

import (
	"context"
	"strings"
	"sync"
	"time"
)

const providerDiagnosticLimit = 40

type diagnosticActionKey struct{}
type diagnosticClientKey struct{}

// providerDiagnostic is one recent provider call. It never includes command
// text, Alexa replies, utterances, Echo serials, tokens, or the unlock voice code.
// ClientID is the Cloudflare Access service-token client id, which is an
// identifier rather than a secret.
type providerDiagnostic struct {
	At            string `json:"at"`
	ActionID      string `json:"actionId,omitempty"`
	ClientID      string `json:"clientId,omitempty"`
	Call          string `json:"call"`
	Status        int    `json:"status,omitempty"`
	Outcome       string `json:"outcome"`
	ProviderError string `json:"providerError,omitempty"`
}

type providerDiagnostics struct {
	mu     sync.Mutex
	events []providerDiagnostic
	limit  int
	now    func() time.Time
	path   string
}

type diagnosticSink interface {
	setDiagnostics(*providerDiagnostics)
}

func newProviderDiagnostics(limit int, now func() time.Time) *providerDiagnostics {
	if limit <= 0 {
		limit = providerDiagnosticLimit
	}
	if now == nil {
		now = time.Now
	}
	return &providerDiagnostics{limit: limit, now: now}
}

func withDiagnosticAction(ctx context.Context, actionID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, diagnosticActionKey{}, actionID)
}

func diagnosticAction(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	actionID, _ := ctx.Value(diagnosticActionKey{}).(string)
	return actionID
}

func withDiagnosticClient(ctx context.Context, clientID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, diagnosticClientKey{}, strings.TrimSpace(clientID))
}

func diagnosticClient(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	clientID, _ := ctx.Value(diagnosticClientKey{}).(string)
	return clientID
}

func (d *providerDiagnostics) add(event providerDiagnostic) {
	if d == nil {
		return
	}
	if event.At == "" {
		event.At = d.now().UTC().Format(time.RFC3339)
	}
	event.ProviderError = redactProviderError(event.ProviderError)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.events = append(d.events, event)
	if len(d.events) > d.limit {
		d.events = append([]providerDiagnostic(nil), d.events[len(d.events)-d.limit:]...)
	}
	d.persistLocked()
}

func (d *providerDiagnostics) list() []providerDiagnostic {
	if d == nil {
		return []providerDiagnostic{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]providerDiagnostic, len(d.events))
	for i := range d.events {
		out[i] = d.events[len(d.events)-1-i]
	}
	return out
}

func (p *alexaproxyAdapter) setDiagnostics(diag *providerDiagnostics) {
	p.diag = diag
}

func (p *alexaproxyAdapter) recordDiagnostic(ctx context.Context, actionID, call string, status int, err error, detail string) {
	if p == nil || p.diag == nil {
		return
	}
	if actionID == "" {
		actionID = diagnosticAction(ctx)
	}
	p.diag.add(providerDiagnostic{
		ActionID:      actionID,
		ClientID:      diagnosticClient(ctx),
		Call:          call,
		Status:        status,
		Outcome:       outcome(err),
		ProviderError: detail,
	})
}
