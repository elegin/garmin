package main

import (
	"context"
	"errors"
)

type listInput struct {
	dates
	Offset         int  `json:"offset,omitempty" jsonschema:"Start at this many matching activities; use next_offset from the previous page"`
	Limit          int  `json:"limit,omitempty" jsonschema:"Number of activities to return, from 1 to 50; defaults to 10"`
	IncludeMetrics bool `json:"include_metrics,omitempty" jsonschema:"Include recorded activity heart rate, elevation and sport-specific cadence when requested"`
}

type activity struct {
	Name     string           `json:"name,omitempty"`
	Start    string           `json:"local_start"`
	Sport    string           `json:"sport"`
	Distance *float64         `json:"distance_m,omitempty"`
	Duration *float64         `json:"duration_s,omitempty"`
	Metrics  *activityMetrics `json:"metrics,omitempty"`
}

type listResult struct {
	Source     string     `json:"source"`
	Activities []activity `json:"activities"`
	Next       *int       `json:"next_offset,omitempty"`
}

type totals struct {
	Source string `json:"source"`
	dates
	Count           int     `json:"count"`
	Distance        float64 `json:"recorded_distance_m"`
	Duration        float64 `json:"recorded_duration_s"`
	MissingDistance int     `json:"activities_without_distance"`
	MissingDuration int     `json:"activities_without_duration"`
}

type service struct {
	api     garminAPI
	readKey func() (string, error)
}

func (s service) sessionToken(ctx context.Context) (string, error) {
	key, err := s.readKey()
	if err != nil {
		return "", err
	}
	if key == "" {
		return "", errors.New("No key is saved. Use connect_garmin and paste your key in the private desktop window.")
	}
	return s.api.token(ctx, key)
}

func (s service) list(ctx context.Context, in listInput) (listResult, error) {
	result := listResult{Source: "Garmin Connect", Activities: []activity{}}
	if err := in.dates.validate(); err != nil {
		return result, err
	}
	if in.Limit == 0 {
		in.Limit = 10
	}
	if in.Offset < 0 || in.Offset > 10000000 || in.Limit < 1 || in.Limit > 50 {
		return result, errors.New("Use a nonnegative offset up to 10000000 and a limit from 1 to 50.")
	}
	token, err := s.sessionToken(ctx)
	if err != nil {
		return result, err
	}
	var rows []record
	for len(rows) < in.Limit+1 {
		page, err := s.api.page(ctx, token, in.dates, in.Offset+len(rows), in.Limit+1-len(rows))
		if err != nil {
			return result, err
		}
		if len(page) == 0 {
			break
		}
		rows = append(rows, page...)
	}
	if len(rows) > in.Limit {
		next := in.Offset + in.Limit
		result.Next = &next
		rows = rows[:in.Limit]
	}
	for _, r := range rows {
		item := activity{Name: r.Name, Start: r.Start, Sport: r.Type.Key, Distance: r.Distance, Duration: r.Duration}
		if in.IncludeMetrics && r.activityMetrics != (activityMetrics{}) {
			item.Metrics = &r.activityMetrics
		}
		result.Activities = append(result.Activities, item)
	}
	return result, nil
}

func (s service) summary(ctx context.Context, d dates) (totals, error) {
	result := totals{Source: "Garmin Connect", dates: d}
	if err := d.validate(); err != nil {
		return totals{}, err
	}
	token, err := s.sessionToken(ctx)
	if err != nil {
		return totals{}, err
	}
	seen := make(map[string]bool)
	const pageSize = 100
	for offset := 0; offset <= 50000; {
		rows, err := s.api.page(ctx, token, d, offset, pageSize)
		if err != nil {
			return totals{}, err
		}
		if len(rows) == 0 {
			return result, nil
		}
		if offset+len(rows) > 50000 {
			break
		}
		before := result.Count
		for _, r := range rows {
			id := r.ID.String()
			if id == "" {
				return totals{}, errors.New("Garmin returned an activity without its identifier. Could not verify the total.")
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			result.Count++
			if r.Distance != nil {
				result.Distance += *r.Distance
			} else {
				result.MissingDistance++
			}
			if r.Duration != nil {
				result.Duration += *r.Duration
			} else {
				result.MissingDuration++
			}
		}
		if result.Count == before {
			return totals{}, errors.New("Garmin repeated a page. Could not verify the total.")
		}
		offset += len(rows)
	}
	return totals{}, errors.New("This range is too large. Ask for a shorter date range.")
}
