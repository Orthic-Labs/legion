package browser

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

const maxProtocolMessage = 256 << 20

var errPipeClosed = errors.New("browser: the browser's DevTools pipe closed")

type protocolError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    string `json:"data,omitempty"`
}

func (e *protocolError) Error() string {
	if e.Data != "" {
		return fmt.Sprintf("browser: DevTools error %d: %s (%s)", e.Code, e.Message, e.Data)
	}
	return fmt.Sprintf("browser: DevTools error %d: %s", e.Code, e.Message)
}

type message struct {
	ID        int64           `json:"id,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *protocolError  `json:"error,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
}

type request struct {
	ID        int64  `json:"id"`
	Method    string `json:"method"`
	Params    any    `json:"params,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
}

type subscription struct {
	session string
	methods map[string]bool
	events  chan message
}

type conn struct {
	writer io.WriteCloser
	reader io.ReadCloser

	writeMu sync.Mutex
	nextID  atomic.Int64

	mu      sync.Mutex
	pending map[int64]chan message
	subs    map[*subscription]struct{}

	closed chan struct{}
	last   error
}

func newConn(reader io.ReadCloser, writer io.WriteCloser) *conn {
	c := &conn{
		reader:  reader,
		writer:  writer,
		pending: map[int64]chan message{},
		subs:    map[*subscription]struct{}{},
		closed:  make(chan struct{}),
	}
	go c.readLoop()
	return c
}

func (c *conn) readLoop() {
	buffered := bufio.NewReaderSize(c.reader, 1<<20)
	var failure error
	for {
		raw, err := buffered.ReadBytes(0)
		if err != nil {
			failure = errPipeClosed
			break
		}
		if len(raw) > maxProtocolMessage {
			failure = errors.New("browser: a DevTools message is larger than the allowed size")
			break
		}
		var msg message
		if json.Unmarshal(raw[:len(raw)-1], &msg) != nil {
			continue
		}
		c.dispatch(msg)
	}
	c.mu.Lock()
	c.last = failure
	c.mu.Unlock()
	close(c.closed)
}

func (c *conn) dispatch(msg message) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if msg.ID != 0 && msg.Method == "" {
		if ch, ok := c.pending[msg.ID]; ok {
			delete(c.pending, msg.ID)
			ch <- msg
		}
		return
	}
	for sub := range c.subs {
		if sub.session == msg.SessionID && sub.methods[msg.Method] {
			select {
			case sub.events <- msg:
			default:
			}
		}
	}
}

func (c *conn) subscribe(session string, methods ...string) (*subscription, func()) {
	sub := &subscription{session: session, methods: map[string]bool{}, events: make(chan message, 64)}
	for _, method := range methods {
		sub.methods[method] = true
	}
	c.mu.Lock()
	c.subs[sub] = struct{}{}
	c.mu.Unlock()
	return sub, func() {
		c.mu.Lock()
		delete(c.subs, sub)
		c.mu.Unlock()
	}
}

func (c *conn) failure() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last != nil {
		return c.last
	}
	return errPipeClosed
}

func (c *conn) call(ctx context.Context, session, method string, params, out any) error {
	id := c.nextID.Add(1)
	reply := make(chan message, 1)
	c.mu.Lock()
	c.pending[id] = reply
	c.mu.Unlock()
	forget := func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}
	payload, err := json.Marshal(request{ID: id, Method: method, Params: params, SessionID: session})
	if err != nil {
		forget()
		return err
	}
	c.writeMu.Lock()
	_, err = c.writer.Write(append(payload, 0))
	c.writeMu.Unlock()
	if err != nil {
		forget()
		return fmt.Errorf("%w: %v", errPipeClosed, err)
	}
	select {
	case msg := <-reply:
		return finishCall(msg, out)
	case <-ctx.Done():
		forget()
		return ctx.Err()
	case <-c.closed:
		select {
		case msg := <-reply:
			return finishCall(msg, out)
		default:
		}
		forget()
		return c.failure()
	}
}

func finishCall(msg message, out any) error {
	if msg.Error != nil {
		return msg.Error
	}
	if out == nil || len(msg.Result) == 0 {
		return nil
	}
	return json.Unmarshal(msg.Result, out)
}

func (c *conn) shutdown() {
	c.writer.Close()
	c.reader.Close()
}
