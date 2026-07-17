package cot

import (
	"testing"
	"time"
)

func sampleEvent() Event {
	return Event{
		Version: "2.0",
		UID:     "SAO-TEST-1",
		Type:    "a-f-G-U-C",
		How:     "m-g",
		Time:    time.Date(2026, 7, 17, 10, 0, 0, 500*int(time.Millisecond), time.UTC),
		Start:   time.Date(2026, 7, 17, 10, 0, 1, 0, time.UTC),
		Stale:   time.Date(2026, 7, 17, 10, 5, 0, 0, time.UTC),
		Access:  "Undefined",
		QoS:     "5-r-c",
		Opex:    "e",
		Point:   Point{Lat: 38.889, Lon: -77.035, HAE: 12.5, CE: 9.9, LE: 4.5},
		Detail:  `<contact callsign="RANGER"/><custom attr="1">text</custom>`,
	}
}

func requireEventsEqual(t *testing.T, want, got Event) {
	t.Helper()

	if !want.Time.Equal(got.Time) || !want.Start.Equal(got.Start) || !want.Stale.Equal(got.Stale) {
		t.Fatalf("timestamps differ: want %v/%v/%v got %v/%v/%v",
			want.Time, want.Start, want.Stale, got.Time, got.Start, got.Stale)
	}

	want.Time, got.Time = time.Time{}, time.Time{}
	want.Start, got.Start = time.Time{}, time.Time{}
	want.Stale, got.Stale = time.Time{}, time.Time{}
	if want != got {
		t.Fatalf("events differ:\nwant %+v\ngot  %+v", want, got)
	}
}

func TestRoundTripAllFormats(t *testing.T) {
	t.Parallel()

	original := sampleEvent()
	for _, format := range Formats() {
		encoded, err := Encode(original, format)
		if err != nil {
			t.Fatalf("Encode(%s) error: %v", format, err)
		}

		decoded, err := Decode(encoded, format)
		if err != nil {
			t.Fatalf("Decode(%s) error: %v", format, err)
		}

		requireEventsEqual(t, original, decoded)
	}
}

func TestCrossFormatConversionIsLossless(t *testing.T) {
	t.Parallel()

	original := sampleEvent()
	formats := Formats()

	// Walk every ordered pair of formats: encode in a, decode, encode in b,
	// decode, and require the event to survive unchanged.
	for _, a := range formats {
		for _, b := range formats {
			viaA, err := Encode(original, a)
			if err != nil {
				t.Fatalf("Encode(%s) error: %v", a, err)
			}
			evtA, err := Decode(viaA, a)
			if err != nil {
				t.Fatalf("Decode(%s) error: %v", a, err)
			}
			viaB, err := Encode(evtA, b)
			if err != nil {
				t.Fatalf("Encode(%s) error: %v", b, err)
			}
			evtB, err := Decode(viaB, b)
			if err != nil {
				t.Fatalf("Decode(%s) error: %v", b, err)
			}
			requireEventsEqual(t, original, evtB)
		}
	}
}

func TestDecodeEncodeUnsupportedFormat(t *testing.T) {
	t.Parallel()

	if _, err := Decode([]byte("x"), Format("yaml")); err == nil {
		t.Fatal("expected decode error for unsupported format")
	}
	if _, err := Encode(sampleEvent(), Format("yaml")); err == nil {
		t.Fatal("expected encode error for unsupported format")
	}
}

func TestParseFormat(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in      string
		want    Format
		wantErr bool
	}{
		{"xml", FormatXML, false},
		{" XML ", FormatXML, false},
		{"json", FormatJSON, false},
		{"proto", "", true},
		{"yaml", "", true},
		{"", "", true},
	}

	for _, tc := range cases {
		got, err := ParseFormat(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("ParseFormat(%q): expected error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ParseFormat(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ParseFormat(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

func TestFormatFromContentType(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in      string
		want    Format
		wantErr bool
	}{
		{"", FormatXML, false},
		{"application/xml", FormatXML, false},
		{"text/xml; charset=utf-8", FormatXML, false},
		{"application/json", FormatJSON, false},
		{"application/x-protobuf", "", true},
		{"text/plain", "", true},
		{"not/a;;;valid", "", true},
	}

	for _, tc := range cases {
		got, err := FormatFromContentType(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("FormatFromContentType(%q): expected error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("FormatFromContentType(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("FormatFromContentType(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

func TestFormatContentType(t *testing.T) {
	t.Parallel()

	if got := FormatXML.ContentType(); got != "application/xml" {
		t.Fatalf("xml content type: %s", got)
	}
	if got := FormatJSON.ContentType(); got != "application/json" {
		t.Fatalf("json content type: %s", got)
	}
}

func TestDetectFormat(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   []byte
		want Format
	}{
		{[]byte(`<event/>`), FormatXML},
		{[]byte("  \r\n\t<event/>"), FormatXML},
		{[]byte(`{"uid":"x"}`), FormatJSON},
		{[]byte("\n {"), FormatJSON},
		{[]byte{0x12, 0x04}, FormatXML},
		{nil, FormatXML},
	}

	for _, tc := range cases {
		if got := DetectFormat(tc.in); got != tc.want {
			t.Fatalf("DetectFormat(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}
