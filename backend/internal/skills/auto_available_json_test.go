package skills

import (
	"encoding/json"
	"strings"
)

func jsonMarshal(value any) (string, error) {
	raw, err := json.Marshal(value)
	return string(raw), err
}

func containsJSONKey(raw, fragment string) bool {
	return strings.Contains(raw, fragment)
}
