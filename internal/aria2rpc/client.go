package aria2rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const (
	defaultMaxResponseBytes = 8 << 20
	maxErrorMessageBytes = 1024
)

type Config struct {
	URL        string
	Secret     string
	HTTPClient *http.Client
	MaxBytes   int64
}

type Client struct {
	url      string
	secret   string
	http     *http.Client
	maxBytes int64
	nextID   atomic.Uint64
}

type rpcRequest struct {
	JSONRPC string        `json:"jsonrpc"`
	ID      uint64        `json:"id"`
	Method  string        `json:"method"`
	Params  []interface{} `json:"params"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *RPCError       `json:"error"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("aria2 RPC error %d: %s", e.Code, truncateMessage(e.Message))
}

func New(cfg Config) (*Client, error) {
	url := strings.TrimSpace(cfg.URL)
	if url == "" {
		url = "http://127.0.0.1:6800/jsonrpc"
	}
	parsedURL, err := neturl.Parse(url)
	if err != nil || parsedURL.Host == "" ||
		(parsedURL.Scheme != "http" && parsedURL.Scheme != "https") ||
		parsedURL.User != nil || parsedURL.Fragment != "" {
		return nil, errors.New("RPC URL must be a valid http(s) URL without userinfo or fragment")
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	} else {
		// Copy rather than mutate a caller-owned client.
		clientCopy := *client
		client = &clientCopy
	}
	// Do not follow redirects: RPC secrets are carried in the POST body.
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	maxBytes := cfg.MaxBytes
	if maxBytes == int64(^uint64(0)>>1) {
		return nil, errors.New("RPC maximum response size is too large")
	}
	if maxBytes <= 0 {
		maxBytes = defaultMaxResponseBytes
	}
	return &Client{url: url, secret: cfg.Secret, http: client, maxBytes: maxBytes}, nil
}

func (c *Client) call(ctx context.Context, method string, params []interface{}, result interface{}) error {
	id := c.nextID.Add(1)
	if c.secret != "" {
		params = append([]interface{}{"token:" + c.secret}, params...)
	}
	reqBody, err := json.Marshal(rpcRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params})
	if err != nil {
		return fmt.Errorf("encode RPC request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(reqBody))
	if err != nil {
		return fmt.Errorf("create RPC request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("send aria2 RPC request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if err != nil {
		return fmt.Errorf("read aria2 RPC response: %w", err)
	}
	if int64(len(body)) > c.maxBytes {
		return fmt.Errorf("aria2 RPC response exceeds %d bytes", c.maxBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("aria2 RPC HTTP status %s: %s", resp.Status, truncateMessage(strings.TrimSpace(string(body))))
	}
	var envelope rpcResponse
	if err := json.Unmarshal(body, &envelope); err != nil {
		return fmt.Errorf("decode aria2 RPC response: %w", err)
	}
	if envelope.JSONRPC != "2.0" {
		return fmt.Errorf("unexpected JSON-RPC version %q", envelope.JSONRPC)
	}
	var responseID uint64
	if err := json.Unmarshal(envelope.ID, &responseID); err != nil || responseID != id {
		return fmt.Errorf("aria2 RPC response ID mismatch: got %s, want %d", string(envelope.ID), id)
	}
	if envelope.Error != nil {
		return envelope.Error
	}
	if len(envelope.Result) == 0 || string(envelope.Result) == "null" {
		return errors.New("aria2 RPC response has no result")
	}
	if err := json.Unmarshal(envelope.Result, result); err != nil {
		return fmt.Errorf("decode aria2 RPC result: %w", err)
	}
	return nil
}

func truncateMessage(message string) string {
	if len(message) <= maxErrorMessageBytes {
		return message
	}
	end := maxErrorMessageBytes
	for end > 0 && !utf8.ValidString(message[:end]) {
		end--
	}
	return message[:end] + "…"
}

func (c *Client) TellActive(ctx context.Context) ([]Download, error) {
	var result []Download
	err := c.call(ctx, "aria2.tellActive", []interface{}{[]string{}}, &result)
	return result, err
}

func (c *Client) TellWaiting(ctx context.Context, offset, num int) ([]Download, error) {
	if offset < 0 || num < 0 {
		return nil, errors.New("waiting offset and count must not be negative")
	}
	var result []Download
	err := c.call(ctx, "aria2.tellWaiting", []interface{}{offset, num, []string{}}, &result)
	return result, err
}

func (c *Client) GetPeers(ctx context.Context, gid string) ([]Peer, error) {
	if strings.TrimSpace(gid) == "" {
		return nil, errors.New("GID must not be empty")
	}
	var result []Peer
	err := c.call(ctx, "aria2.getPeers", []interface{}{gid}, &result)
	return result, err
}
