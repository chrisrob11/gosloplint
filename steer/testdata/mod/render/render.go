package render

func Label(v any) string {
	m, _ := v.(map[string]any)
	s, _ := m["label"].(string)
	return s
}
