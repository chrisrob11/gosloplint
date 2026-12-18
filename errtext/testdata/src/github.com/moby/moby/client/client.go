package client

// Client stands in for the Docker client.
type Client struct{}

func New() (*Client, error) { return &Client{}, nil }

func (*Client) Ping() error { return nil }
