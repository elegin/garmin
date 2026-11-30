package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"
)

type wellnessInput struct {
	Metric string `json:"metric" jsonschema:"One of steps, stress, hrv, sleep, body_battery"`
	Start  string `json:"start_date" jsonschema:"First local calendar date inclusive (YYYY-MM-DD)"`
	End    string `json:"end_date" jsonschema:"Last local calendar date inclusive (YYYY-MM-DD)"`
}

type wellnessResult struct {
	Source string        `json:"source"`
	Metric string        `json:"metric"`
	Start  string        `json:"start_date"`
	End    string        `json:"end_date" jsonschema:"Last calendar date covered by this page"`
	Days   []wellnessDay `json:"days" jsonschema:"Days with recorded measurements for the requested metric"`
	Next   string        `json:"next_start_date,omitempty"`
}

type wellnessDay struct {
	Date        string        `json:"date"`
	Steps       *stepStats    `json:"steps,omitempty"`
	Stress      *stressStats  `json:"stress,omitempty"`
	HRV         *hrvStats     `json:"hrv,omitempty"`
	Sleep       *sleepStats   `json:"sleep,omitempty"`
	BodyBattery *batteryStats `json:"body_battery,omitempty"`
}

type stepStats struct {
	Total *int `json:"totalSteps,omitempty"`
	Goal  *int `json:"stepGoal,omitempty"`
}

type stressStats struct {
	Average *int   `json:"avgLevel,omitempty" jsonschema:"Average Garmin stress score from 0 to 100"`
	Max     *int   `json:"maxLevel,omitempty" jsonschema:"Maximum Garmin stress score from 0 to 100"`
	Rest    *int64 `json:"restDurationInMillis,omitempty"`
	Low     *int64 `json:"lowStressDurationInMillis,omitempty"`
	Medium  *int64 `json:"mediumStressDurationInMillis,omitempty"`
	High    *int64 `json:"highStressDurationInMillis,omitempty"`
}

type hrvStats struct {
	Overnight *int   `json:"lastNightAvg,omitempty" jsonschema:"Average overnight HRV in milliseconds"`
	Weekly    *int   `json:"weeklyAvg,omitempty" jsonschema:"Seven-day average HRV in milliseconds"`
	High      *int   `json:"lastNight5MinHigh,omitempty" jsonschema:"Highest five-minute overnight average HRV in milliseconds"`
	Status    string `json:"status,omitempty" jsonschema:"Garmin HRV status"`
}

type sleepStats struct {
	Total *int `json:"sleepTimeSeconds,omitempty" jsonschema:"Sleep time excluding naps in seconds"`
	Deep  *int `json:"deepSleepSeconds,omitempty"`
	Light *int `json:"lightSleepSeconds,omitempty"`
	REM   *int `json:"remSleepSeconds,omitempty"`
	Awake *int `json:"awakeSleepSeconds,omitempty"`
	Score *int `json:"overall_score,omitempty" jsonschema:"Overall Garmin sleep score from 0 to 100"`
}

type batteryStats struct {
	Low     *int `json:"minValue,omitempty"`
	High    *int `json:"maxValue,omitempty"`
	Latest  *int `json:"latestValue,omitempty" jsonschema:"Most recent Body Battery level recorded on this date"`
	Charged *int `json:"chargedValue,omitempty" jsonschema:"Body Battery points gained during the day"`
	Drained *int `json:"drainedValue,omitempty" jsonschema:"Body Battery points drained during the day"`
}

// Garmin's four range endpoints share calendarDate but use different envelopes.
// Only these fields can reach a tool result. In particular, sleep notes and
// Body Battery events can contain personal details unrelated to the question.
type wellnessRecord struct {
	Date string `json:"calendarDate"`
	stepStats
	hrvStats
	sleepStats
	Scores struct {
		Overall struct {
			Value *int `json:"value"`
		} `json:"overall"`
	} `json:"sleepScores"`
	HasWellness *bool        `json:"includesWellnessData"`
	Stress      stressStats  `json:"stress"`
	Battery     batteryStats `json:"bodyBattery"`
}

func score(value *int) *int {
	if value == nil || *value < 0 || *value > 100 {
		return nil
	}
	return value
}

func (r wellnessRecord) day(metric string) (wellnessDay, bool) {
	day := wellnessDay{Date: r.Date}
	switch metric {
	case "steps":
		if r.stepStats == (stepStats{}) {
			return day, false
		}
		day.Steps = &r.stepStats
	case "hrv":
		if r.hrvStats == (hrvStats{}) {
			return day, false
		}
		day.HRV = &r.hrvStats
	case "sleep":
		r.Score = score(r.Scores.Overall.Value)
		if r.sleepStats == (sleepStats{}) {
			return day, false
		}
		day.Sleep = &r.sleepStats
	case "stress":
		r.Stress.Average, r.Stress.Max = score(r.Stress.Average), score(r.Stress.Max)
		if r.Stress == (stressStats{}) || (r.HasWellness != nil && !*r.HasWellness) {
			return day, false
		}
		day.Stress = &r.Stress
	case "body_battery":
		r.Battery.Low, r.Battery.High, r.Battery.Latest = score(r.Battery.Low), score(r.Battery.High), score(r.Battery.Latest)
		if r.Battery == (batteryStats{}) || (r.HasWellness != nil && !*r.HasWellness) {
			return day, false
		}
		day.BodyBattery = &r.Battery
	default:
		return day, false
	}
	return day, true
}

func (s service) wellness(ctx context.Context, in wellnessInput) (wellnessResult, error) {
	start, end, err := calendarRange(in.Start, in.End)
	if err != nil {
		return wellnessResult{}, err
	}
	page := wellnessResult{Source: "Garmin Connect", Metric: in.Metric, Start: in.Start, End: in.End, Days: []wellnessDay{}}
	// Garmin's daily step endpoint accepts at most 28 calendar days.
	// Use the same page boundary for all metrics so multiple series align.
	cutoff := start.AddDate(0, 0, 27)
	if end.After(cutoff) {
		page.End = cutoff.Format(time.DateOnly)
		page.Next = cutoff.AddDate(0, 0, 1).Format(time.DateOnly)
	}
	query := url.Values{"startDate": {page.Start}, "endDate": {page.End}}.Encode()
	var path string
	switch in.Metric {
	case "steps":
		path = "/usersummary-service/stats/steps/daily/" + page.Start + "/" + page.End
	case "stress", "body_battery":
		path = "/usersummary-service/v2/dailysummaries?" + query
	case "hrv":
		path = "/hrv-service/hrv/daily/" + page.Start + "/" + page.End
	case "sleep":
		path = "/sleep-service/sleep/dailySleepSummariesByDate?" + query
	default:
		return wellnessResult{}, errors.New("Choose steps, stress, hrv, sleep, or body_battery.")
	}
	token, err := s.sessionToken(ctx)
	if err != nil {
		return wellnessResult{}, err
	}
	data, err := s.api.request(ctx, http.MethodGet, path, "Bearer "+token, "application/json", 8<<20)
	if err != nil {
		return wellnessResult{}, err
	}
	if data == nil { // HTTP 204.
		return page, nil
	}
	var rows []wellnessRecord
	switch in.Metric {
	case "hrv":
		var report struct {
			Summaries []wellnessRecord `json:"hrvSummaries"`
		}
		err = json.Unmarshal(data, &report)
		rows = report.Summaries
	case "stress", "body_battery":
		var report struct {
			Data []wellnessRecord `json:"data"`
		}
		err = json.Unmarshal(data, &report)
		rows = report.Data
	default:
		err = json.Unmarshal(data, &rows)
	}
	unexpected := errors.New("Garmin returned an unexpected daily wellness report.")
	if err != nil || rows == nil {
		return wellnessResult{}, unexpected
	}
	seen := make(map[string]bool)
	for _, r := range rows {
		if _, err := time.Parse(time.DateOnly, r.Date); err != nil || r.Date < page.Start || r.Date > page.End || seen[r.Date] {
			return wellnessResult{}, unexpected
		}
		seen[r.Date] = true
		if day, ok := r.day(in.Metric); ok {
			page.Days = append(page.Days, day)
		}
	}
	return page, nil
}
