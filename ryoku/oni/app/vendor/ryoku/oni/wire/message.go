package wire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

// Kind tells the four message shapes apart.
type Kind uint8

const (
	KindRequest Kind = iota + 1
	KindEvent
	KindReply
	KindCancel
)

// Message is a Request, an Event, a Reply or a Cancel.
type Message interface {
	Kind() Kind
	MessageID() uint64
}

// TTY is the caller's terminal size.
type TTY struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
}

// Meta carries what the daemon cannot learn from the kernel.
type Meta struct {
	Cwd string   `json:"cwd,omitempty"`
	TTY *TTY     `json:"tty,omitempty"`
	Env []string `json:"env,omitempty"`
	// Remember asks that an ask's prompt joins the recent asks the desktop
	// bar shows. The bar sets it; an ask a harness makes does not.
	Remember bool `json:"remember,omitempty"`
}

// Request asks a server to run one op.
type Request struct {
	ID      uint64          `json:"id"`
	Op      string          `json:"op"`
	Args    json.RawMessage `json:"args,omitempty"`
	Session string          `json:"session,omitempty"`
	Meta    *Meta           `json:"meta,omitempty"`
}

// Event is a part of a running request: progress from the server, or a
// request-side signal such as a terminal resize from the client.
type Event struct {
	ID    uint64          `json:"id"`
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data,omitempty"`
}

// Reply ends a request.
type Reply struct {
	ID     uint64          `json:"id"`
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

// Cancel asks the server to stop the running request.
type Cancel struct {
	ID     uint64 `json:"id"`
	Cancel bool   `json:"cancel"`
}

func (*Request) Kind() Kind          { return KindRequest }
func (*Event) Kind() Kind            { return KindEvent }
func (*Reply) Kind() Kind            { return KindReply }
func (*Cancel) Kind() Kind           { return KindCancel }
func (m *Request) MessageID() uint64 { return m.ID }
func (m *Event) MessageID() uint64   { return m.ID }
func (m *Reply) MessageID() uint64   { return m.ID }
func (m *Cancel) MessageID() uint64  { return m.ID }

// envelope holds every field any message may carry; pointers record which
// were present so the shape can be named without a second parse.
type envelope struct {
	ID      *uint64         `json:"id"`
	Op      *string         `json:"op"`
	Args    json.RawMessage `json:"args"`
	Session *string         `json:"session"`
	Meta    *Meta           `json:"meta"`
	Event   *string         `json:"event"`
	Data    json.RawMessage `json:"data"`
	OK      *bool           `json:"ok"`
	Result  json.RawMessage `json:"result"`
	Error   *Error          `json:"error"`
	Cancel  *bool           `json:"cancel"`
}

func invalid(format string, args ...any) *Error {
	return NewError(CodeInvalid, fmt.Sprintf(format, args...))
}

// DecodeMessage parses one J payload and names its shape. A message whose
// fields belong to more than one shape is refused rather than guessed.
func DecodeMessage(raw []byte) (Message, error) {
	var e envelope
	if err := strictDecode(raw, &e); err != nil {
		return nil, err
	}
	if e.ID == nil {
		return nil, invalid("the message has no id")
	}
	id := *e.ID
	request := e.Op != nil || e.Args != nil || e.Session != nil || e.Meta != nil
	event := e.Event != nil || e.Data != nil
	reply := e.OK != nil || e.Result != nil || e.Error != nil
	cancel := e.Cancel != nil
	shapes := 0
	for _, b := range []bool{request, event, reply, cancel} {
		if b {
			shapes++
		}
	}
	if shapes != 1 {
		return nil, invalid("the message is not exactly one of a request, an event, a reply or a cancel")
	}
	switch {
	case request:
		if e.Op == nil || *e.Op == "" {
			return nil, invalid("the request names no op")
		}
		m := &Request{ID: id, Op: *e.Op, Args: e.Args, Meta: e.Meta}
		if e.Session != nil {
			m.Session = *e.Session
		}
		return m, nil
	case event:
		if e.Event == nil || *e.Event == "" {
			return nil, invalid("the event has no name")
		}
		return &Event{ID: id, Event: *e.Event, Data: e.Data}, nil
	case reply:
		if e.OK == nil {
			return nil, invalid("the reply does not say whether it succeeded")
		}
		if *e.OK {
			if e.Error != nil {
				return nil, invalid("a successful reply carries an error")
			}
			return &Reply{ID: id, OK: true, Result: e.Result}, nil
		}
		if e.Error == nil || !ValidCode(e.Error.Code) {
			return nil, invalid("a failed reply carries no known error code")
		}
		if e.Result != nil {
			return nil, invalid("a failed reply carries a result")
		}
		return &Reply{ID: id, Error: e.Error}, nil
	default:
		if !*e.Cancel {
			return nil, invalid("a cancel must say true")
		}
		return &Cancel{ID: id, Cancel: true}, nil
	}
}

// DecodeArgs decodes the args of a request, the result of a reply or the
// data of an event into v. Unknown fields, trailing data and invalid UTF-8
// are refused; an absent or null value decodes as an empty object.
func DecodeArgs(raw json.RawMessage, v any) error {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		raw = json.RawMessage("{}")
	}
	return strictDecode(raw, v)
}

func strictDecode(raw []byte, v any) error {
	if !utf8.Valid(raw) {
		return invalid("the message is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return invalid("the message does not decode: %v", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return invalid("the message has data after its end")
	}
	return nil
}

// Marshal encodes m. A request is held to its op's cap, anything else to
// MaxMessage, so an oversized message is refused before a byte is sent.
func Marshal(m Message) ([]byte, error) {
	data, err := json.Marshal(m)
	if err != nil {
		return nil, NewError(CodeInvalid, fmt.Sprintf("the message does not encode: %v", err))
	}
	if !utf8.Valid(data) {
		return nil, invalid("the message is not valid UTF-8")
	}
	limit := MaxMessage
	if r, ok := m.(*Request); ok {
		limit = min(RequestCap(r.Op), MaxMessage)
	}
	if len(data) > limit {
		return nil, NewError(CodeTooLarge, fmt.Sprintf("the message is %d bytes, over its limit of %d bytes", len(data), limit))
	}
	return data, nil
}

// Raw encodes v for an args, result or data field; nil stays absent.
func Raw(v any) (json.RawMessage, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case json.RawMessage:
		return x, nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil, NewError(CodeInvalid, fmt.Sprintf("the value does not encode: %v", err))
	}
	return data, nil
}

// NewRequest builds a request for op with args encoded.
func NewRequest(id uint64, op string, args any) (*Request, error) {
	raw, err := Raw(args)
	if err != nil {
		return nil, err
	}
	return &Request{ID: id, Op: op, Args: raw}, nil
}

// NewEvent builds an event for request id.
func NewEvent(id uint64, name string, data any) (*Event, error) {
	raw, err := Raw(data)
	if err != nil {
		return nil, err
	}
	return &Event{ID: id, Event: name, Data: raw}, nil
}

// NewReply builds a successful reply for request id.
func NewReply(id uint64, result any) (*Reply, error) {
	raw, err := Raw(result)
	if err != nil {
		return nil, err
	}
	return &Reply{ID: id, OK: true, Result: raw}, nil
}

// FailReply builds a failed reply for request id. An error that is not an
// *Error becomes an internal error with the same sentence.
func FailReply(id uint64, err error) *Reply {
	var we *Error
	if !errors.As(err, &we) || !ValidCode(we.Code) {
		we = NewError(CodeInternal, err.Error())
	}
	return &Reply{ID: id, Error: we}
}
