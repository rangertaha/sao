package cot

import "testing"

func FuzzDecodeXML(f *testing.F) {
	f.Add(`<event uid="A" type="t"><point lat="1" lon="2" hae="3" ce="4" le="5"/><detail><a/></detail></event>`)
	f.Add(`<event uid="A" type="t"/>`)
	f.Fuzz(func(t *testing.T, s string) {
		evt, err := DecodeXML([]byte(s))
		if err != nil {
			return
		}
		// A decoded event must re-encode and survive an XML->JSON->XML trip.
		if _, err := EncodeXML(evt); err != nil {
			t.Fatalf("re-encode XML of accepted event failed: %v (in=%q)", err, s)
		}
		j, err := EncodeJSON(evt)
		if err != nil {
			t.Fatalf("JSON encode of accepted event failed: %v (in=%q)", err, s)
		}
		if _, err := DecodeJSON(j); err != nil {
			t.Fatalf("JSON of accepted event failed to decode: %v (in=%q)", err, s)
		}
	})
}

func FuzzDecodeJSON(f *testing.F) {
	f.Add(`{"uid":"A","type":"t","detail":"<a/>"}`)
	f.Fuzz(func(t *testing.T, s string) {
		evt, err := DecodeJSON([]byte(s))
		if err != nil {
			return
		}
		x, err := EncodeXML(evt)
		if err != nil {
			t.Fatalf("XML encode of accepted JSON event failed: %v (in=%q)", err, s)
		}
		// The XML fanout of an accepted event must itself re-decode cleanly:
		// this is the invariant the detail-injection guard protects.
		if _, err := DecodeXML(x); err != nil {
			t.Fatalf("XML fanout did not round-trip: %v (xml=%q in=%q)", err, x, s)
		}
	})
}
