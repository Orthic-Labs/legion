package council

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

// sseAccumulator is SseAccumulator: it turns a server-sent event stream of chat
// completion chunks into the answer text, the reasoning text and the stream
// state.
type sseAccumulator struct {
	pending      []byte
	content      string
	reasoning    string
	finishReason string
	hasFinish    bool
	model        string
	hasModel     bool
	streamError  string
	hasError     bool
	done         bool
	skipped      int64
}

// push adds bytes and reports whether the text grew.
func (a *sseAccumulator) push(data []byte) bool {
	before := len(a.content) + len(a.reasoning)
	a.pending = append(a.pending, data...)
	for {
		pos := -1
		for i, b := range a.pending {
			if b == '\n' {
				pos = i
				break
			}
		}
		if pos < 0 {
			break
		}
		line := append([]byte(nil), a.pending[:pos+1]...)
		a.pending = a.pending[pos+1:]
		a.line(line)
	}
	return len(a.content)+len(a.reasoning) > before
}

// finish handles a last line that has no newline.
func (a *sseAccumulator) finish() {
	if len(a.pending) > 0 {
		line := a.pending
		a.pending = nil
		a.line(line)
	}
}

func (a *sseAccumulator) line(raw []byte) {
	text := strings.TrimSpace(strings.ToValidUTF8(string(raw), "�"))
	if !strings.HasPrefix(text, "data:") {
		return
	}
	payload := strings.TrimSpace(text[5:])
	if payload == "[DONE]" {
		a.done = true
		return
	}
	v, err := pyjson.Parse([]byte(payload))
	if err != nil {
		a.skipped++
		return
	}
	chunk, ok := v.(*pyjson.Object)
	if !ok {
		a.skipped++
		return
	}
	if m, isStr := chunk.Value("model").(string); isStr {
		a.model, a.hasModel = m, true
	}
	if chunk.Value("error") != nil {
		message := "stream error"
		if eo, isObj := chunk.Value("error").(*pyjson.Object); isObj {
			if s, isStr := eo.Value("message").(string); isStr {
				message = s
			}
		}
		a.streamError, a.hasError = runePrefix(message, 300), true
	}
	choices, isList := chunk.Value("choices").([]any)
	if !isList {
		return
	}
	for _, c := range choices {
		choice, isObj := c.(*pyjson.Object)
		if !isObj {
			continue
		}
		if delta, isDelta := choice.Value("delta").(*pyjson.Object); isDelta {
			if s, isStr := delta.Value("content").(string); isStr {
				a.content += s
			}
			part, isPart := delta.Value("reasoning_content").(string)
			if !isPart {
				part, isPart = delta.Value("reasoning").(string)
			}
			if isPart {
				a.reasoning += part
			}
		}
		if s, isStr := choice.Value("finish_reason").(string); isStr {
			a.finishReason, a.hasFinish = s, true
		}
	}
}

func runePrefix(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// redact removes the key from a message and cuts it to 600 characters.
func redact(text, key string) string {
	if key != "" {
		text = strings.ReplaceAll(text, key, "[redacted]")
	}
	return runePrefix(text, 600)
}

// ResolveKey is resolve_key: NIM_API_KEY or NVIDIA_API_KEY from the
// environment, else the operating system credential store.
func (d *Deps) resolveKey() string {
	for _, name := range []string{nimKeyName, nimAltKey} {
		v, _ := d.lookup(name)
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return d.credential(nimKeyName)
}

// nimOutcome is NimOutcome: what a stream produced.
type nimOutcome struct {
	acc        sseAccumulator
	httpStatus int
	hasStatus  bool
	err        string
	firstToken float64
	hasFirst   bool
}

type nimOptions struct {
	model       string
	maxTokens   int64
	timeoutSecs int64
	effort      string
}

func (d *Deps) nimURL() string {
	if d.NIMURL != "" {
		return d.NIMURL
	}
	return "https://" + nimHost + nimPath
}

// streamNim is stream_nim: one streaming chat completion request. It records
// what it reads in out and never returns an error.
func (d *Deps) streamNim(ctx context.Context, opts nimOptions, key, prompt string, started time.Time, out *nimOutcome) {
	message := pyjson.NewObject()
	message.Set("role", "user")
	message.Set("content", prompt)
	body := pyjson.NewObject()
	body.Set("model", opts.model)
	body.Set("messages", []any{message})
	body.Set("max_tokens", opts.maxTokens)
	body.Set("stream", true)
	if opts.effort != "" {
		body.Set("reasoning_effort", opts.effort)
	}
	timedOut := func() string { return fmt.Sprintf("timeout after %ds", opts.timeoutSecs) }
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.nimURL(), strings.NewReader(pyjson.Dumps(body, pyjson.Default)))
	if err != nil {
		out.err = "request failed: " + redact(err.Error(), key)
		return
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	resp, err := d.http().Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			out.err = timedOut()
		} else {
			out.err = "request failed: " + redact(err.Error(), key)
		}
		return
	}
	defer resp.Body.Close()
	out.httpStatus, out.hasStatus = resp.StatusCode, true
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(resp.Body)
		text := strings.ToValidUTF8(string(raw), "�")
		out.err = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, redact(text, key))
		return
	}
	buf := make([]byte, 8192)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if out.acc.push(buf[:n]) && !out.hasFirst {
				out.firstToken, out.hasFirst = d.now().Sub(started).Seconds(), true
			}
			if out.acc.done {
				break
			}
		}
		if rerr != nil {
			if !errors.Is(rerr, io.EOF) {
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					out.err = timedOut()
				} else {
					out.err = "stream read failed: " + redact(rerr.Error(), key)
				}
			}
			break
		}
	}
	out.acc.finish()
}

func writeText(path, text string) error {
	return os.WriteFile(path, []byte(text), 0o644)
}

// roundSecs is round(x, 3) for a duration in seconds.
func roundSecs(x float64) float64 {
	r, err := strconv.ParseFloat(strconv.FormatFloat(x, 'f', 3, 64), 64)
	if err != nil || math.IsNaN(r) {
		return x
	}
	return r
}

// runNimSeat is the body of cmd_nim_seat after the arguments are parsed.
func (d *Deps) runNimSeat(opts nimOptions, promptFile, outPath string) int {
	prompt, err := readText(promptFile)
	if err != nil {
		fmt.Fprintf(d.Stderr, "error: cannot read %s: %s\n", promptFile, pyError(err, promptFile))
		return 2
	}
	key := d.resolveKey()
	if key == "" {
		fmt.Fprintf(d.Stderr, "error: %s or %s not found in the environment or the OS credential store\n", nimKeyName, nimAltKey)
		unavailable := pyjson.NewObject()
		unavailable.Set("requestedModel", opts.model)
		unavailable.Set("error", nimKeyName+" unavailable")
		fmt.Fprintln(d.Stdout, pyjson.Dumps(unavailable, pyjson.Default))
		return 2
	}
	started := d.now()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(opts.timeoutSecs)*time.Second)
	defer cancel()
	out := &nimOutcome{}
	d.streamNim(ctx, opts, key, prompt, started, out)
	total := d.now().Sub(started).Seconds()
	acc := &out.acc
	ioError := ""
	reasoningPath := outPath + ".reasoning"
	if acc.reasoning != "" {
		if err := writeText(reasoningPath, acc.reasoning); err != nil {
			ioError = fmt.Sprintf("cannot write %s: %s", reasoningPath, pyError(err, reasoningPath))
		}
	}
	success := out.err == "" && !acc.hasError && strings.TrimSpace(acc.content) != ""
	contentPath := outPath + ".partial"
	if success {
		contentPath = outPath
	}
	if acc.content != "" {
		if err := writeText(contentPath, acc.content); err != nil {
			ioError = fmt.Sprintf("cannot write %s: %s", contentPath, pyError(err, contentPath))
		}
	}
	errText := out.err
	if errText == "" && acc.hasError {
		errText = acc.streamError
	}
	if errText == "" && strings.TrimSpace(acc.content) == "" {
		errText = "empty content"
	}
	if errText == "" {
		errText = ioError
	}
	status := pyjson.NewObject()
	status.Set("requestedModel", opts.model)
	status.Set("reportedModel", optString(acc.model, acc.hasModel))
	status.Set("finishReason", optString(acc.finishReason, acc.hasFinish))
	status.Set("contentChars", int64(utf8.RuneCountInString(acc.content)))
	status.Set("reasoningChars", int64(utf8.RuneCountInString(acc.reasoning)))
	if out.hasFirst {
		status.Set("firstTokenSecs", roundSecs(out.firstToken))
	} else {
		status.Set("firstTokenSecs", nil)
	}
	status.Set("totalSecs", roundSecs(total))
	if out.hasStatus {
		status.Set("httpStatus", int64(out.httpStatus))
	} else {
		status.Set("httpStatus", nil)
	}
	status.Set("skippedLines", acc.skipped)
	if errText != "" {
		status.Set("error", errText)
	}
	fmt.Fprintln(d.Stdout, pyjson.Dumps(status, pyjson.Default))
	if errText == "" {
		return 0
	}
	return 1
}

func optString(s string, ok bool) any {
	if !ok {
		return nil
	}
	return s
}
