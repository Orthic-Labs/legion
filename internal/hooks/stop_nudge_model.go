package hooks

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The stop nudge's judge: a logistic regression over hashed words and letter
// groups of a reply's end and of the user's latest message, taught on labelled
// endings of real chats. It holds no list of phrases. When it judges badly,
// label more endings and run `legion-dev train-stop-nudge`; edit nothing here.

const (
	nudgeBits   = 18
	nudgeMagic  = "LNM1"
	nudgeHeader = len(nudgeMagic) + 8
	// NudgePush is the score from which an ending is pushed on.
	NudgePush = 0.5
)

//go:embed stop_nudge_model.bin
var nudgeModel string

// NudgeExample is one labelled ending. Push says that the agent should have
// carried on instead of handing back.
type NudgeExample struct {
	Chat  string `json:"chat"`
	User  string `json:"user"`
	Final string `json:"final"`
	Push  bool   `json:"push"`
}

type nudgeFeature struct {
	at    int
	value float64
}

func nudgeHash(s string) int {
	h := uint32(2166136261)
	for i := range len(s) {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return int((h ^ h>>nudgeBits) & (1<<nudgeBits - 1))
}

// nudgeTokens are the words, numbers (as 0) and telling punctuation of a text.
func nudgeTokens(text string) (out []string) {
	word, digits := strings.Builder{}, false
	flush := func() {
		if word.Len() > 0 {
			out = append(out, word.String())
			word.Reset()
		}
	}
	for _, c := range text {
		if c >= 'a' && c <= 'z' || c == '\'' {
			word.WriteRune(c)
			digits = false
			continue
		}
		flush()
		if c >= '0' && c <= '9' {
			if !digits {
				out = append(out, "0")
			}
			digits = true
			continue
		}
		digits = false
		if strings.ContainsRune("?!*:", c) {
			out = append(out, string(c))
		}
	}
	flush()
	return out
}

func nudgeSentences(text string) (out []string) {
	start := 0
	add := func(end int) {
		if s := strings.TrimSpace(text[start:end]); s != "" {
			out = append(out, s)
		}
		start = end
	}
	for i := range len(text) {
		c := text[i]
		if c == '\n' || strings.IndexByte(".!?:", c) >= 0 && i+1 < len(text) && (text[i+1] == ' ' || text[i+1] == '\n') {
			add(i + 1)
		}
	}
	add(len(text))
	return out
}

func nudgeLastRunes(s string, n int) string {
	r := []rune(s)
	return string(r[max(0, len(r)-n):])
}

func nudgeNormal(s string, n int) string {
	return strings.NewReplacer("’", "'", "\r\n", "\n").Replace(strings.ToLower(nudgeLastRunes(s, n)))
}

// nudgeFeatures describes an ending: words of its last 700 characters, of its
// last paragraph and last two sentences, letter groups of the last paragraph,
// and words of the user's message.
func nudgeFeatures(user, final string) []nudgeFeature {
	sum := map[int]float64{}
	add := func(keys []string, weight float64) {
		at := map[int]bool{}
		for _, key := range keys {
			at[nudgeHash(key)] = true
		}
		for i := range at {
			sum[i] += weight / math.Sqrt(float64(len(at)))
		}
	}
	words := func(tag, text string, n int, weight float64) {
		tokens := nudgeTokens(text)
		var keys []string
		for k := 1; k <= n; k++ {
			for i := 0; i+k <= len(tokens); i++ {
				keys = append(keys, tag+strconv.Itoa(k)+strings.Join(tokens[i:i+k], " "))
			}
		}
		add(keys, weight)
	}
	final = nudgeNormal(final, 700)
	last, end, before := "", "", ""
	if parts := nudgeParagraphs(final, 1); len(parts) > 0 {
		last = parts[0]
	}
	if s := nudgeSentences(last); len(s) > 0 {
		end = s[len(s)-1]
		if len(s) > 1 {
			before = s[len(s)-2]
		}
	}
	words("a", final, 2, 1)
	words("p", last, 3, 1)
	words("e", end, 3, 1)
	words("b", before, 2, 1)
	words("u", nudgeNormal(user, 300), 2, .7)
	var letters []string
	for _, word := range strings.Fields(last) {
		r := []rune(" " + word + " ")
		for k := 3; k <= 5; k++ {
			for i := 0; i+k <= len(r); i++ {
				letters = append(letters, "c"+string(r[i:i+k]))
			}
		}
	}
	add(letters, 1)
	asks := func(s string) string {
		if strings.Contains(s, "?") {
			return "1"
		}
		return "0"
	}
	add([]string{"q" + asks(last) + asks(end)}, 1)
	out := make([]nudgeFeature, 0, len(sum))
	for at, value := range sum {
		out = append(out, nudgeFeature{at, value})
	}
	slices.SortFunc(out, func(a, b nudgeFeature) int { return a.at - b.at })
	return out
}

func nudgeSigmoid(z float64) float64 { return 1 / (1 + math.Exp(-max(-30, min(30, z)))) }

// NudgeScore is how sure the built-in model is that an ending should be pushed
// on, from 0 to 1.
func NudgeScore(user, final string) float64 { return NudgeScoreWith(nudgeModel, user, final) }

// NudgeScoreWith scores with a given model file. An unusable model never nudges.
func NudgeScoreWith(model, user, final string) float64 {
	if len(model) != nudgeHeader+1<<nudgeBits || !strings.HasPrefix(model, nudgeMagic) {
		return 0
	}
	head := []byte(model[len(nudgeMagic):nudgeHeader])
	bias := float64(math.Float32frombits(binary.LittleEndian.Uint32(head)))
	scale := float64(math.Float32frombits(binary.LittleEndian.Uint32(head[4:])))
	z := 0.0
	for _, f := range nudgeFeatures(user, final) {
		z += float64(int8(model[nudgeHeader+f.at])) * f.value
	}
	return nudgeSigmoid(bias + z*scale)
}

// TrainNudge teaches a model on labelled endings and returns its file. The same
// examples in the same order always give the same file.
func TrainNudge(examples []NudgeExample) ([]byte, error) {
	const (
		rounds = 10
		decay  = 3e-4
		rate   = .1
	)
	push := 0
	features := make([][]nudgeFeature, len(examples))
	for i, e := range examples {
		features[i] = nudgeFeatures(e.User, e.Final)
		if e.Push {
			push++
		}
	}
	if push == 0 || push == len(examples) {
		return nil, errors.New("the labels need endings of both kinds")
	}
	weights, seen := make([]float64, 1<<nudgeBits), make([]float64, 1<<nudgeBits)
	for i := range seen {
		seen[i] = 1e-2
	}
	bias, biasSeen := 0.0, 1e-2
	type turn struct{ key, i int }
	order := make([]turn, len(examples))
	for round := range rounds {
		for i := range order {
			order[i] = turn{nudgeHash(strconv.Itoa(round) + " " + strconv.Itoa(i)), i}
		}
		slices.SortFunc(order, func(a, b turn) int {
			if a.key != b.key {
				return a.key - b.key
			}
			return a.i - b.i
		})
		for _, t := range order {
			z := bias
			for _, f := range features[t.i] {
				z += weights[f.at] * f.value
			}
			miss := nudgeSigmoid(z)
			if examples[t.i].Push {
				miss--
			}
			for _, f := range features[t.i] {
				step := miss*f.value + decay*weights[f.at]
				seen[f.at] += step * step
				weights[f.at] -= rate * step / math.Sqrt(seen[f.at])
			}
			biasSeen += miss * miss
			bias -= rate * miss / math.Sqrt(biasSeen)
		}
	}
	top := 0.0
	for _, w := range weights {
		top = max(top, math.Abs(w))
	}
	scale := top / 127
	out := append([]byte(nudgeMagic), make([]byte, 8, 8+len(weights))...)
	binary.LittleEndian.PutUint32(out[len(nudgeMagic):], math.Float32bits(float32(bias)))
	binary.LittleEndian.PutUint32(out[len(nudgeMagic)+4:], math.Float32bits(float32(scale)))
	for _, w := range weights {
		out = append(out, byte(int8(math.Round(w/scale))))
	}
	return out, nil
}
