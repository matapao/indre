// Package event is one CloudEvent in its JSON format, CloudEvents 1.0: its
// context attributes, its extensions and its data. Decoding is strict, and
// data passes through as the bytes that came.
package event

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"time"
)

// Version is the only CloudEvents version an event is in.
const Version = "1.0"

// JSON is the content type of data that is JSON.
const JSON = "application/json"

// Event is a CloudEvent. ID, Source and Type are required; the other
// attributes are optional, and unset when empty or zero.
type Event struct {
	ID, Source, Type string
	Subject          string
	DataContentType  string
	DataSchema       string
	Time             time.Time
	// Extensions are the other attributes, each by its name, as JSON: a
	// string, an integer or a boolean, as it was spelled.
	Extensions map[string]json.RawMessage
	// Data is JSON, as its bytes, or DataBase64 bytes of any kind: at most
	// one of them.
	Data       json.RawMessage
	DataBase64 []byte
}

// ErrNotEvent is what Decode returns for what isn't a JSON object at all.
var ErrNotEvent = errors.New("not a CloudEvent in JSON")

// Decode reads one event: a JSON object whose every member appears once,
// with the attributes CloudEvents 1.0 names, each of its type, and extensions
// named in lower-case letters and digits, each a string, an integer in 32
// bits or a boolean. An attribute that is null is unset; data that is null is
// the JSON null.
func Decode(b []byte) (Event, error) {
	var e Event
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return e, ErrNotEvent
	}
	seen := map[string]bool{}
	version := ""
	for d.More() {
		t, err := d.Token()
		if err != nil {
			return e, ErrNotEvent
		}
		name, _ := t.(string)
		var raw json.RawMessage
		if err := d.Decode(&raw); err != nil {
			return e, ErrNotEvent
		}
		if seen[name] {
			return e, fmt.Errorf("%q appears twice", name)
		}
		seen[name] = true
		if string(raw) == "null" && name != "data" {
			if name != "data_base64" && !validName(name) { // an extension's name, as set checks one with a value
				return e, fmt.Errorf("%q isn't an attribute's name", name)
			}
			continue
		}
		if err := e.set(name, raw, &version); err != nil {
			return e, err
		}
	}
	if _, err := d.Token(); err != nil {
		return e, ErrNotEvent
	}
	if _, err := d.Token(); err != io.EOF {
		return e, ErrNotEvent
	}
	switch {
	case version != Version:
		return e, errors.New("specversion must be " + Version)
	case e.ID == "" || e.Source == "" || e.Type == "":
		return e, errors.New("id, source and type are required")
	case e.Data != nil && e.DataBase64 != nil:
		return e, errors.New("data or data_base64, not both")
	}
	return e, nil
}

// set sets the member name, raw and not null. raw is Decode's own: a
// json.RawMessage decoded is a copy.
func (e *Event) set(name string, raw json.RawMessage, version *string) error {
	text := func(to *string) error {
		if json.Unmarshal(raw, to) != nil || raw[0] != '"' {
			return fmt.Errorf("%s must be a string", name)
		}
		return nil
	}
	switch name {
	case "specversion":
		return text(version)
	case "id":
		return text(&e.ID)
	case "source":
		if err := text(&e.Source); err != nil {
			return err
		}
		if !Reference(e.Source) {
			return errors.New("source must be a URI reference")
		}
	case "type":
		return text(&e.Type)
	case "subject":
		return text(&e.Subject)
	case "datacontenttype":
		return text(&e.DataContentType)
	case "dataschema":
		if err := text(&e.DataSchema); err != nil {
			return err
		}
		if u, err := url.Parse(e.DataSchema); err != nil || !u.IsAbs() {
			return errors.New("dataschema must be an absolute URI")
		}
	case "time":
		var s string
		if err := text(&s); err != nil {
			return err
		}
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return errors.New("time must be RFC 3339")
		}
		e.Time = t
	case "data":
		e.Data = raw
	case "data_base64":
		var s string
		if err := text(&s); err != nil {
			return err
		}
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return errors.New("data_base64 must be base64")
		}
		e.DataBase64 = b
	default:
		if !validName(name) {
			return fmt.Errorf("%q isn't an attribute's name", name)
		}
		if !validValue(raw) {
			return fmt.Errorf("%s must be a string, an integer or a boolean", name)
		}
		if e.Extensions == nil {
			e.Extensions = map[string]json.RawMessage{}
		}
		e.Extensions[name] = raw
	}
	return nil
}

// Reference says whether s is a URI reference, as a source must be.
func Reference(s string) bool {
	_, err := url.Parse(s)
	return s != "" && err == nil
}

// validName says whether name may name an extension.
func validName(name string) bool {
	if name == "" || name == "data" || name == "data_base64" {
		return false
	}
	for _, c := range []byte(name) {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// validValue says whether raw, valid JSON, is a string, a boolean, or an
// integer in 32 bits with no fraction or exponent.
func validValue(raw json.RawMessage) bool {
	switch {
	case raw[0] == '"' || string(raw) == "true" || string(raw) == "false":
		return true
	case bytes.ContainsAny(raw, ".eE"):
		return false
	}
	_, err := strconv.ParseInt(string(raw), 10, 32)
	return err == nil
}

// UnmarshalJSON is Decode.
func (e *Event) UnmarshalJSON(b []byte) error {
	d, err := Decode(b)
	if err != nil {
		return err
	}
	*e = d
	return nil
}

// MarshalJSON writes the event, its extensions in the order of their names,
// and its data as its bytes.
func (e Event) MarshalJSON() ([]byte, error) {
	if e.ID == "" || e.Source == "" || e.Type == "" {
		return nil, errors.New("id, source and type are required")
	}
	if e.Data != nil && (e.DataBase64 != nil || !json.Valid(e.Data)) {
		return nil, errors.New("data must be JSON, and alone")
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	member := func(name string, value any) {
		if b.Len() == 0 {
			b.WriteByte('{')
		} else {
			b.WriteByte(',')
		}
		_ = enc.Encode(name)
		b.Truncate(b.Len() - 1) // the encoder's newline
		b.WriteByte(':')
		if raw, ok := value.(json.RawMessage); ok {
			b.Write(raw)
			return
		}
		_ = enc.Encode(value)
		b.Truncate(b.Len() - 1)
	}
	member("specversion", Version)
	member("id", e.ID)
	member("source", e.Source)
	member("type", e.Type)
	if e.Subject != "" {
		member("subject", e.Subject)
	}
	if e.DataContentType != "" {
		member("datacontenttype", e.DataContentType)
	}
	if e.DataSchema != "" {
		member("dataschema", e.DataSchema)
	}
	if !e.Time.IsZero() {
		member("time", e.Time.UTC().Format(time.RFC3339Nano))
	}
	for _, name := range slices.Sorted(maps.Keys(e.Extensions)) {
		raw := e.Extensions[name]
		if !validName(name) || !json.Valid(raw) || !validValue(raw) {
			return nil, fmt.Errorf("extension %q: a string, an integer or a boolean", name)
		}
		member(name, raw)
	}
	switch {
	case e.Data != nil:
		member("data", e.Data)
	case e.DataBase64 != nil:
		member("data_base64", base64.StdEncoding.EncodeToString(e.DataBase64))
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// SetData makes v, marshalled, the event's data, as JSON.
func (e *Event) SetData(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	e.Data, e.DataBase64, e.DataContentType = b, nil, JSON
	return nil
}

// Text is the extension name's value as text: a string's content, or an
// integer's or a boolean's spelling.
func (e Event) Text(name string) (string, bool) {
	raw, ok := e.Extensions[name]
	if !ok {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s, true
	}
	return string(raw), true
}

// SetExtension sets the extension name to v, a string, an int or a bool,
// or unsets it for nil.
func (e *Event) SetExtension(name string, v any) error {
	if !validName(name) {
		return fmt.Errorf("%q isn't an attribute's name", name)
	}
	if v == nil {
		delete(e.Extensions, name)
		return nil
	}
	var raw json.RawMessage
	switch v := v.(type) {
	case string:
		raw, _ = json.Marshal(v)
	case bool:
		raw, _ = json.Marshal(v)
	case int:
		raw = strconv.AppendInt(nil, int64(v), 10)
	default:
		return fmt.Errorf("%s: a string, an int or a bool", name)
	}
	if !validValue(raw) {
		return fmt.Errorf("%s: out of range", name)
	}
	if e.Extensions == nil {
		e.Extensions = map[string]json.RawMessage{}
	}
	e.Extensions[name] = raw
	return nil
}

// Clone is a copy of e that shares nothing with it.
func (e Event) Clone() Event {
	out := e
	out.Extensions = nil
	for name, raw := range e.Extensions {
		if out.Extensions == nil {
			out.Extensions = make(map[string]json.RawMessage, len(e.Extensions))
		}
		out.Extensions[name] = slices.Clone(raw)
	}
	out.Data, out.DataBase64 = slices.Clone(e.Data), slices.Clone(e.DataBase64)
	return out
}
