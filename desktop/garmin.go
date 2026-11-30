package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const apiOrigin = "https://personal.connectapi.garmin.com"
const tokenPath = "/personalapitoken-service/personal-api/personal-api-key/token"
const searchPath = "/activitylist-service/activities/search/activities"

var errAuthorization = errors.New("Garmin rejected the credential. Use connect_garmin to save a current Personal API key.")
var errForbidden = errors.New("Garmin denied access (HTTP 403). Check this account's Personal API permissions in Garmin Connect.")

type garminAPI struct{ http *http.Client }

func newAPI() garminAPI {
	return garminAPI{&http.Client{
		Timeout:       25 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (api garminAPI) request(ctx context.Context, method, path, authorization, accept string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, apiOrigin+path, nil)
	if err != nil {
		return nil, errors.New("Could not prepare the Garmin request.")
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Accept", accept)
	resp, err := api.http.Do(req)
	if err != nil {
		return nil, errors.New("Could not reach Garmin. Check your connection and try again.")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNoContent:
		if method == http.MethodGet {
			return nil, nil
		}
		return nil, errors.New("Garmin did not return an access token.")
	case http.StatusUnauthorized:
		return nil, errAuthorization
	case http.StatusForbidden:
		return nil, errForbidden
	case http.StatusTooManyRequests:
		return nil, errors.New("Garmin's request limit was reached. Try again later.")
	default:
		return nil, errors.New("Garmin returned HTTP " + strconv.Itoa(resp.StatusCode) + ".")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || int64(len(body)) > maxBytes {
		return nil, errors.New("Could not read the full Garmin response.")
	}
	return body, nil
}

func (api garminAPI) token(ctx context.Context, key string) (string, error) {
	data, err := api.request(ctx, http.MethodPost, tokenPath, "ApiKey "+key, "*/*", 32*1024)
	if err != nil {
		return "", err
	}
	// Garmin's Personal API returns a bare JWT in the response body.
	token := strings.TrimSpace(string(data))
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" || strings.ContainsAny(token, " \t\r\n<>\"") {
		return "", errors.New("Garmin returned an unexpected token response.")
	}
	return token, nil
}

type record struct {
	ID    json.Number `json:"activityId"`
	Name  string      `json:"activityName"`
	Start string      `json:"startTimeLocal"`
	Type  struct {
		Key string `json:"typeKey"`
	} `json:"activityType"`
	Distance *float64 `json:"distance"`
	Duration *float64 `json:"duration"`
	activityMetrics
}

type activityMetrics struct {
	AverageHR          *float64 `json:"averageHR,omitempty" jsonschema:"Average heart rate in beats per minute"`
	MaxHR              *float64 `json:"maxHR,omitempty" jsonschema:"Maximum heart rate in beats per minute"`
	ElevationGain      *float64 `json:"elevationGain,omitempty" jsonschema:"Total ascent in meters"`
	ElevationLoss      *float64 `json:"elevationLoss,omitempty" jsonschema:"Total descent in meters"`
	MinElevation       *float64 `json:"minElevation,omitempty" jsonschema:"Minimum elevation in meters"`
	MaxElevation       *float64 `json:"maxElevation,omitempty" jsonschema:"Maximum elevation in meters"`
	AverageRunCadence  *float64 `json:"averageRunningCadenceInStepsPerMinute,omitempty"`
	MaxRunCadence      *float64 `json:"maxRunningCadenceInStepsPerMinute,omitempty"`
	AverageBikeCadence *float64 `json:"averageBikingCadenceInRevPerMinute,omitempty"`
	MaxBikeCadence     *float64 `json:"maxBikingCadenceInRevPerMinute,omitempty"`
	AverageSwimCadence *float64 `json:"averageSwimCadenceInStrokesPerMinute,omitempty"`
	MaxSwimCadence     *float64 `json:"maxSwimCadenceInStrokesPerMinute,omitempty"`
}

type dates struct {
	Start string `json:"start_date" jsonschema:"First local calendar date, inclusive, YYYY-MM-DD"`
	End   string `json:"end_date" jsonschema:"Last local calendar date, inclusive, YYYY-MM-DD"`
	Sport string `json:"sport,omitempty" jsonschema:"Optional Garmin parent activity type, such as running or cycling"`
}

func calendarRange(start, end string) (time.Time, time.Time, error) {
	first, firstErr := time.Parse(time.DateOnly, start)
	last, lastErr := time.Parse(time.DateOnly, end)
	if firstErr != nil || lastErr != nil {
		return time.Time{}, time.Time{}, errors.New("Use calendar dates in YYYY-MM-DD format.")
	}
	if last.Before(first) {
		return time.Time{}, time.Time{}, errors.New("The end date must be on or after the start date.")
	}
	return first, last, nil
}

func (d dates) validate() error {
	if _, _, err := calendarRange(d.Start, d.End); err != nil {
		return err
	}
	if len(d.Sport) > 80 {
		return errors.New("Use a Garmin activity type such as running.")
	}
	return nil
}

func (api garminAPI) page(ctx context.Context, token string, d dates, offset, limit int) ([]record, error) {
	q := url.Values{"startDate": {d.Start}, "endDate": {d.End}, "start": {strconv.Itoa(offset)}, "limit": {strconv.Itoa(limit)}}
	// Across all sports, count the multisport parent once. For a specific
	// sport, include the matching legs of a multisport activity.
	q.Set("excludeChildren", strconv.FormatBool(d.Sport == ""))
	if d.Sport != "" {
		q.Set("activityType", d.Sport)
	}
	data, err := api.request(ctx, http.MethodGet, searchPath+"?"+q.Encode(), "Bearer "+token, "application/json", 8<<20)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return []record{}, nil
	}
	var rows []record
	if json.Unmarshal(data, &rows) != nil || rows == nil || len(rows) > limit {
		return nil, errors.New("Garmin returned an unexpected activity list.")
	}
	return rows, nil
}
