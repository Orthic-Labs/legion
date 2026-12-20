package audit

import (
	"regexp"
	"strings"
	"text/scanner"
	"unicode"
)

// Recover the lexical binding checks from p11d_quality. Only consider direct
// receivers. Quoted examples and comments are opaque to the token walk.
type redisToken struct {
	word   string
	offset int
}
type redisRange struct{ start, end int }
type redisBinding struct {
	redisRange
	name   string
	client bool
}

func redisReceivers(source string, constructors [][]int) map[int]bool {
	var s scanner.Scanner
	s.Init(strings.NewReader(source))
	s.Error = func(*scanner.Scanner, string) {} // JS strings need not be Go rune literals.
	s.IsIdentRune = func(r rune, i int) bool {
		return r == '$' || r == '_' || unicode.IsLetter(r) || i > 0 && unicode.IsDigit(r)
	}
	var tokens []redisToken
	var stack []int
	pair := map[int]int{}
	at := map[int]int{}
	for s.Scan() != scanner.EOF {
		i := len(tokens)
		t := s.TokenText()
		tokens = append(tokens, redisToken{t, s.Offset})
		at[s.Offset] = i
		switch t {
		case "(", "{", "[":
			stack = append(stack, i)
		case ")", "}", "]":
			if len(stack) > 0 {
				j := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if tokens[j].word+t == "()" || tokens[j].word+t == "{}" || tokens[j].word+t == "[]" {
					pair[i] = j
					pair[j] = i
				}
			}
		}
	}
	n := len(tokens)
	w := func(i int) string {
		if i < 0 || i >= n {
			return ""
		}
		return tokens[i].word
	}
	types := map[string]bool{}
	ctor := map[int]bool{}
	for _, m := range constructors {
		if i, ok := at[m[2]]; ok {
			ctor[i] = true
		}
	}
	var functions, blocks []redisRange
	var bindings []redisBinding
	for i, t := range tokens {
		if t.word == "{" && pair[i] > i {
			blocks = append(blocks, redisRange{i, pair[i]})
		}
		if t.word != "from" {
			continue
		}
		lib := strings.Trim(w(i+1), "'\"")
		if lib != "redis" && lib != "ioredis" {
			continue
		}
		if w(i-2) == "import" || w(i-3) == "import" && w(i-2) == "type" {
			types[w(i-1)] = true
		}
		if w(i-1) != "}" {
			continue
		}
		j, ok := pair[i-1]
		if !ok || !(w(j-1) == "import" || w(j-2) == "import" && w(j-1) == "type" || w(j-1) == "," && w(j-3) == "import") {
			continue
		}
		for j++; j < i-1; j++ {
			switch w(j) {
			case "RedisClientType", "RedisClusterType", "Redis", "RedisClient":
				if w(j-1) == "as" {
					continue
				}
				if w(j+1) == "as" {
					j += 2
				}
				types[w(j)] = true
			}
		}
	}
	// End an expression-bodied arrow at the enclosing argument or statement.
	endExpr := func(j int) int {
		for ; j < n; j++ {
			switch w(j) {
			case ",", ";", ")", "}", "]":
				return j
			case "(", "{", "[":
				if pair[j] > j {
					j = pair[j]
				}
			}
		}
		return n
	}
	for i, t := range tokens {
		var first, last, body int
		switch {
		case t.word == "function":
			p := i + 1
			if w(p) == "*" {
				p++
			}
			if w(p) != "(" {
				p++
			}
			if w(p) != "(" || pair[p] <= p {
				continue
			}
			first, last = p+1, pair[p]
			body = last + 1
			if w(body) == ":" {
				for body++; body < n && w(body) != ";"; body++ {
					if w(body) == "{" {
						if pair[body] <= body {
							break
						}
						next := w(pair[body] + 1)
						if next != "{" && next != ">" && next != "|" && next != "&" {
							break
						}
						body = pair[body]
					}
				}
			}
			if w(body) != "{" {
				continue
			}
		case t.word == "=" && w(i+1) == ">":
			first, last, body = i-1, i, i+2
			if w(i-1) == ")" {
				p, ok := pair[i-1]
				if !ok {
					continue
				}
				first, last = p+1, i-1
			}
		default:
			continue
		}
		span := redisRange{body, 0}
		if w(body) == "{" {
			span.end = pair[body]
		} else {
			span.end = endExpr(body)
		}
		if span.end <= body {
			continue
		}
		functions = append(functions, span)
		depth := 0
		for j := first; j < last; j++ {
			if depth == 0 && (j == first || w(j-1) == ",") {
				colon := j + 1
				if w(colon) == "?" {
					colon++
				}
				end := colon + 2
				if w(end) == "<" {
					level := 1
					for end++; end < last && level > 0; end++ {
						switch w(end) {
						case "<":
							level++
						case ">":
							level--
						}
					}
				}
				client := w(colon) == ":" && types[w(colon+1)] && (end == last || w(end) == ",")
				bindings = append(bindings, redisBinding{span, w(j), client})
			}
			switch w(j) {
			case "<", "(", "[", "{":
				depth++
			case ">", ")", "]", "}":
				if depth > 0 {
					depth--
				}
			}
		}
	}
	enclosing := func(i int, ranges []redisRange) redisRange {
		best := redisRange{-1, n}
		for _, r := range ranges {
			if r.start < i && i < r.end && r.start > best.start {
				best = r
			}
		}
		return best
	}
	for i, t := range tokens {
		decl := w(i - 1)
		if decl != "var" && decl != "let" && decl != "const" && !ctor[i] {
			continue
		}
		r := enclosing(i, blocks)
		if decl == "var" {
			r = enclosing(i, functions)
			for _, b := range bindings {
				if b.name == t.word && b.redisRange == r {
					r.start = i
					break
				}
			}
		} else if w(i-2) == "(" && (w(i-3) == "for" || w(i-3) == "await" && w(i-4) == "for") && pair[i-2] > i {
			body := pair[i-2] + 1
			r = redisRange{i - 2, pair[body]}
			if w(body) != "{" {
				r.end = endExpr(body)
			}
		} else if ctor[i] {
			r.start = i
		}
		bindings = append(bindings, redisBinding{r, t.word, ctor[i] || w(i+1) == ":" && types[w(i+2)]})
	}
	out := map[int]bool{}
	for i, t := range tokens {
		if w(i-1) == "." || w(i+1) != "." || w(i+2) != "set" && w(i+2) != "hset" {
			continue
		}
		best := -2
		for _, b := range bindings {
			if b.name == t.word && b.start <= i && i < b.end && b.start >= best {
				best = b.start
				out[t.offset] = b.client
			}
		}
	}
	return out
}

// A dynamic expression, duplicate or spread can override an apparent TTL.
func redisPositiveTTL(options string) bool {
	if strings.Contains(options, "...") || strings.Contains(options, "**") {
		return false
	}
	options = strings.TrimSpace(options)
	if strings.HasPrefix(options, "{") && strings.HasSuffix(options, "}") {
		options = options[1 : len(options)-1]
	}
	keys := redisTTLKey.FindAllStringIndex(options, -1)
	if len(keys) != 1 {
		return false
	}
	value, _, _ := strings.Cut(options[keys[0][1]:], ",")
	return redisTTLLiteral.MatchString(strings.TrimSpace(value))
}

var redisTTLKey = regexp.MustCompile(`(?i)(?:^|,)\s*(?:['"](?:EX|PX|EXAT|PXAT)['"]|(?:EX|PX|EXAT|PXAT))\s*[:,=]`)
var redisTTLLiteral = regexp.MustCompile(`^[1-9](?:_?[0-9])*$`)
