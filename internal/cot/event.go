package cot

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Point is the CoT geolocation with error ellipse values.
type Point struct {
	Lat float64
	Lon float64
	HAE float64
	CE  float64
	LE  float64
}

// Event is the normalized CoT envelope used inside SAO.
//
// Detail holds the raw inner XML of the <detail> element verbatim so that
// vendor extensions survive decode/encode round-trips in every format.
type Event struct {
	Version string
	UID     string
	Type    string
	How     string
	Time    time.Time
	Start   time.Time
	Stale   time.Time
	Access  string
	QoS     string
	Opex    string
	Point   Point
	Detail  string
}

// DefaultVersion is the CoT schema version SAO emits when none is set.
const DefaultVersion = "2.0"

func (e *Event) validate() error {
	if strings.TrimSpace(e.UID) == "" {
		return fmt.Errorf("cot uid is required")
	}
	if strings.TrimSpace(e.Type) == "" {
		return fmt.Errorf("cot type is required")
	}
	if e.Detail != "" {
		if err := validateDetailXML(e.Detail); err != nil {
			return fmt.Errorf("cot detail is not well-formed xml: %w", err)
		}
	}
	return nil
}

// validateDetailXML guards cross-format safety: JSON payloads carry detail
// as an opaque string, and a malformed or escaping one would corrupt the
// XML encoding of the event. Beyond well-formedness, the detail must stay
// strictly inside its wrapper element — a payload like
// "</detail><point .../><detail>" balances as a token stream but would
// splice injected elements next to <detail> and override real event data.
func validateDetailXML(detail string) error {
	decoder := xml.NewDecoder(strings.NewReader("<detail>" + detail + "</detail>"))
	depth := 0
	for {
		// The loop always terminates at the wrapper's close tag or on a
		// syntax error; the appended "</detail>" makes plain EOF impossible.
		tok, err := decoder.Token()
		if err != nil {
			return err
		}

		switch tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
			if depth == 0 {
				// The wrapper just closed; nothing may follow it.
				if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
					return fmt.Errorf("detail content escapes the <detail> element")
				}
				return nil
			}
		}
	}
}

func (e *Event) applyDefaults() {
	if strings.TrimSpace(e.Version) == "" {
		e.Version = DefaultVersion
	}
}
