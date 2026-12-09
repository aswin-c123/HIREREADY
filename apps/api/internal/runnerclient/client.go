// Package runnerclient calls the internal code-runner service.
package runnerclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

type Client struct {
	URL  string
	HTTP *http.Client
}

func New(url string) *Client {
	return &Client{URL: url, HTTP: &http.Client{Timeout: 90 * time.Second}}
}

type Request struct {
	Mode        string            `json:"mode"`
	Language    string            `json:"language"`
	Code        string            `json:"code"`
	Spec        json.RawMessage   `json:"spec,omitempty"`
	Inputs      []json.RawMessage `json:"inputs,omitempty"`
	TimeLimitMs int               `json:"time_limit_ms,omitempty"`
	Seed        int64             `json:"seed,omitempty"`
}

// CaseResult is one input's outcome as the harness reports it.
type CaseResult struct {
	Status string          `json:"status"` // ok | tle | runtime_error | mle
	Output json.RawMessage `json:"output,omitempty"`
	Ms     float64         `json:"ms"`
	Error  string          `json:"error,omitempty"`
	Stdout string          `json:"stdout,omitempty"`
}

// ErrBusy means the runner's waiting line is full. It is not a failure: trying again in a few seconds works.
var ErrBusy = errors.New("runner busy")

type Response struct {
	Status  string            `json:"status"` // ok | compile_error | timeout | memory | internal
	Error   string            `json:"error,omitempty"`
	Results []CaseResult      `json:"results,omitempty"`
	Inputs  []json.RawMessage `json:"inputs,omitempty"`
	WallMs  int64             `json:"wall_ms"`
}

func (c *Client) Execute(ctx context.Context, req Request) (Response, error) {
	if req.Language == "" {
		req.Language = "python"
	}
	body, _ := json.Marshal(req)
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/execute", bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	hr.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(hr)
	if err != nil {
		return Response{}, fmt.Errorf("runner unreachable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusServiceUnavailable {
		return Response{}, ErrBusy
	}
	if resp.StatusCode != http.StatusOK {
		return Response{}, fmt.Errorf("runner returned %d", resp.StatusCode)
	}
	var out Response
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return Response{}, fmt.Errorf("runner response: %w", err)
	}
	return out, nil
}
