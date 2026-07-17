package cot

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type jsonPoint struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
	HAE float64 `json:"hae"`
	CE  float64 `json:"ce"`
	LE  float64 `json:"le"`
}

type jsonEvent struct {
	Version string    `json:"version,omitempty"`
	UID     string    `json:"uid"`
	Type    string    `json:"type"`
	Time    string    `json:"time,omitempty"`
	Start   string    `json:"start,omitempty"`
	Stale   string    `json:"stale,omitempty"`
	How     string    `json:"how,omitempty"`
	Access  string    `json:"access,omitempty"`
	QoS     string    `json:"qos,omitempty"`
	Opex    string    `json:"opex,omitempty"`
	Point   jsonPoint `json:"point"`
	Detail  string    `json:"detail,omitempty"`
}

// DecodeJSON parses the SAO JSON representation of a CoT event.
func DecodeJSON(data []byte) (Event, error) {
	var payload jsonEvent
	if err := json.Unmarshal(data, &payload); err != nil {
		return Event{}, fmt.Errorf("decode cot json: %w", err)
	}

	evt := Event{
		Version: payload.Version,
		UID:     payload.UID,
		Type:    payload.Type,
		How:     payload.How,
		Access:  payload.Access,
		QoS:     payload.QoS,
		Opex:    payload.Opex,
		Point: Point{
			Lat: payload.Point.Lat,
			Lon: payload.Point.Lon,
			HAE: payload.Point.HAE,
			CE:  payload.Point.CE,
			LE:  payload.Point.LE,
		},
		Detail: payload.Detail,
	}

	for _, ts := range []struct {
		raw string
		dst *time.Time
	}{
		{payload.Time, &evt.Time},
		{payload.Start, &evt.Start},
		{payload.Stale, &evt.Stale},
	} {
		if strings.TrimSpace(ts.raw) == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339Nano, ts.raw)
		if err != nil {
			return Event{}, fmt.Errorf("parse cot time %q: %w", ts.raw, err)
		}
		*ts.dst = parsed
	}

	evt.applyDefaults()
	if err := evt.validate(); err != nil {
		return Event{}, err
	}
	return evt, nil
}

// EncodeJSON serializes an Event as SAO CoT JSON.
func EncodeJSON(evt Event) ([]byte, error) {
	evt.applyDefaults()
	if err := evt.validate(); err != nil {
		return nil, err
	}

	payload := jsonEvent{
		Version: evt.Version,
		UID:     evt.UID,
		Type:    evt.Type,
		Time:    formatCoTTime(evt.Time),
		Start:   formatCoTTime(evt.Start),
		Stale:   formatCoTTime(evt.Stale),
		How:     evt.How,
		Access:  evt.Access,
		QoS:     evt.QoS,
		Opex:    evt.Opex,
		Point: jsonPoint{
			Lat: evt.Point.Lat,
			Lon: evt.Point.Lon,
			HAE: evt.Point.HAE,
			CE:  evt.Point.CE,
			LE:  evt.Point.LE,
		},
		Detail: evt.Detail,
	}

	out, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode cot json: %w", err)
	}
	return out, nil
}
