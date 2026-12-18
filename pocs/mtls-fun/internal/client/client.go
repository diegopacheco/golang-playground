package client

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/api"
	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/logx"
)

type Client struct {
	http    *http.Client
	baseURL string
}

func New(baseURL string, tlsConfig *tls.Config, timeout time.Duration) *Client {
	return &Client{
		http:    &http.Client{Timeout: timeout, Transport: &http.Transport{TLSClientConfig: tlsConfig, ForceAttemptHTTP2: true}},
		baseURL: baseURL,
	}
}

func (c *Client) Hello(ctx context.Context) (api.Greeting, error) {
	var g api.Greeting
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/hello", nil)
	if err != nil {
		return g, fmt.Errorf("build request: %w", err)
	}
	if id := logx.From(ctx).CorrelationID; id != "" {
		req.Header.Set(logx.Header, id)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return g, fmt.Errorf("get /hello: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return g, fmt.Errorf("get /hello: status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&g); err != nil {
		return g, fmt.Errorf("decode greeting: %w", err)
	}
	return g, nil
}

func (c *Client) Close() {
	c.http.CloseIdleConnections()
}
