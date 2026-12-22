package legioncli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	plugininstall "github.com/bogusyogi/rightkit/plugin-install"
)

const (
	skillListingKey      = "skillListingBudgetFraction"
	skillListingFraction = 0.05
	skillListingDefault  = 0.01
	skillListingRecord   = "claude-skill-listing.json"
	skillListingHost     = "claude-code"
)

type skillListingMember struct {
	key   string
	value json.RawMessage
}

type skillListingNote struct {
	Set      float64  `json:"set"`
	Previous *float64 `json:"previous"`
	File     string   `json:"file"`
}

func skillListingRead(raw []byte) ([]skillListingMember, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	var members []skillListingMember
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, errors.New("not a JSON object")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		members = append(members, skillListingMember{key, value})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("text after the JSON object")
	}
	return members, nil
}

func skillListingWrite(members []skillListingMember) ([]byte, error) {
	if len(members) == 0 {
		return []byte("{}\n"), nil
	}
	var out bytes.Buffer
	out.WriteString("{\n")
	for i, m := range members {
		key, err := json.Marshal(m.key)
		if err != nil {
			return nil, err
		}
		out.WriteString("  ")
		out.Write(key)
		out.WriteString(": ")
		if err := json.Indent(&out, bytes.TrimSpace(m.value), "  ", "  "); err != nil {
			return nil, err
		}
		if i < len(members)-1 {
			out.WriteString(",")
		}
		out.WriteString("\n")
	}
	out.WriteString("}\n")
	return out.Bytes(), nil
}

func skillListingSave(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp := path + ".legion-tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func skillListingNumber(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func skillListingStep(home, configDir, hostOp string, confirm bool) plugininstall.HostStep {
	settings := filepath.Join(configDir, "settings.json")
	record := filepath.Join(home, ".legion", skillListingRecord)
	step := plugininstall.HostStep{Host: skillListingHost, Kind: "edit", File: settings, Status: "skipped"}
	raw, err := os.ReadFile(settings)
	if err != nil && !os.IsNotExist(err) {
		step.Detail = "skill listing budget left alone: " + err.Error()
		return step
	}
	members, err := skillListingRead(raw)
	if err != nil {
		step.Detail = "skill listing budget left alone: settings.json is " + err.Error()
		return step
	}
	at := -1
	current := skillListingDefault
	stated := false
	for i, m := range members {
		if m.key != skillListingKey {
			continue
		}
		value, err := strconv.ParseFloat(string(bytes.TrimSpace(m.value)), 64)
		if err != nil {
			step.Detail = "skill listing budget left alone: " + skillListingKey + " is not a number"
			return step
		}
		at, current, stated = i, value, true
	}
	apply := func(next []skillListingMember, detail string, after func() error) plugininstall.HostStep {
		step.Detail = detail
		if !confirm {
			step.Status = "planned"
			return step
		}
		data, err := skillListingWrite(next)
		if err == nil {
			err = skillListingSave(settings, data)
		}
		if err == nil {
			err = after()
		}
		if err != nil {
			step.Status = "tolerated"
			step.Detail = "skill listing budget not changed: " + err.Error()
			return step
		}
		step.Status = "ok"
		return step
	}
	if hostOp == plugininstall.OpUninstall {
		noteRaw, err := os.ReadFile(record)
		if err != nil {
			step.Detail = "skill listing budget was not set by Legion; left alone"
			return step
		}
		var note skillListingNote
		if json.Unmarshal(noteRaw, &note) != nil || !stated || current != note.Set {
			step.Detail = "skill listing budget was changed since Legion set it; left alone"
			if confirm {
				os.Remove(record)
			}
			return step
		}
		next := append([]skillListingMember{}, members[:at]...)
		detail := fmt.Sprintf("skill listing budget: back from %s to the default, which Legion had raised", skillListingNumber(current))
		if note.Previous != nil {
			next = append(next, skillListingMember{skillListingKey, json.RawMessage(skillListingNumber(*note.Previous))})
			detail = fmt.Sprintf("skill listing budget: back from %s to %s, as it was before Legion", skillListingNumber(current), skillListingNumber(*note.Previous))
		}
		next = append(next, members[at+1:]...)
		return apply(next, detail, func() error { return os.Remove(record) })
	}
	if current >= skillListingFraction {
		step.Detail = fmt.Sprintf("skill listing budget is %s already; left alone", skillListingNumber(current))
		return step
	}
	next := append([]skillListingMember{}, members...)
	value := json.RawMessage(skillListingNumber(skillListingFraction))
	note := skillListingNote{Set: skillListingFraction, File: settings}
	from := skillListingNumber(skillListingDefault) + " (the default)"
	if stated {
		next[at].value = value
		previous := current
		note.Previous = &previous
		from = skillListingNumber(current)
	} else {
		next = append(next, skillListingMember{skillListingKey, value})
	}
	detail := fmt.Sprintf("skill listing budget: raised from %s to %s of the context window. Claude Code cuts every skill description once the list of skills passes this budget, and Legion adds its skills to that list.", from, skillListingNumber(skillListingFraction))
	return apply(next, detail, func() error {
		data, err := json.MarshalIndent(note, "", "  ")
		if err != nil {
			return err
		}
		return skillListingSave(record, append(data, '\n'))
	})
}
