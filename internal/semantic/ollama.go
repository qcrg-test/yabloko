package semantic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

type Ollama struct {
	BaseURL string
	Model   string
	Client  *http.Client
}

func (o Ollama) Embed(ctx context.Context, input []string) ([][]float32, error) {
	if len(input) == 0 || o.Model == "" {
		return nil, fmt.Errorf("embedding input and model are required")
	}
	payload, err := json.Marshal(struct {
		Model    string   `json:"model"`
		Input    []string `json:"input"`
		Truncate bool     `json:"truncate"`
	}{Model: o.Model, Input: input})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(o.BaseURL, "/")+"/api/embed", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := o.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Ollama embed: HTTP %d", response.StatusCode)
	}
	var out struct {
		Embeddings [][]float32 `json:"embeddings"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Embeddings) != len(input) {
		return nil, fmt.Errorf("Ollama returned %d vectors for %d documents", len(out.Embeddings), len(input))
	}
	dimension := len(out.Embeddings[0])
	for _, vector := range out.Embeddings {
		if len(vector) != dimension || !valid(vector) {
			return nil, fmt.Errorf("Ollama returned an invalid embedding")
		}
	}
	return out.Embeddings, nil
}

func valid(vector []float32) bool {
	var norm float64
	for _, component := range vector {
		n := float64(component)
		norm += n * n
	}
	return norm > 0 && !math.IsInf(norm, 0) && !math.IsNaN(norm)
}
