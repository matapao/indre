package transport

import (
	"io"
	"strconv"

	"github.com/nats-io/nats.go"
)

// Only an offer and matching reply enable flow control. The open payload and
// response stay byte-for-byte compatible with a peer that ignores headers.
const (
	flowHeader  = "Indre-Flow"
	flowVersion = "1"
	seqHeader   = "Indre-Seq"
	ackHeader   = "Indre-Ack"
	credits     = 16 // 512 KiB at most outstanding in each direction
	// unread is how much an end without flow control may have waiting to be
	// read. It can't be told to wait, so more ends the stream.
	unread = 4 << 20
)

// held is what a waiting message takes, its own bookkeeping too.
func held(data []byte) int { return len(data) + 256 }

func offer() nats.Header { return nats.Header{flowHeader: {flowVersion}} }

func offered(m *nats.Msg) bool {
	return len(m.Header[flowHeader]) == 1 && m.Header.Get(flowHeader) == flowVersion
}

type window struct {
	sent, acked    uint64
	received, read uint64
	owe            bool // the open's first bytes consume no credit
}

// Each direction has independent sequence numbers starting at 1. An empty
// sequenced message is FIN. Sequence zero resets a damaged stream.
//
// What this end is sent on is the reply subject of all it sends but a reset.
// Nobody replies: when the peer is gone, the hub says there that nobody
// received the message, which ends the stream.
func (c *conn) publish(key string, num uint64, data []byte) error {
	m := numbered(c.out, key, num, data)
	m.Reply = c.in.Subject
	return c.nc.PublishMsg(m)
}

func numbered(subject, key string, num uint64, data []byte) *nats.Msg {
	return &nats.Msg{Subject: subject, Header: nats.Header{key: {strconv.FormatUint(num, 10)}}, Data: data}
}

// resetStream ends a stream at the peer subscribed to subject: sequence zero,
// which an older peer reads as the end of what it is sent.
func resetStream(nc *nats.Conn, subject string) {
	_ = nc.PublishMsg(numbered(subject, seqHeader, 0, nil))
}

func (c *conn) send(data []byte) error {
	if c.flow == nil {
		return c.nc.PublishRequest(c.out, c.in.Subject, data)
	}
	c.flow.sent++
	return c.publish(seqHeader, c.flow.sent, data)
}

func (c *conn) accept(m *nats.Msg) error {
	if m.Header.Get(seqHeader) == "0" {
		return io.ErrUnexpectedEOF // a reset, on a stream without flow control too
	}
	if f := c.flow; f != nil {
		if len(m.Header[ackHeader]) == 1 && len(m.Header[seqHeader]) == 0 && len(m.Data) == 0 &&
			f.acked < f.sent && m.Header.Get(ackHeader) == strconv.FormatUint(f.acked+1, 10) {
			f.acked++
			c.changed.Broadcast()
			return nil
		}
		if len(m.Header[seqHeader]) != 1 || len(m.Header[ackHeader]) != 0 ||
			m.Header.Get(seqHeader) != strconv.FormatUint(f.received+1, 10) || len(m.Data) > chunk ||
			len(m.Data) > 0 && f.received-f.read >= credits {
			c.reset()
			return io.ErrUnexpectedEOF
		}
		f.received++
	}
	if len(m.Data) == 0 {
		return io.EOF
	}
	c.waiting += held(m.Data)
	if c.flow == nil && c.waiting > unread {
		c.reset()
		return io.ErrUnexpectedEOF
	}
	c.queue = append(c.queue, m.Data)
	c.changed.Broadcast()
	return nil
}
