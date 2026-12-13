package lgtools

import (
	"io"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

// EventSink records one event for the project, as store.append_event does. The
// store writer belongs to the state lane. A nil sink records nothing.
type EventSink interface {
	Append(kind string, data map[string]any) error
}

// appendEvent records an event when a sink is set.
func appendEvent(sink EventSink, kind string, data map[string]any) error {
	if sink == nil {
		return nil
	}
	return sink.Append(kind, data)
}

// emit writes text the way a Python text-mode stream writes it on this
// platform: LF becomes CRLF on Windows and stays LF elsewhere.
func emit(w io.Writer, text string) {
	_, _ = w.Write(repoctx.WriteText(text))
}
