package cot

import (
	"fmt"
	"mime"
	"strings"
)

// Format identifies a CoT wire encoding.
type Format string

// Supported CoT wire encodings.
const (
	FormatXML  Format = "xml"
	FormatJSON Format = "json"
)

// Formats lists every supported encoding.
func Formats() []Format {
	return []Format{FormatXML, FormatJSON}
}

// ParseFormat converts a config or user supplied string to a Format.
func ParseFormat(s string) (Format, error) {
	switch Format(strings.ToLower(strings.TrimSpace(s))) {
	case FormatXML:
		return FormatXML, nil
	case FormatJSON:
		return FormatJSON, nil
	default:
		return "", fmt.Errorf("unsupported cot format %q (want xml or json)", s)
	}
}

// FormatFromContentType maps an HTTP Content-Type to a Format.
// An empty content type defaults to XML for compatibility with existing
// publishers.
func FormatFromContentType(contentType string) (Format, error) {
	contentType = strings.TrimSpace(contentType)
	if contentType == "" {
		return FormatXML, nil
	}

	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return "", fmt.Errorf("parse content type %q: %w", contentType, err)
	}

	switch mediaType {
	case "application/xml", "text/xml":
		return FormatXML, nil
	case "application/json":
		return FormatJSON, nil
	default:
		return "", fmt.Errorf("unsupported content type %q", mediaType)
	}
}

// ContentType returns the canonical HTTP Content-Type for a Format.
func (f Format) ContentType() string {
	if f == FormatJSON {
		return "application/json"
	}
	return "application/xml"
}

// DetectFormat guesses the encoding of a raw CoT payload.
func DetectFormat(data []byte) Format {
	for _, b := range data {
		switch b {
		case ' ', '\t', '\r', '\n':
			continue
		case '{':
			return FormatJSON
		}
		break
	}
	return FormatXML
}

// Decode parses a CoT payload in the given format into a normalized Event.
func Decode(data []byte, format Format) (Event, error) {
	switch format {
	case FormatXML:
		return DecodeXML(data)
	case FormatJSON:
		return DecodeJSON(data)
	default:
		return Event{}, fmt.Errorf("unsupported cot format %q", format)
	}
}

// Encode serializes an Event in the given format.
func Encode(evt Event, format Format) ([]byte, error) {
	switch format {
	case FormatXML:
		return EncodeXML(evt)
	case FormatJSON:
		return EncodeJSON(evt)
	default:
		return nil, fmt.Errorf("unsupported cot format %q", format)
	}
}
