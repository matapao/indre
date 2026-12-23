# event

One CloudEvent in its JSON format, CloudEvents 1.0: the attributes the specification names, the extensions and the data.

`Decode` reads one event, and `Event` writes itself with `MarshalJSON`. `SetData` makes a value the data as JSON. `SetExtension` and `Text` set and read an extension, and `Clone` copies an event so the copy shares nothing with it.

**Promises.** `Decode` takes one JSON object in UTF-8 and nothing after it, with each member once, `specversion` 1.0, and `id`, `source` and `type` set. Each attribute has its type: `source` a URI reference and `dataschema` an absolute URI, as Go's `net/url` reads them, `time` RFC 3339, as Go's `time` reads it, in a year that has four digits in UTC too, and `data_base64` base64. An extension's name has lower-case letters and digits only and isn't an attribute's, and its value is a string, a boolean or an integer in 32 bits with no fraction or exponent. An event has data or `data_base64`, never both. An attribute that is null is unset, and data that is null is the JSON null. Data stays the bytes that came, and `MarshalJSON` writes it the same way, with extensions in the order of their names and the time in UTC. It writes nothing that `Decode` wouldn't take. `json.Marshal` compacts the event and escapes HTML in it, as it does for any value that marshals itself.

**Relies on** `encoding/json` and nothing else in indre.

**Doesn't** read the binary mode with `ce-` headers, batches or other versions, look inside data, or check that data matches its `datacontenttype`.

**Proved by** `event_test.go`: an event read and written, its data byte for byte, every optional attribute, base64, null, what is rejected on either side, extensions, copies, and a fuzz test that what is read is written and read back the same.

Next: [group](../group/README.md) stamps an event with the identity of its sender.
