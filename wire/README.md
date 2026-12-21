# wire

Carries many independent streams on one ordered socket. A stream that stands still holds up none of the others.

The protocol is `indre.wires.v1`, the WebSocket subprotocol that `Protocol` names. Each binary message is one frame:

    wire (uvarint) | flags (1 byte) | length (uvarint) | payload

Integers are canonical unsigned base-128, the least significant group first. Wire IDs are 1 to 4294967295 and belong to this socket. A payload is at most 65,536 bytes. The flags exclude each other:

| Flag | Meaning |
| --- | --- |
| 0 | Data, in order. May be empty |
| 1 | Droppable data. A newer one replaces the one before it on the same wire if that is still unsent |
| 2 | End of this direction, without a payload |
| 4 | Error that ends this direction: 1 to 256 bytes of UTF-8 that the peer may see |
| 8 | Credit: one positive uvarint |

Each direction of each wire starts with 65,536 units of credit. A data frame costs its length, and at least 1,024, which bounds empty frames too. A reader gives the units back once it has read the data, and may give several back at once. An end or an error costs nothing and always fits, behind the data already accepted. Wires that are ready take turns, a frame at a time.

Examples, in hex, for wire 300:

    ac 02 00 02 61 62    data "ab"
    ac 02 08 02 80 08    1,024 units back
    ac 02 02 00          end

**Promises.** Frames on a wire arrive in order, and its end comes after all of them. No queue holds more than one window. Anything else ends the session: an overlong number, cut or trailing bytes, an unknown wire or flag, or more than the credit allows.

**Relies on** an ordered, reliable socket whose owner agreed on that subprotocol with the other end, and on one owner that serializes the calls. A wire ID gives no access: the owner passes in the IDs the host has authorized, and an unknown one opens nothing.

**Doesn't** carry credentials, resolve names or open anything. The protocol never changes under this name. A different one gets a new version.

**Proved by** `wire_test.go`: the examples above byte for byte, turns between 300 wires, a stalled wire, the window, invalid frames and a fuzz test of the decoder. ytre tests its page's implementation with the same examples.

Next: [event](../event/README.md) is one message between pages, read strictly.
