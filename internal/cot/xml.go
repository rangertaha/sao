package cot

import (
	"encoding/xml"
	"fmt"
	"strings"
	"time"
)

// cotTimeFormat matches the millisecond UTC timestamps TAK clients emit.
const cotTimeFormat = "2006-01-02T15:04:05.000Z"

type xmlPoint struct {
	Lat float64 `xml:"lat,attr"`
	Lon float64 `xml:"lon,attr"`
	HAE float64 `xml:"hae,attr"`
	CE  float64 `xml:"ce,attr"`
	LE  float64 `xml:"le,attr"`
}

type xmlDetail struct {
	Inner string `xml:",innerxml"`
}

type xmlEvent struct {
	XMLName xml.Name   `xml:"event"`
	Version string     `xml:"version,attr,omitempty"`
	UID     string     `xml:"uid,attr"`
	Type    string     `xml:"type,attr"`
	Time    string     `xml:"time,attr,omitempty"`
	Start   string     `xml:"start,attr,omitempty"`
	Stale   string     `xml:"stale,attr,omitempty"`
	How     string     `xml:"how,attr,omitempty"`
	Access  string     `xml:"access,attr,omitempty"`
	QoS     string     `xml:"qos,attr,omitempty"`
	Opex    string     `xml:"opex,attr,omitempty"`
	Point   xmlPoint   `xml:"point"`
	Detail  *xmlDetail `xml:"detail"`
}

// DecodeXML parses CoT XML into a normalized Event.
func DecodeXML(data []byte) (Event, error) {
	var payload xmlEvent
	if err := xml.Unmarshal(data, &payload); err != nil {
		return Event{}, fmt.Errorf("decode cot xml: %w", err)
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
	}
	if payload.Detail != nil {
		evt.Detail = payload.Detail.Inner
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

// EncodeXML serializes an Event as canonical CoT XML.
func EncodeXML(evt Event) ([]byte, error) {
	evt.applyDefaults()
	if err := evt.validate(); err != nil {
		return nil, err
	}

	payload := xmlEvent{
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
		Point: xmlPoint{
			Lat: evt.Point.Lat,
			Lon: evt.Point.Lon,
			HAE: evt.Point.HAE,
			CE:  evt.Point.CE,
			LE:  evt.Point.LE,
		},
	}
	if evt.Detail != "" {
		payload.Detail = &xmlDetail{Inner: evt.Detail}
	}

	// xml.Marshal cannot fail for this struct: every field is a string,
	// float, or verbatim innerxml.
	out, _ := xml.Marshal(payload)
	return out, nil
}

// ParseEvent parses CoT XML into a normalized Event.
//
// Deprecated: use DecodeXML or Decode with FormatXML.
func ParseEvent(data []byte) (Event, error) {
	return DecodeXML(data)
}

func formatCoTTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(cotTimeFormat)
}
