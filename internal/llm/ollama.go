package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	defaultOllamaURL      = "http://localhost:11434"
	defaultRequestTimeout = 10 * time.Minute
	maxErrorBodySize      = 8 * 1024
)

type OllamaClient struct {
	model      string
	baseURL    string
	httpClient *http.Client
}

func NewOllamaClient(model string) *OllamaClient {
	return &OllamaClient{
		model:   model,
		baseURL: defaultOllamaURL,
		httpClient: &http.Client{
			Timeout: defaultRequestTimeout,
		},
	}
}

type ollamaRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Stream   bool            `json:"stream"`
	Format   string          `json:"format"`
	Options  ollamaOptions   `json:"options"`
}

type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaOptions struct {
	NumCtx int `json:"num_ctx"`
}

type ollamaResponse struct {
	Message ollamaMessage `json:"message"`
}

func (c *OllamaClient) Generate(
	ctx context.Context,
	instructions string,
	input string,
) (string, error) {
	if c == nil {
		return "", fmt.Errorf("Ollama client is nil")
	}

	if c.httpClient == nil {
		return "", fmt.Errorf("Ollama HTTP client is not configured")
	}

	if strings.TrimSpace(c.model) == "" {
		return "", fmt.Errorf("Ollama model is empty")
	}

	payload := ollamaRequest{
		Model: c.model,
		Messages: []ollamaMessage{
			{
				Role:    "system",
				Content: instructions,
			},
			{
				Role:    "user",
				Content: input,
			},
		},
		Stream: false,
		Format: "json",
		Options: ollamaOptions{
			NumCtx: 4096,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.baseURL+"/api/chat",
		bytes.NewReader(body),
	)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf(
				"Ollama request canceled or deadline exceeded: %w",
				ctx.Err(),
			)
		}

		return "", fmt.Errorf("send request to Ollama: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errorBody, readErr := io.ReadAll(
			io.LimitReader(resp.Body, maxErrorBodySize),
		)

		if readErr != nil {
			return "", fmt.Errorf(
				"Ollama returned status %s; failed to read error body: %w",
				resp.Status,
				readErr,
			)
		}

		details := strings.TrimSpace(string(errorBody))

		if details == "" {
			details = "no error details provided"
		}

		return "", fmt.Errorf(
			"Ollama returned HTTP %s: %s",
			resp.Status,
			details,
		)
	}

	var result ollamaResponse

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode Ollama response: %w", err)
	}

	content := strings.TrimSpace(result.Message.Content)

	if content == "" {
		return "", fmt.Errorf("Ollama returned empty response")
	}

	return content, nil
}
