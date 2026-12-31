package limits

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jmeiracorbal/claudio/internal/credentials"
)

func TestWindowsPrefersLimits(t *testing.T) {
	var u usageResponse
	mustUnmarshal(t, `{
		"five_hour": {"utilization": 4.0, "resets_at": "2026-10-09T16:10:00.142682+00:00"},
		"limits": [
			{"kind": "session", "group": "session", "percent": 4, "severity": "normal", "resets_at": "2026-10-09T16:10:00.142682+00:00"},
			{"kind": "weekly_all", "group": "weekly", "percent": 19, "severity": "warning", "resets_at": "2026-10-10T18:00:00+00:00", "is_active": true}
		]
	}`, &u)

	ws := u.windows()
	if len(ws) != 2 {
		t.Fatalf("got %d windows, want 2", len(ws))
	}
	w := Report{Windows: ws}.Window("weekly")
	if w == nil || w.Percent != 19 || w.Severity != "warning" || !w.Active || w.ResetsAt.IsZero() {
		t.Fatalf("weekly window = %+v", w)
	}
}

func TestWindowsFallsBackToFixedFields(t *testing.T) {
	var u usageResponse
	mustUnmarshal(t, `{
		"five_hour": {"utilization": 4.6, "resets_at": "2026-10-09T16:10:00.142682+00:00"},
		"seven_day": {"utilization": 19.0, "resets_at": "2026-10-10T18:00:00+00:00"}
	}`, &u)

	r := Report{Windows: u.windows()}
	if w := r.Window("session"); w == nil || w.Percent != 5 || w.ResetsAt.IsZero() {
		t.Fatalf("session window = %+v", w)
	}
	if w := r.Window("weekly"); w == nil || w.Percent != 19 {
		t.Fatalf("weekly window = %+v", w)
	}
}

type stubStore struct {
	value credentials.OAuth
	err   error
}

func (s stubStore) Read(context.Context, string) (credentials.OAuth, error) {
	return s.value, s.err
}

func (s stubStore) CheckRemoval(context.Context, string) error {
	return s.err
}

func TestProbeCredentialErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want State
	}{
		{"missing", credentials.ErrNotFound, StateNone},
		{"denied", os.ErrPermission, StateCredentialsError},
		{"invalid", os.ErrInvalid, StateCredentialsError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := probe(context.Background(), stubStore{err: tc.err}, t.TempDir(), Report{FetchedAt: time.Now()})
			if r.State != tc.want {
				t.Fatalf("State = %q, want %q", r.State, tc.want)
			}
			if tc.want == StateCredentialsError && r.Error == "" {
				t.Fatal("credentials error not exposed")
			}
		})
	}
}

func TestProbeExpiredTokenSkipsRequest(t *testing.T) {
	store := stubStore{value: credentials.OAuth{AccessToken: "x", ExpiresAt: 1000, SubscriptionType: "pro"}}
	r := probe(context.Background(), store, t.TempDir(), Report{FetchedAt: time.Now()})
	if r.State != StateExpired || r.Plan != "pro" {
		t.Fatalf("report = %+v", r)
	}
}

func mustUnmarshal(t *testing.T, s string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(s), v); err != nil {
		t.Fatal(err)
	}
}
