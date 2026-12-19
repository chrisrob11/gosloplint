package notify

import "example.com/mod/bus"

func Title(e bus.Event) string {
	payload, ok := e.Payload.(map[string]any)
	if !ok {
		return ""
	}
	title, _ := payload["title"].(string)
	return title
}
