package repository

import (
	"encoding/json"
)

// helpers برای jsonb
func jsonbStringArray(arr []string) []byte {
	if arr == nil {
		arr = []string{}
	}
	b, _ := json.Marshal(arr)
	return b
}

func jsonbMap(m map[string]any) []byte {
	if m == nil {
		m = map[string]any{}
	}
	b, _ := json.Marshal(m)
	return b
}

func parseStringArray(b []byte) []string {
	if len(b) == 0 {
		return []string{}
	}
	var arr []string
	_ = json.Unmarshal(b, &arr)
	if arr == nil {
		return []string{}
	}
	return arr
}

func parseJSONMap(b []byte) map[string]any {
	if len(b) == 0 {
		return map[string]any{}
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if m == nil {
		return map[string]any{}
	}
	return m
}
