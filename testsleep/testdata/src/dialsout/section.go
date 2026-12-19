// Package dialsout is code that reaches the network unless given a fake.
package dialsout

import (
	"context"
	"net/http"
)

// Section applies a node's settings. A nil Metadata means the real service.
type Section struct {
	Metadata func(ctx context.Context) (string, error)
}

// Apply runs until ctx ends.
func (s Section) Apply(ctx context.Context) error {
	fetch := s.Metadata
	if fetch == nil {
		fetch = fetchMetadata
	}
	_, err := fetch(ctx)
	return err
}

func fetchMetadata(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://169.254.169.254/", nil)
	if err != nil {
		return "", err
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return "", err
	}
	return resp.Status, resp.Body.Close()
}
