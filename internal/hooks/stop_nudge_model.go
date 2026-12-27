package hooks

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The stop nudge's judge: a logistic regression over hashed words and letter
// groups of a reply's end and of the user's latest message, taught on labelled
// endings of real chats. It weighs three outcomes: push the agent on, leave the
// ending to the user, or the work is done. It holds no list of phrases. When it
// judges badly, label more endings and run `legion-dev train-stop-nudge`; edit
// nothing here.

const (
	nudgeBuckets = 1 << 16
	nudgeLabels  = "PUD"
	nudgeMagic   = "LNM2"
	nudgeHeader  = len(nudgeMagic) + 4*(len(nudgeLabels)+1)
	nudgeSize    = nudgeHeader + len(nudgeLabels)*nudgeBuckets
)

//go:embed stop_nudge_model.bin
var nudgeModel string

var (
	nudgeWord      = regexp.MustCompile(`[\p{L}\p{N}_]+|[?!]`)
	nudgeBreak     = regexp.MustCompile(`\n[\s\v\x{85}\p{Z}]*\n`)
	nudgeSentStart = regexp.MustCompile(`[.!?:][\s\v\x{85}\p{Z}]+`)
)

// NudgeExample is one labelled ending. Label is P when the agent should have
// carried on, U when the ending is the user's to answer and D when the work is
// done. Weight says how far to trust the label; none means 1.
type NudgeExample struct {
	Chat   string  `json:"chat"`
	User   string  `json:"user"`
	Final  string  `json:"final"`
	Label  string  `json:"label"`
	Weight float64 `json:"weight"`
}

// NudgeOdds is how likely an ending should be pushed on, or is the user's.
type NudgeOdds struct{ Push, User float64 }

// Pushes says whether an ending is pushed on: likely enough, and with little
// sign that it is the user's to answer.
func (o NudgeOdds) Pushes() bool { return o.Push >= .5 && o.User < .4 }

type nudgeFeature struct {
	at    int
	value float64
}

func nudgeHash(s string) int { return int(crc32.ChecksumIEEE([]byte(s)) % nudgeBuckets) }

func nudgeLastRunes(s string, n int) string {
	r := []rune(s)
	return string(r[max(0, len(r)-n):])
}

// nudgeFeatures describes an ending: words of its last 1,400 characters, of the
// last 300, of its last paragraph and last sentence, letter groups of the last
// 300 characters, and words of the user's message. Each group weighs the same.
func nudgeFeatures(user, final string) []nudgeFeature {
	sum := map[int]float64{}
	add := func(tag string, keys []string) {
		at := make([]int, len(keys))
		for i, key := range keys {
			at[i] = nudgeHash(tag + "\x00" + key)
		}
		slices.Sort(at)
		var group []nudgeFeature
		square := 0.0
		for i, n := 0, 0; i < len(at); i += n {
			for n = 1; i+n < len(at) && at[i+n] == at[i]; n++ {
			}
			value := 1 + math.Log(float64(n))
			group = append(group, nudgeFeature{at[i], value})
			square += value * value
		}
		for _, f := range group {
			sum[f.at] += f.value / math.Sqrt(square)
		}
	}
	words := func(tag, text string, most int) {
		tokens := nudgeWord.FindAllString(strings.ToLower(text), -1)
		var keys []string
		for k := 1; k <= most; k++ {
			for i := 0; i+k <= len(tokens); i++ {
				keys = append(keys, strings.Join(tokens[i:i+k], " "))
			}
		}
		add(tag, keys)
	}
	final = nudgeLastRunes(final, 1400)
	tail, whole := nudgeLastRunes(final, 300), strings.TrimSpace(final)
	paragraphs, sentence := nudgeBreak.Split(whole, -1), whole
	if ends := nudgeSentStart.FindAllStringIndex(whole, -1); len(ends) > 0 {
		sentence = whole[ends[len(ends)-1][1]:]
	}
	if r := []rune(user); len(r) > 600 {
		user = string(r[:600])
	}
	words("tw", tail, 3)
	var letters []string
	for _, word := range strings.Fields(strings.ToLower(tail)) {
		r := []rune(" " + word + " ")
		for k := 3; k <= 5; k++ {
			for i := 0; i+k <= len(r); i++ {
				letters = append(letters, string(r[i:i+k]))
			}
		}
	}
	add("tc", letters)
	words("lp", nudgeLastRunes(paragraphs[len(paragraphs)-1], 500), 2)
	words("ls", nudgeLastRunes(sentence, 300), 3)
	words("fw", final, 2)
	words("uw", user, 2)
	out := make([]nudgeFeature, 0, len(sum))
	for at, value := range sum {
		out = append(out, nudgeFeature{at, value})
	}
	slices.SortFunc(out, func(a, b nudgeFeature) int { return a.at - b.at })
	return out
}

// nudgeShares turns the three sums into shares of one.
func nudgeShares(z [len(nudgeLabels)]float64) [len(nudgeLabels)]float64 {
	top, all := slices.Max(z[:]), 0.0
	for i := range z {
		z[i] = math.Exp(z[i] - top)
		all += z[i]
	}
	for i := range z {
		z[i] /= all
	}
	return z
}

// NudgeScore judges an ending with the built-in model.
func NudgeScore(user, final string) NudgeOdds { return NudgeScoreWith(nudgeModel, user, final) }

// NudgeScoreWith judges with a given model file. An unusable model never nudges.
func NudgeScoreWith(model, user, final string) NudgeOdds {
	if len(model) != nudgeSize || !strings.HasPrefix(model, nudgeMagic) {
		return NudgeOdds{}
	}
	number := func(i int) float64 {
		return float64(math.Float32frombits(binary.LittleEndian.Uint32([]byte(model[len(nudgeMagic)+4*i:][:4]))))
	}
	features := nudgeFeatures(user, final)
	var z [len(nudgeLabels)]float64
	for c := range z {
		for _, f := range features {
			z[c] += float64(int8(model[nudgeHeader+c*nudgeBuckets+f.at])) * f.value
		}
		z[c] = z[c]*number(len(z)) + number(c)
	}
	z = nudgeShares(z)
	return NudgeOdds{Push: z[0], User: z[1]}
}

// TrainNudge teaches a model on labelled endings and returns its file. The same
// examples in the same order always give the same file.
func TrainNudge(examples []NudgeExample) ([]byte, error) {
	const (
		rounds = 10
		decay  = 3e-4
		rate   = .02
	)
	kinds := map[string]bool{}
	features := make([][]nudgeFeature, len(examples))
	for i, e := range examples {
		if len(e.Label) != 1 || !strings.Contains(nudgeLabels, e.Label) {
			return nil, fmt.Errorf("ending %d has the label %q, not P, U or D", i+1, e.Label)
		}
		kinds[e.Label] = true
		features[i] = nudgeFeatures(e.User, e.Final)
	}
	if !kinds["P"] || len(kinds) < 2 {
		return nil, errors.New("the labels need endings to push on and others")
	}
	var weights, seen [len(nudgeLabels)][]float64
	var bias, biasSeen [len(nudgeLabels)]float64
	for c := range weights {
		weights[c], seen[c], biasSeen[c] = make([]float64, nudgeBuckets), make([]float64, nudgeBuckets), 1e-2
		for i := range seen[c] {
			seen[c][i] = 1e-2
		}
	}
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
			e, z := examples[t.i], bias
			for c := range z {
				for _, f := range features[t.i] {
					z[c] += weights[c][f.at] * f.value
				}
			}
			for c, miss := range nudgeShares(z) {
				if nudgeLabels[c] == e.Label[0] {
					miss--
				}
				if e.Weight > 0 {
					miss *= e.Weight
				}
				for _, f := range features[t.i] {
					step := miss*f.value + decay*weights[c][f.at]
					seen[c][f.at] += step * step
					weights[c][f.at] -= rate * step / math.Sqrt(seen[c][f.at])
				}
				biasSeen[c] += miss * miss
				bias[c] -= rate * miss / math.Sqrt(biasSeen[c])
			}
		}
	}
	top := 0.0
	for _, w := range slices.Concat(weights[:]...) {
		top = max(top, math.Abs(w))
	}
	scale := top / 127
	out := append(make([]byte, 0, nudgeSize), nudgeMagic...)
	for _, v := range append(bias[:], scale) {
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(v)))
	}
	for _, w := range slices.Concat(weights[:]...) {
		out = append(out, byte(int8(math.Round(w/scale))))
	}
	return out, nil
}
