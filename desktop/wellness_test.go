package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestWellnessReports(t *testing.T) {
	const day = "2026-06-07"
	const summaries = `{"data":[{"calendarDate":"2026-06-07","uuid":"private","stress":{"avgLevel":24,"maxLevel":88,"restDurationInMillis":0,"lowStressDurationInMillis":3600000},"bodyBattery":{"minValue":14,"maxValue":85,"latestValue":28,"chargedValue":42,"drainedValue":0,"dynamicFeedbackEvent":{"detail":"private"}},"calories":{"active":999}}]}`
	const query = "?endDate=" + day + "&startDate=" + day
	for _, tc := range []struct{ metric, url, body, want string }{
		{"steps", "/usersummary-service/stats/steps/daily/" + day + "/" + day,
			`[{"calendarDate":"2026-06-07","totalSteps":0,"stepGoal":8000,"totalDistance":123}]`,
			`{"date":"2026-06-07","steps":{"totalSteps":0,"stepGoal":8000}}`},
		{"stress", "/usersummary-service/v2/dailysummaries" + query, summaries,
			`{"date":"2026-06-07","stress":{"avgLevel":24,"maxLevel":88,"restDurationInMillis":0,"lowStressDurationInMillis":3600000}}`},
		{"body_battery", "/usersummary-service/v2/dailysummaries" + query, summaries,
			`{"date":"2026-06-07","body_battery":{"minValue":14,"maxValue":85,"latestValue":28,"chargedValue":42,"drainedValue":0}}`},
		{"hrv", "/hrv-service/hrv/daily/" + day + "/" + day,
			`{"userProfilePk":123,"hrvSummaries":[{"calendarDate":"2026-06-07","weeklyAvg":55,"lastNightAvg":60,"lastNight5MinHigh":75,"status":"BALANCED","feedbackPhrase":"private"}]}`,
			`{"date":"2026-06-07","hrv":{"lastNightAvg":60,"weeklyAvg":55,"lastNight5MinHigh":75,"status":"BALANCED"}}`},
		{"sleep", "/sleep-service/sleep/dailySleepSummariesByDate" + query,
			`[{"calendarDate":"2026-06-07","sleepTimeSeconds":26000,"deepSleepSeconds":3200,"lightSleepSeconds":18000,"remSleepSeconds":4800,"awakeSleepSeconds":0,"sleepScores":{"overall":{"value":84},"deep":{"value":76}},"userNote":"private","ageGroup":"private"}]`,
			`{"date":"2026-06-07","sleep":{"sleepTimeSeconds":26000,"deepSleepSeconds":3200,"lightSleepSeconds":18000,"remSleepSeconds":4800,"awakeSleepSeconds":0,"overall_score":84}}`},
	} {
		t.Run(tc.metric, func(t *testing.T) {
			api := fakeAPI(t, func(r *http.Request) (int, string) {
				if r.URL.Path == tokenPath {
					return 200, "fixture.jwt.token"
				}
				if r.Method != "GET" || r.URL.RequestURI() != tc.url || r.Header.Get("Authorization") != "Bearer fixture.jwt.token" {
					t.Fatalf("Unexpected Garmin query: %s", r.URL.RequestURI())
				}
				return 200, tc.body
			})
			s := service{api, func() (string, error) { return "fixture", nil }}
			page, err := s.wellness(context.Background(), wellnessInput{tc.metric, day, day})
			data, _ := json.Marshal(page.Days)
			if err != nil || page.Source != "Garmin Connect" || page.Metric != tc.metric || page.Next != "" || string(data) != "["+tc.want+"]" {
				t.Fatalf("Unexpected wellness result: %s, %v", data, err)
			}
		})
	}
}

func TestWellnessPageBoundaries(t *testing.T) {
	var queries []string
	api := fakeAPI(t, func(r *http.Request) (int, string) {
		if r.URL.Path == tokenPath {
			return 200, "fixture.jwt.token"
		}
		queries = append(queries, r.URL.Path)
		return 204, ""
	})
	s := service{api, func() (string, error) { return "fixture", nil }}
	in := wellnessInput{"steps", "2028-02-02", "2028-03-01"}
	first, err := s.wellness(context.Background(), in)
	if err != nil || first.End != "2028-02-29" || first.Next != "2028-03-01" || first.Days == nil || len(first.Days) != 0 {
		t.Fatalf("%+v, %v", first, err)
	}
	in.Start = first.Next
	last, err := s.wellness(context.Background(), in)
	if err != nil || last.Next != "" || last.End != in.End {
		t.Fatalf("%+v, %v", last, err)
	}
	if len(queries) != 2 || !strings.HasSuffix(queries[0], "/2028-02-02/2028-02-29") || !strings.HasSuffix(queries[1], "/2028-03-01/2028-03-01") {
		t.Fatal(queries)
	}
}

func TestWellnessMissingAndInvalidReports(t *testing.T) {
	for _, tc := range []struct {
		metric  string
		status  int
		body    string
		wantErr bool
	}{
		{"hrv", 204, "", false}, {"hrv", 200, `{"hrvSummaries":[]}`, false}, {"sleep", 200, "[]", false},
		{"steps", 200, `[{"calendarDate":"2026-06-07","totalSteps":null}]`, false},
		{"stress", 200, `{"data":[{"calendarDate":"2026-06-07","stress":{"avgLevel":-1,"maxLevel":-1}}]}`, false},
		{"body_battery", 200, `{"data":[{"calendarDate":"2026-06-07","includesWellnessData":false,"bodyBattery":{"minValue":0}}]}`, false},
		{"sleep", 200, `[{"calendarDate":"2026-06-07","sleepScores":{"deep":{"value":57}}}]`, false},
		{"hrv", 200, `{}`, true}, {"stress", 200, `[]`, true}, {"sleep", 200, "null", true},
		{"steps", 200, `[{"calendarDate":"2026-06-08","totalSteps":50}]`, true},
		{"steps", 200, `[{"calendarDate":"2026-06-07","totalSteps":25},{"calendarDate":"2026-06-07","totalSteps":25}]`, true},
		{"steps", 403, "private failure", true}, {"sleep", 429, "private failure", true},
	} {
		api := fakeAPI(t, func(r *http.Request) (int, string) {
			if r.URL.Path == tokenPath {
				return 200, "fixture.jwt.token"
			}
			return tc.status, tc.body
		})
		s := service{api, func() (string, error) { return "fixture", nil }}
		result, err := s.wellness(context.Background(), wellnessInput{tc.metric, "2026-06-07", "2026-06-07"})
		if (err != nil) != tc.wantErr || len(result.Days) != 0 || (err != nil && strings.Contains(err.Error(), "private")) {
			t.Fatalf("Invalid no-data/error handling for %s (%s): %+v, %v", tc.metric, tc.body, result, err)
		}
	}
	s := service{readKey: func() (string, error) {
		t.Fatal("Invalid requests must be rejected before reading the key")
		return "", nil
	}}
	for _, in := range []wellnessInput{{"steps", "bad", "2026-06-07"}, {"stress", "2026-06-08", "2026-06-07"}, {"other", "2026-06-07", "2026-06-07"}} {
		if _, err := s.wellness(context.Background(), in); err == nil {
			t.Fatal("Accepted invalid input", in)
		}
	}
}
