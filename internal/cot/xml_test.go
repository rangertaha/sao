package cot

import (
	"strings"
	"testing"
	"time"
)

func TestDecodeXMLFull(t *testing.T) {
	t.Parallel()

	raw := []byte(`<event version="2.0" uid="A-1" type="a-f-G-U-C" ` +
		`time="2026-03-18T12:00:00.000Z" start="2026-03-18T12:00:00.000Z" stale="2026-03-18T12:05:00.000Z" ` +
		`how="m-g" access="Undefined" qos="5-r-c" opex="e">` +
		`<point lat="1.5" lon="-2.5" hae="3" ce="4" le="5"/>` +
		`<detail><contact callsign="RANGER"/></detail></event>`)

	evt, err := DecodeXML(raw)
	if err != nil {
		t.Fatalf("DecodeXML() error: %v", err)
	}

	if evt.UID != "A-1" || evt.Type != "a-f-G-U-C" || evt.How != "m-g" {
		t.Fatalf("unexpected identity fields: %+v", evt)
	}
	if evt.Access != "Undefined" || evt.QoS != "5-r-c" || evt.Opex != "e" {
		t.Fatalf("unexpected qualifier fields: %+v", evt)
	}
	if evt.Point != (Point{Lat: 1.5, Lon: -2.5, HAE: 3, CE: 4, LE: 5}) {
		t.Fatalf("unexpected point: %+v", evt.Point)
	}
	if evt.Detail != `<contact callsign="RANGER"/>` {
		t.Fatalf("detail not preserved verbatim: %q", evt.Detail)
	}
	if !evt.Time.Equal(time.Date(2026, 3, 18, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected time: %v", evt.Time)
	}
	if evt.Stale.Sub(evt.Start) != 5*time.Minute {
		t.Fatalf("unexpected start/stale spread: %v", evt.Stale.Sub(evt.Start))
	}
}

func TestDecodeXMLVendorDetailPreserved(t *testing.T) {
	t.Parallel()

	detail := `<takv os="35" version="5.5"/><__custom foo="bar">nested <b>markup</b></__custom>`
	raw := []byte(`<event uid="A-1" type="a-f-G"><point lat="0" lon="0" hae="0" ce="0" le="0"/>` +
		`<detail>` + detail + `</detail></event>`)

	evt, err := DecodeXML(raw)
	if err != nil {
		t.Fatalf("DecodeXML() error: %v", err)
	}
	if evt.Detail != detail {
		t.Fatalf("vendor detail mangled:\nwant %q\ngot  %q", detail, evt.Detail)
	}

	encoded, err := EncodeXML(evt)
	if err != nil {
		t.Fatalf("EncodeXML() error: %v", err)
	}
	if !strings.Contains(string(encoded), detail) {
		t.Fatalf("re-encoded XML lost vendor detail: %s", encoded)
	}
}

func TestDecodeXMLErrors(t *testing.T) {
	t.Parallel()

	cases := map[string][]byte{
		"malformed xml": []byte(`<event uid="A-1"`),
		"bad time":      []byte(`<event uid="A-1" type="a-f" time="not-a-time"/>`),
		"missing uid":   []byte(`<event type="a-f-G-U-C"/>`),
		"missing type":  []byte(`<event uid="A-1"/>`),
	}

	for name, raw := range cases {
		if _, err := DecodeXML(raw); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
}

func TestEncodeXMLOmitsZeroTimes(t *testing.T) {
	t.Parallel()

	out, err := EncodeXML(Event{UID: "A-1", Type: "a-f"})
	if err != nil {
		t.Fatalf("EncodeXML() error: %v", err)
	}

	s := string(out)
	for _, attr := range []string{"time=", "start=", "stale=", "how=", "access="} {
		if strings.Contains(s, attr) {
			t.Fatalf("expected %q to be omitted: %s", attr, s)
		}
	}
	if !strings.Contains(s, `version="2.0"`) {
		t.Fatalf("expected default version: %s", s)
	}
}

func TestEncodeXMLValidationError(t *testing.T) {
	t.Parallel()

	if _, err := EncodeXML(Event{Type: "a-f"}); err == nil {
		t.Fatal("expected error for missing uid")
	}
	if _, err := EncodeXML(Event{UID: "A-1"}); err == nil {
		t.Fatal("expected error for missing type")
	}
	if _, err := EncodeXML(Event{UID: "A", Type: "a", Detail: "<unclosed"}); err == nil {
		t.Fatal("expected error for malformed detail")
	}
}

func TestParseEventCompat(t *testing.T) {
	t.Parallel()

	evt, err := ParseEvent([]byte(`<event uid="A-1" type="a-f-G-U-C" time="2026-03-18T12:00:00Z"></event>`))
	if err != nil {
		t.Fatalf("ParseEvent() error: %v", err)
	}
	if evt.UID != "A-1" {
		t.Fatalf("unexpected uid: %s", evt.UID)
	}
}
