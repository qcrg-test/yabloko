package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

func NewAIJuju(ctx context.Context, model, key string) (*Reviewer, error) {
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("AIJUJU_API_KEY is required for the aijuju provider")
	}
	client := &http.Client{
		Timeout:   90 * time.Second,
		Transport: aijujuTransport{next: http.DefaultTransport},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return newReviewer(ctx, "https://api.aijuju.rest/v1", model, key, client, false)
}

type aijujuTransport struct {
	next http.RoundTripper
}

func (t aijujuTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodPost || req.Body == nil {
		return t.next.RoundTrip(req)
	}
	defer req.Body.Close()
	var payload map[string]json.RawMessage
	if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
		return nil, err
	}
	var messages []map[string]json.RawMessage
	if err := json.Unmarshal(payload["messages"], &messages); err != nil {
		return nil, err
	}
	// AIJuju requires explicit empty content in assistant tool-call turns.
	for _, message := range messages {
		if string(message["role"]) == `"assistant"` && message["tool_calls"] != nil &&
			(message["content"] == nil || string(message["content"]) == "null") {
			message["content"] = json.RawMessage(`""`)
		}
	}
	marshaled, err := json.Marshal(messages)
	if err != nil {
		return nil, err
	}
	payload["messages"] = marshaled
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	outbound := req.Clone(req.Context())
	outbound.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(body)), nil
	}
	outbound.Body = io.NopCloser(bytes.NewReader(body))
	outbound.ContentLength = int64(len(body))
	return t.next.RoundTrip(outbound)
}
