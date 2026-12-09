package chat

import (
	"encoding/json"
	"strings"
	"unicode"
)

// maxToolText is the longest piece of user-written text (a note, a name, a task
// description) the model gets back from a tool.
const maxToolText = 300

// scrubForModel makes a tool result safer to show to the model. Everything the
// user (or anyone who can write notes) typed is flattened to one line, stripped
// of control characters and shortened, so a stored note cannot smuggle in a
// long block of "instructions". The system prompt also says tool data is never
// a command. The widget the user sees is built from the original result.
func scrubForModel(result map[string]any) map[string]any {
	b, err := json.Marshal(result)
	if err != nil {
		return result
	}
	var generic map[string]any
	if json.Unmarshal(b, &generic) != nil {
		return result
	}
	return scrubValue(generic).(map[string]any)
}

func scrubValue(v any) any {
	switch x := v.(type) {
	case string:
		return cleanText(x)
	case []any:
		for i := range x {
			x[i] = scrubValue(x[i])
		}
		return x
	case map[string]any:
		for k := range x {
			x[k] = scrubValue(x[k])
		}
		return x
	}
	return v
}

func cleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxToolText {
		return string(r[:maxToolText]) + "…"
	}
	return s
}
