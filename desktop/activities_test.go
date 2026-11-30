package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zalando/go-keyring"
)

type transport func(*http.Request) (*http.Response, error)

func (r transport) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }

func fakeAPI(t *testing.T, handler func(*http.Request) (int, string)) garminAPI {
	t.Helper()
	return garminAPI{&http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "personal.connectapi.garmin.com" || r.URL.Scheme != "https" {
			t.Fatal("Unexpected destination")
		}
		status, body := handler(r)
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}}
}

func TestQueriesThroughMCP(t *testing.T) {
	api := fakeAPI(t, func(r *http.Request) (int, string) {
		if r.URL.Path == tokenPath {
			if r.Method != "POST" || r.Header.Get("Authorization") != "ApiKey fixture-key" || r.Header.Get("Accept") != "*/*" {
				t.Fatal("Incorrect token exchange")
			}
			return 200, "fixture.jwt.token"
		}
		q := r.URL.Query()
		if r.URL.Path == "/usersummary-service/stats/steps/daily/2026-06-01/2026-06-07" {
			return 200, `[{"calendarDate":"2026-06-03","totalSteps":4250,"stepGoal":7000,"userProfilePk":9001}]`
		}
		if r.Method != "GET" || r.URL.Path != searchPath || r.Header.Get("Authorization") != "Bearer fixture.jwt.token" || r.Header.Get("Accept") != "application/json" || q.Get("startDate") != "2026-06-01" || q.Get("endDate") != "2026-06-07" || q.Get("activityType") != "running" {
			t.Fatal("Incorrect Garmin activity query")
		}
		start, _ := strconv.Atoi(q.Get("start"))
		limit, _ := strconv.Atoi(q.Get("limit"))
		rows := []map[string]any{}
		for i := start; i < start+limit && i < 101; i++ {
			row := map[string]any{"activityId": i + 1, "activityName": "Morning run", "startTimeLocal": "2026-06-03 08:00:00", "activityType": map[string]string{"typeKey": "running"}, "duration": 90, "startLatitude": 25.8}
			if i == 0 {
				row["averageHR"], row["maxHR"] = 140, 173
				row["elevationGain"], row["minElevation"] = 0, -2
				row["averageRunningCadenceInStepsPerMinute"] = 167.5
			}
			if i != 87 {
				row["distance"] = 1000.5
			}
			rows = append(rows, row)
		}
		body, _ := json.Marshal(rows)
		return 200, string(body)
	})
	s := service{api, func() (string, error) { return "fixture-key", nil }}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	a, b := mcp.NewInMemoryTransports()
	server, err := buildServer(s, localConnection()).Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "qa", Version: "1"}, nil)
	session, err := client.Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	call := func(name string, args map[string]any) *mcp.CallToolResult {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	params := map[string]any{"start_date": "2026-06-01", "end_date": "2026-06-07", "sport": "running"}
	total := call("activity_summary", params)
	body, _ := json.Marshal(total)
	for _, want := range []string{`"count":101`, `"recorded_distance_m":100050`, `"activities_without_distance":1`, `"recorded_duration_s":9090`} {
		if total.IsError || !strings.Contains(string(body), want) {
			t.Fatalf("Missing %s in %s", want, body)
		}
	}
	for _, private := range []string{"Morning run", "startLatitude", "fixture-key", "fixture.jwt.token"} {
		if strings.Contains(string(body), private) {
			t.Fatal("Summary contains unnecessary data")
		}
	}
	params["limit"] = 3
	page := call("list_activities", params)
	body, _ = json.Marshal(page)
	if page.IsError || !strings.Contains(string(body), `"next_offset":3`) || !strings.Contains(string(body), "Morning run") || strings.Contains(string(body), "startLatitude") || strings.Contains(string(body), "averageHR") {
		t.Fatalf("Invalid list response %s", body)
	}
	params["include_metrics"] = true
	page = call("list_activities", params)
	body, _ = json.Marshal(page.StructuredContent)
	for _, want := range []string{`"averageHR":140`, `"maxHR":173`, `"elevationGain":0`, `"minElevation":-2`, `"averageRunningCadenceInStepsPerMinute":167.5`} {
		if page.IsError || !strings.Contains(string(body), want) || strings.Contains(string(body), "startLatitude") || strings.Count(string(body), `"metrics"`) != 1 {
			t.Fatalf("Invalid activity measurements: %s", body)
		}
	}
	params["offset"] = 100
	page = call("list_activities", params)
	body, _ = json.Marshal(page)
	if page.IsError || strings.Contains(string(body), "next_offset") {
		t.Fatalf("Invalid last page %s", body)
	}
	steps := call("daily_wellness", map[string]any{"start_date": "2026-06-01", "end_date": "2026-06-07", "metric": "steps"})
	body, _ = json.Marshal(steps.StructuredContent)
	if steps.IsError || !strings.Contains(string(body), `"totalSteps":4250`) || strings.Contains(string(body), "userProfilePk") {
		t.Fatalf("Invalid daily steps tool response: %s", body)
	}
}

func TestRotationFailurePreservesKeyAndHidesGarminErrorBody(t *testing.T) {
	saved := "old-key"
	save := func(k string) error { saved = k; return nil }
	bad := fakeAPI(t, func(*http.Request) (int, string) { return 401, "upstream-sensitive-body" })
	err := saveVerified(context.Background(), "invalid-key", bad, save)
	if err == nil || strings.Contains(err.Error(), "sensitive") || saved != "old-key" {
		t.Fatal("Failed rotation changed or disclosed state")
	}
	good := fakeAPI(t, func(*http.Request) (int, string) { return 200, "fixture.jwt.token" })
	if err := saveVerified(context.Background(), " new-key ", good, save); err != nil || saved != "new-key" {
		t.Fatal("Successful rotation failed")
	}
}

func TestEmptyAndServerLimitedPages(t *testing.T) {
	api := fakeAPI(t, func(r *http.Request) (int, string) {
		if r.URL.Path == tokenPath {
			return 200, "fixture.jwt.token"
		}
		if r.URL.Query().Get("excludeChildren") != "true" {
			t.Fatal("Multisport legs could be counted twice")
		}
		switch r.URL.Query().Get("start") {
		case "0":
			return 200, `[{"activityId":1}]`
		case "1":
			return 200, `[{"activityId":2}]`
		default:
			return 204, ""
		}
	})
	s := service{api, func() (string, error) { return "test", nil }}
	total, err := s.summary(context.Background(), dates{"2026-06-01", "2026-06-02", ""})
	if err != nil || total.Count != 2 || total.MissingDistance != 2 {
		t.Fatalf("Incorrect paged total: %v, %v", total, err)
	}
}

func TestInvalidRangeDisconnectedAndPartialHistory(t *testing.T) {
	api := fakeAPI(t, func(r *http.Request) (int, string) {
		if r.URL.Path == tokenPath {
			return 200, "fixture.jwt.token"
		}
		if r.URL.Query().Get("start") != "0" {
			return 429, "private upstream diagnostic"
		}
		rows := make([]map[string]int, 100)
		for i := range rows {
			rows[i] = map[string]int{"activityId": i + 1}
		}
		body, _ := json.Marshal(rows)
		return 200, string(body)
	})
	s := service{api, func() (string, error) { return "test", nil }}
	if _, err := s.summary(context.Background(), dates{"2026-02-30", "2026-03-07", ""}); err == nil {
		t.Fatal("Accepted invalid date")
	}
	d := dates{"2026-02-01", "2026-02-20", ""}
	if result, err := s.summary(context.Background(), d); err == nil || result.Count != 0 {
		t.Fatal("Reported a partial total")
	}
	s.readKey = func() (string, error) { return "", nil }
	if _, err := s.summary(context.Background(), d); err == nil || !strings.Contains(err.Error(), "connect_garmin") {
		t.Fatal("Missing setup guidance")
	}
}

// Opt-in native vault test uses a unique synthetic entry, never the user's slot.
func TestNativeVault(t *testing.T) {
	if os.Getenv("GARMIN_TEST_NATIVE_VAULT") != "1" {
		t.Skip("Opt in to an isolated OS credential-store round trip")
	}
	account := fmt.Sprintf("qa-%d", time.Now().UnixNano())
	if err := keyring.Set(vaultService, account, "synthetic-test-value"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = keyring.Delete(vaultService, account) })
	if key, err := keyring.Get(vaultService, account); err != nil || key != "synthetic-test-value" {
		t.Fatal("OS credential round trip failed")
	}
	if err := keyring.Delete(vaultService, account); err != nil {
		t.Fatal(err)
	}
	if _, err := keyring.Get(vaultService, account); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatal("Synthetic entry was not removed")
	}
}
