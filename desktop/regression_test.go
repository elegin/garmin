package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMultisportListsAndTotals(t *testing.T) {
	type workout struct {
		id     int
		sport  string
		meters int
		child  bool
	}
	workouts := []workout{{1, "running", 5000, false}, {2, "multisport", 40000, false}, {3, "running", 10000, true}, {4, "cycling", 30000, true}}
	api := fakeAPI(t, func(r *http.Request) (int, string) {
		if r.URL.Path == tokenPath {
			return 200, "test.jwt.token"
		}
		q := r.URL.Query()
		rows := []map[string]int{}
		for _, w := range workouts {
			if w.child && q.Get("excludeChildren") != "false" || q.Get("activityType") != "" && q.Get("activityType") != w.sport {
				continue
			}
			rows = append(rows, map[string]int{"activityId": w.id, "distance": w.meters})
		}
		offset, _ := strconv.Atoi(q.Get("start"))
		body, err := json.Marshal(rows[offset:])
		if err != nil {
			t.Fatal(err)
		}
		return 200, string(body)
	})
	s := service{api, func() (string, error) { return "fixture", nil }}
	for _, tc := range []struct {
		sport  string
		count  int
		meters float64
	}{
		{"running", 2, 15000}, {"cycling", 1, 30000}, {"", 2, 45000},
	} {
		d := dates{"2026-09-01", "2026-09-02", tc.sport}
		total, err := s.summary(context.Background(), d)
		if err != nil || total.Count != tc.count || total.Distance != tc.meters {
			t.Fatalf("summary(%q) = %+v, %v", tc.sport, total, err)
		}
		page, err := s.list(context.Background(), listInput{dates: d})
		if err != nil || len(page.Activities) != tc.count {
			t.Fatalf("list(%q) = %+v, %v", tc.sport, page, err)
		}
	}
}

func TestActivityResponseContract(t *testing.T) {
	for _, tc := range []struct {
		body  string
		valid bool
	}{{"null", false}, {" null\n", false}, {"{}", false}, {"[]", true}} {
		api := fakeAPI(t, func(r *http.Request) (int, string) {
			if r.URL.Path == tokenPath {
				return 200, "test.jwt.token"
			}
			return 200, tc.body
		})
		s := service{api, func() (string, error) { return "fixture", nil }}
		d := dates{"2026-09-01", "2026-09-02", ""}
		total, err := s.summary(context.Background(), d)
		if (err == nil) != tc.valid || total.Count != 0 {
			t.Errorf("summary body %q: %+v, %v", tc.body, total, err)
		}
		page, err := s.list(context.Background(), listInput{dates: d})
		if (err == nil) != tc.valid || len(page.Activities) != 0 {
			t.Errorf("list body %q: %+v, %v", tc.body, page, err)
		}
	}
}

func TestCredentialFailureGuidance(t *testing.T) {
	for _, path := range []string{tokenPath, searchPath} {
		for _, tc := range []struct {
			status int
			want   error
		}{{401, errAuthorization}, {403, errForbidden}} {
			api := fakeAPI(t, func(r *http.Request) (int, string) {
				if r.URL.Path == path {
					return tc.status, "private response body"
				}
				return 200, "test.jwt.token"
			})
			s := service{api, func() (string, error) { return "fixture", nil }}
			_, err := s.summary(context.Background(), dates{"2026-09-01", "2026-09-02", ""})
			if !errors.Is(err, tc.want) || strings.Contains(err.Error(), "private") ||
				strings.Contains(err.Error(), "connect_garmin") != (tc.status == 401) {
				t.Errorf("%s returned %d: %v", path, tc.status, err)
			}
		}
	}
}

func TestDisconnectInvalidatesPendingValidationAcrossProcesses(t *testing.T) {
	const fixtureDir = "GARMIN_REGRESSION_GATE_DIR"
	yes := func(context.Context) (bool, error) { return true, nil }
	if dir := os.Getenv(fixtureDir); dir != "" {
		c := desktopConnection{gate: credentialGate{dir}, confirm: yes, remove: func() error { return nil }}
		if _, err := c.disconnect(context.Background()); err != nil {
			t.Fatal(err)
		}
		return
	}
	ctx := context.Background()
	dir := t.TempDir()
	saves := 0
	c := desktopConnection{gate: credentialGate{dir},
		prompt: func(context.Context) (string, error) { return "fixture", nil },
		save:   func(string) error { saves++; return nil },
	}
	// The second host confirms disconnect after the prompt and before the
	// first host's token exchange completes.
	api := fakeAPI(t, func(*http.Request) (int, string) {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDisconnectInvalidatesPendingValidationAcrossProcesses$")
		cmd.Env = append(os.Environ(), fixtureDir+"="+dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("disconnect process: %v, %s", err, out)
		}
		return 200, "test.jwt.token"
	})
	if _, err := c.connect(ctx, api); !errors.Is(err, errDisconnected) || saves != 0 {
		t.Fatalf("stale save: count=%d err=%v", saves, err)
	}
	allow := fakeAPI(t, func(*http.Request) (int, string) { return 200, "test.jwt.token" })
	if _, err := c.connect(ctx, allow); err != nil || saves != 1 {
		t.Fatalf("fresh save: count=%d err=%v", saves, err)
	}
}

func TestNativeDialogOutcomesThroughMCP(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, output string
		cause        error
		wantError    bool
	}{
		{"cancel", "cancel", nil, false}, {"window failure", "private detail", errors.New("private diagnostic"), true},
		{"missing dialog result", "", nil, true},
		{"empty submitted key", "key:", nil, true}, {"unrecognized output", "private detail", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := desktopConnection{gate: credentialGate{t.TempDir()}, prompt: func(context.Context) (string, error) { return parseKeyDialog(tc.output, tc.cause) }}
			s := service{api: fakeAPI(t, func(*http.Request) (int, string) { t.Fatal("unexpected validation"); return 500, "" })}
			a, b := mcp.NewInMemoryTransports()
			server, err := buildServer(s, c).Connect(ctx, a, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			client := mcp.NewClient(&mcp.Implementation{Name: "regression", Version: "1"}, nil)
			session, err := client.Connect(ctx, b, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "connect_garmin", Arguments: map[string]any{}})
			if err != nil {
				t.Fatal(err)
			}
			body, _ := json.Marshal(res)
			if res.IsError != tc.wantError || strings.Contains(string(body), "private detail") || strings.Contains(string(body), "private diagnostic") {
				t.Fatalf("unexpected response: %s", body)
			}
			if tc.cause != nil && !strings.Contains(string(body), "Retry in a local desktop chat") {
				t.Fatalf("missing recovery guidance: %s", body)
			}
			if !tc.wantError && !strings.Contains(string(body), "canceled") {
				t.Fatalf("missing cancellation: %s", body)
			}
		})
	}
}

func TestDisconnectWaitsForActiveVaultWrite(t *testing.T) {
	g := credentialGate{t.TempDir()}
	stamp, err := g.snapshot()
	if err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	saved, removed := make(chan error, 1), make(chan error, 1)
	go func() {
		saved <- g.commit(context.Background(), stamp, func() error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered
	go func() { removed <- g.disconnect(func() error { return nil }) }()
	select {
	case err := <-removed:
		close(release)
		<-saved
		t.Fatalf("disconnect finished while the key write held the lock: %v", err)
	case <-time.After(100 * time.Millisecond):
		close(release)
	}
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	if err := <-removed; err != nil {
		t.Fatal(err)
	}
	if err := g.commit(context.Background(), stamp, func() error { t.Fatal("stale write"); return nil }); !errors.Is(err, errDisconnected) {
		t.Fatal(err)
	}
}

func TestCancelDisconnectPreservesPendingConnection(t *testing.T) {
	c := desktopConnection{gate: credentialGate{t.TempDir()},
		confirm: func(context.Context) (bool, error) { return false, nil },
		remove:  func() error { t.Fatal("cancel removed the key"); return nil },
	}
	stamp, err := c.gate.snapshot()
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.disconnect(context.Background())
	if err != nil || !strings.Contains(out.Message, "canceled") {
		t.Fatalf("cancel: %+v %v", out, err)
	}
	if err := c.gate.commit(context.Background(), stamp, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
}
