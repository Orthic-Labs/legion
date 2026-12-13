package council

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

var (
	cardHeadingRE = regexp.MustCompile(`(?m)^## (.+?)\s*$`)
	sectionRE     = regexp.MustCompile(`(?m)^=== ([A-Z ]+) ===$`)
	lensLineRE    = regexp.MustCompile(`^LENS: (\S+)`)
)

// ExtractCard is extract_card: the role card whose "## Role" heading matches
// role, up to the next heading, or false when there is none.
func ExtractCard(domainText, role string) (string, bool) {
	wanted := strings.ToLower(strings.TrimSpace(role))
	matches := cardHeadingRE.FindAllStringSubmatchIndex(domainText, -1)
	for i, m := range matches {
		title := domainText[m[2]:m[3]]
		if strings.ToLower(strings.TrimSpace(title)) != wanted {
			continue
		}
		end := len(domainText)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		return strings.TrimSpace(domainText[m[0]:end]), true
	}
	return "", false
}

// BuildSeatPayload is build_seat_payload: the five fenced blocks a seat reads.
func BuildSeatPayload(instructions, lens, packetText, stanceText, cardText, rubricText string) string {
	blocks := []struct{ name, body string }{
		{"SEAT INSTRUCTIONS", strings.TrimSpace(instructions)},
		{"PACKET", strings.TrimSpace(packetText)},
		{"STANCE", "LENS: " + lens + "\n\n" + strings.TrimSpace(stanceText)},
		{"ROLE CARD", strings.TrimSpace(cardText)},
		{"RUBRIC", strings.TrimSpace(rubricText)},
	}
	parts := make([]string, len(blocks))
	for i, b := range blocks {
		parts[i] = "=== " + b.name + " ===\n" + b.body
	}
	return strings.Join(parts, "\n\n") + "\n"
}

// payloadSections is payload_sections: each "=== NAME ===" block body, trimmed,
// grouped by name in the order found.
func payloadSections(payload string) map[string][]string {
	found := map[string][]string{}
	matches := sectionRE.FindAllStringSubmatchIndex(payload, -1)
	for i, m := range matches {
		name := payload[m[2]:m[3]]
		end := len(payload)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		found[name] = append(found[name], strings.TrimSpace(payload[m[1]:end]))
	}
	return found
}

func firstSection(sections map[string][]string, name string) string {
	if list := sections[name]; len(list) > 0 {
		return list[0]
	}
	return ""
}

func payloadLens(sections map[string][]string) (string, bool) {
	m := lensLineRE.FindStringSubmatch(firstSection(sections, "STANCE"))
	if m == nil {
		return "", false
	}
	return m[1], true
}

// CheckIsolation is check_isolation: the defects that break the blindness of a
// set of seat payloads. Every payload needs one of each section and its own
// lens, all payloads need one identical packet with no seat or record fields,
// and no payload may name another seat's lens.
func CheckIsolation(payloads []string) []string {
	errs := &errList{}
	if len(payloads) < 2 {
		errs.add("isolation needs at least two seat payloads")
	}
	parsed := make([]map[string][]string, len(payloads))
	for i, p := range payloads {
		parsed[i] = payloadSections(p)
	}
	lenses := make([]string, len(payloads))
	packets := map[string]bool{}
	for index, sections := range parsed {
		name := fmt.Sprintf("payload %d", index+1)
		for _, section := range payloadSectionNames {
			if count := len(sections[section]); count != 1 {
				errs.add("%s has %d %s sections", name, count, section)
			}
		}
		lens, ok := payloadLens(sections)
		if !ok {
			errs.add("%s names no lens", name)
		} else {
			for _, seen := range lenses[:index] {
				if seen == lens {
					errs.add("%s repeats lens %s", name, lens)
					break
				}
			}
		}
		lenses[index] = lens
		packet := firstSection(sections, "PACKET")
		packets[packet] = true
		if v, err := pyjson.Parse([]byte(packet)); err == nil {
			if body, isObj := v.(*pyjson.Object); isObj {
				var leaked []string
				for _, k := range recordOnlyKeys {
					if body.Has(k) {
						leaked = append(leaked, k)
					}
				}
				if len(leaked) > 0 {
					errs.add("%s packet carries seat or record fields %s", name, strings.Join(leaked, ","))
				}
			}
		}
	}
	if len(packets) > 1 {
		errs.add("seat payloads do not share one identical packet")
	}
	for index, payload := range payloads {
		for otherIndex, other := range lenses {
			if otherIndex != index && other != "" && strings.Contains(payload, other) {
				errs.add("payload %d mentions the lens of payload %d", index+1, otherIndex+1)
			}
		}
		packet := firstSection(parsed[index], "PACKET")
		for _, marker := range []string{"requirement_trace", "framing_check", "top_concern"} {
			if strings.Contains(packet, marker) {
				errs.add("payload %d packet carries a seat reply field %s", index+1, marker)
			}
		}
	}
	return errs.items
}
