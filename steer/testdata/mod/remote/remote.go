// Package remote is a client of another transport.
package remote

import "example.com/mod/tools"

type Client struct{}

func New() (*Client, error) { return &Client{}, nil }

func (*Client) Tools() tools.Lister { return nil }
func (*Client) Close() error        { return nil }
