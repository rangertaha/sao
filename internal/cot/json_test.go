package cot

import (
	"math"
	"strings"
	"testing"
)

func TestDecodeJSONFull(t *testing.T) {
	t.Parallel()

	raw := []byte(`{
		"uid": "A-1",
		"type": "a-f-G-U-C",
		"time": "2026-03-18T12:00:00.000Z",
		"start": "2026-03-18T12:00:00.000Z",
		"stale": "2026-03-18T12:05:00.000Z",
		"how": "m-g",
		"point": {"lat": 1.5, "lon": -2.5, "hae": 3, "ce": 4, "le": 5},
		"detail": "<contact callsign=\"RANGER\"/>"
	}`)

	evt, err := DecodeJSON(raw)
	if err != nil {
		t.Fatalf("DecodeJSON() error: %v", err)
	}
	if evt.UID != "A-1" || evt.Type != "a-f-G-U-C" || evt.How != "m-g" {
		t.Fatalf("unexpected fields: %+v", evt)
	}
	if evt.Version != DefaultVersion {
		t.Fatalf("expected default version, got %q", evt.Version)
	}
	if evt.Point != (Point{Lat: 1.5, Lon: -2.5, HAE: 3, CE: 4, LE: 5}) {
		t.Fatalf("unexpected point: %+v", evt.Point)
	}
	if evt.Detail != `<contact callsign="RANGER"/>` {
		t.Fatalf("unexpected detail: %q", evt.Detail)
	}
}

func TestDecodeJSONErrors(t *testing.T) {
	t.Parallel()

	cases := map[string][]byte{
		"malformed json": []byte(`{"uid":`),
		"bad time":       []byte(`{"uid":"A","type":"a-f","time":"nope"}`),
		"missing uid":    []byte(`{"type":"a-f"}`),
		"bad detail":     []byte(`{"uid":"A","type":"a-f","detail":"<unclosed"}`),
		// Balanced token stream that would splice elements NEXT TO <detail>
		// and override real event data on the XML fanout.
		"detail injection": []byte(`{"uid":"A","type":"a-f","detail":"</detail><point lat=\"0\" lon=\"0\"/><detail>"}`),
		"detail sibling":   []byte(`{"uid":"A","type":"a-f","detail":"a</detail><detail>b"}`),
	}

	for name, raw := range cases {
		if _, err := DecodeJSON(raw); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
}

func TestEncodeJSONValidationError(t *testing.T) {
	t.Parallel()

	if _, err := EncodeJSON(Event{Type: "a-f"}); err == nil {
		t.Fatal("expected error for missing uid")
	}
}

func TestEncodeJSONMarshalError(t *testing.T) {
	t.Parallel()

	evt := sampleEvent()
	evt.Point.Lat = math.NaN()
	if _, err := EncodeJSON(evt); err == nil {
		t.Fatal("expected error for NaN latitude")
	}
}

func TestEncodeJSONOmitsEmpty(t *testing.T) {
	t.Parallel()

	out, err := EncodeJSON(Event{UID: "A-1", Type: "a-f"})
	if err != nil {
		t.Fatalf("EncodeJSON() error: %v", err)
	}
	s := string(out)
	for _, key := range []string{`"time"`, `"how"`, `"detail"`} {
		if strings.Contains(s, key) {
			t.Fatalf("expected %s omitted: %s", key, s)
		}
	}
}
