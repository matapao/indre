package event

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDecodeAndWrite(t *testing.T) {
	in := `{"specversion":"1.0","type":"webapps.room.send","source":"/apps/zirbel/","id":"7",` +
		`"to":"3","channel":23,"loud":true,"data":{ "say" : "<b>&</b>", "n": [1, 2.50] }}`
	e, err := Decode([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if e.ID != "7" || e.Source != "/apps/zirbel/" || e.Type != "webapps.room.send" {
		t.Fatalf("attributes: %+v", e)
	}
	if to, _ := e.Text("to"); to != "3" {
		t.Fatalf("to = %q", to)
	}
	if ch, _ := e.Text("channel"); ch != "23" {
		t.Fatalf("channel = %q", ch)
	}
	if loud, _ := e.Text("loud"); loud != "true" {
		t.Fatalf("loud = %q", loud)
	}
	if _, ok := e.Text("from"); ok {
		t.Fatal("an absent extension has a value")
	}
	const data = `{ "say" : "<b>&</b>", "n": [1, 2.50] }`
	if string(e.Data) != data {
		t.Fatalf("data changed: %s", e.Data)
	}
	out, err := e.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"specversion":"1.0","id":"7","source":"/apps/zirbel/","type":"webapps.room.send",` +
		`"channel":23,"loud":true,"to":"3","data":` + data + `}`
	if string(out) != want {
		t.Fatalf("wrote\n%s\nwant\n%s", out, want)
	}
	// json.Marshal compacts what a Marshaler writes and escapes HTML in it.
	var compact, escaped bytes.Buffer
	_ = json.Compact(&compact, []byte(want))
	json.HTMLEscape(&escaped, compact.Bytes())
	if viaJSON, err := json.Marshal(e); err != nil || !bytes.Equal(viaJSON, escaped.Bytes()) {
		t.Fatalf("json.Marshal wrote %s", viaJSON)
	}
	var again Event
	if err := json.Unmarshal(out, &again); err != nil || string(again.Data) != data {
		t.Fatalf("read back: %v %s", err, again.Data)
	}
}

func TestOptionalAttributes(t *testing.T) {
	when := time.Date(2026, 12, 21, 10, 0, 0, 5, time.FixedZone("", 3600))
	e := Event{ID: "a", Source: "urn:x", Type: "t", Subject: "document", DataSchema: "https://example.invalid/s", Time: when}
	if err := e.SetData(map[string]string{"html": "<p>"}); err != nil {
		t.Fatal(err)
	}
	if err := e.SetExtension("from", "x1"); err != nil {
		t.Fatal(err)
	}
	b, err := e.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"specversion":"1.0","id":"a","source":"urn:x","type":"t","subject":"document",` +
		`"datacontenttype":"application/json","dataschema":"https://example.invalid/s",` +
		`"time":"2026-12-21T09:00:00.000000005Z","from":"x1","data":{"html":"\u003cp\u003e"}}`
	if string(b) != want {
		t.Fatalf("wrote\n%s\nwant\n%s", b, want)
	}
	back, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if !back.Time.Equal(when) || back.Subject != "document" || back.DataContentType != JSON || back.DataSchema != e.DataSchema {
		t.Fatalf("read back %+v", back)
	}
}

func TestBase64(t *testing.T) {
	b, err := json.Marshal(Event{ID: "a", Source: "/s", Type: "t", DataBase64: []byte{0, 1, 0xff}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(b, []byte(`"data_base64":"AAH/"}`)) {
		t.Fatalf("wrote %s", b)
	}
	e, err := Decode(b)
	if err != nil || !bytes.Equal(e.DataBase64, []byte{0, 1, 0xff}) || e.Data != nil {
		t.Fatalf("read %v %+v", err, e)
	}
}

func TestNull(t *testing.T) {
	e, err := Decode([]byte(`{"specversion":"1.0","id":"1","source":"/s","type":"t","to":null,"subject":null,"data":null}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := e.Extensions["to"]; ok || e.Subject != "" {
		t.Fatalf("a null attribute is set: %+v", e)
	}
	if string(e.Data) != "null" {
		t.Fatalf("null data is %q", e.Data)
	}
}

func TestRejects(t *testing.T) {
	const head = `"specversion":"1.0","id":"1","source":"/s","type":"t"`
	for _, in := range []string{
		``,
		`[]`,
		`"x"`,
		`{` + head + `}{}`,
		`{` + head + `,}`,
		`{"id":"1","source":"/s","type":"t"}`,
		`{"specversion":"0.3","id":"1","source":"/s","type":"t"}`,
		`{"specversion":1.0,"id":"1","source":"/s","type":"t"}`,
		`{"specversion":"1.0","source":"/s","type":"t"}`,
		`{"specversion":"1.0","id":"","source":"/s","type":"t"}`,
		`{"specversion":"1.0","id":"1","type":"t"}`,
		`{"specversion":"1.0","id":"1","source":"/s"}`,
		`{"specversion":"1.0","id":7,"source":"/s","type":"t"}`,
		`{"specversion":"1.0","id":"1","source":"/100%","type":"t"}`,
		`{` + head + `,"id":"2"}`,
		`{` + head + `,"to":"1","to":"2"}`,
		`{` + head + `,"To":"1"}`,
		`{` + head + `,"To":null}`,
		`{` + head + `,"in-reply-to":"1"}`,
		`{` + head + `,"to":1.5}`,
		`{` + head + `,"to":1e2}`,
		`{` + head + `,"to":2147483648}`,
		`{` + head + `,"to":{"n":1}}`,
		`{` + head + `,"to":["1"]}`,
		`{` + head + `,"time":"yesterday"}`,
		`{` + head + `,"time":"9999-12-31T23:59:59-01:00"}`, // the year 10000, in UTC
		`{` + head + `,"time":"0000-01-01T00:00:00+01:00"}`,
		`{` + head + `,"dataschema":"/relative"}`,
		`{` + head + `,"data_base64":"!!"}`,
		`{` + head + `,"data":1,"data_base64":"AA=="}`,
		`{` + head + `,"subject":7}`,
		"{" + head + `,"data":"` + "\xff" + `"}`, // not UTF-8, which no text frame may carry
		"{" + head + `,"to":"` + "\xc3" + `"}`,
		"{" + head + `,"data":{"` + "\xed\xa0\x80" + `":1}}`,
	} {
		if _, err := Decode([]byte(in)); err == nil {
			t.Errorf("accepted %s", in)
		}
	}
	if _, err := Decode([]byte(`{` + head + `,"abcdefghijklmnopqrstuvwxyz":-2147483648}`)); err != nil {
		t.Errorf("a long name and the least integer: %v", err)
	}
}

func TestWriteRejects(t *testing.T) {
	for _, e := range []Event{
		{Source: "/s", Type: "t"},
		{ID: "1", Type: "t"},
		{ID: "1", Source: "/s"},
		{ID: "1", Source: "/s", Type: "t", Data: json.RawMessage(`{`)},
		{ID: "1", Source: "/s", Type: "t", Data: json.RawMessage(`1`), DataBase64: []byte{1}},
		{ID: "1", Source: "/s", Type: "t", Extensions: map[string]json.RawMessage{"Up": json.RawMessage(`1`)}},
		{ID: "1", Source: "/s", Type: "t", Extensions: map[string]json.RawMessage{"n": json.RawMessage(`1.5`)}},
		{ID: "1", Source: "/s", Type: "t", Extensions: map[string]json.RawMessage{"id": json.RawMessage(`"2"`)}},
		{ID: "1", Source: "/s", Type: "t", Extensions: map[string]json.RawMessage{"to": json.RawMessage("\"\xff\"")}},
		{ID: "1", Source: "/s", Type: "t", Data: json.RawMessage("\"\xff\"")},
		{ID: "1", Source: "/100%", Type: "t"},
		{ID: "1", Source: "/s", Type: "t", DataSchema: "/relative"},
		{ID: "1", Source: "/s", Type: "t", Time: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)},
	} {
		if b, err := json.Marshal(e); err == nil {
			t.Errorf("wrote %s", b)
		}
	}
}

func TestExtensions(t *testing.T) {
	var e Event
	for name, v := range map[string]any{"s": "x", "b": false, "n": -4} {
		if err := e.SetExtension(name, v); err != nil {
			t.Fatal(err)
		}
	}
	if s, _ := e.Text("s"); s != "x" {
		t.Fatal(s)
	}
	if b, _ := e.Text("b"); b != "false" {
		t.Fatal(b)
	}
	if n, _ := e.Text("n"); n != "-4" {
		t.Fatal(n)
	}
	for name, v := range map[string]any{"Up": "x", "n": 1 << 40, "f": 1.5, "m": map[string]int{}, "id": "2", "specversion": "2", "time": nil} {
		if e.SetExtension(name, v) == nil {
			t.Errorf("set %s to %v", name, v)
		}
	}
	if err := e.SetExtension("s", nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.Text("s"); ok {
		t.Fatal("nil left the extension")
	}
}

func TestClone(t *testing.T) {
	e := Event{ID: "1", Source: "/s", Type: "t", Data: json.RawMessage(`[1]`), DataBase64: []byte{1}}
	if err := e.SetExtension("to", "3"); err != nil {
		t.Fatal(err)
	}
	c := e.Clone()
	c.Data[1] = '2'
	c.DataBase64[0] = 2
	c.Extensions["to"][1] = '4'
	if err := c.SetExtension("from", 1); err != nil {
		t.Fatal(err)
	}
	if string(e.Data) != `[1]` || e.DataBase64[0] != 1 || string(e.Extensions["to"]) != `"3"` || len(e.Extensions) != 1 {
		t.Fatalf("the clone shares with the original: %+v", e)
	}
	if strings.Contains(string(c.Data), "1") {
		t.Fatal("the clone didn't change")
	}
}

// What Decode takes, MarshalJSON writes, and Decode reads back the same.
func FuzzDecode(f *testing.F) {
	f.Add([]byte(`{"specversion":"1.0","id":"1","source":"/s","type":"t","to":"3","channel":2,"data":{"a":[1, 2]}}`))
	f.Add([]byte(`{"specversion":"1.0","id":"1","source":"urn:x","type":"t","time":"2026-12-21T10:00:00+01:00","data_base64":"AAH/"}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		e, err := Decode(b)
		if err != nil {
			return
		}
		out, err := e.MarshalJSON()
		if err != nil {
			t.Fatalf("read %s and can't write it: %v", b, err)
		}
		back, err := Decode(out)
		if err != nil {
			t.Fatalf("wrote %s and can't read it: %v", out, err)
		}
		again, err := back.MarshalJSON()
		if err != nil || !bytes.Equal(out, again) || !bytes.Equal(back.Data, e.Data) || !back.Time.Equal(e.Time) {
			t.Fatalf("round trip changed\n%s\n%s", out, again)
		}
	})
}
