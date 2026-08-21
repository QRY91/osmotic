package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Client talks to a local Ollama instance.
type Client struct {
	BaseURL    string       // default: http://localhost:11434
	Model      string       // default: mistral:7b
	HTTPClient *http.Client // nil uses a default with 5min timeout
}

// New creates an Ollama client with the given base URL and model.
func New(baseURL, model string) *Client {
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	if model == "" {
		model = "mistral:7b"
	}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Model:   model,
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

// generateRequest is the Ollama /api/generate request body.
type generateRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Stream bool   `json:"stream"`
	Format string `json:"format,omitempty"`
}

// generateResponse is the Ollama /api/generate response body (non-streaming).
type generateResponse struct {
	Model    string `json:"model"`
	Response string `json:"response"`
	Done     bool   `json:"done"`
}

// Generate sends a prompt and returns the response text.
func (c *Client) Generate(ctx context.Context, prompt string) (string, error) {
	return c.generate(ctx, prompt, "")
}

// GenerateJSON sends a prompt expecting JSON back. It strips markdown fences,
// validates JSON, and unmarshals into target. Retries once on invalid JSON.
func (c *Client) GenerateJSON(ctx context.Context, prompt string, target any) error {
	raw, err := c.generate(ctx, prompt, "json")
	if err != nil {
		return err
	}

	cleaned := stripJSONFences(raw)

	if err := json.Unmarshal([]byte(cleaned), target); err != nil {
		slog.Warn("first JSON parse failed, retrying",
			"error", err, "raw_length", len(raw))

		// Retry with explicit correction prompt
		retryPrompt := prompt + "\n\nIMPORTANT: Your previous response was not valid JSON. Return ONLY valid JSON, no preamble, no markdown fences, no explanation."
		raw2, err2 := c.generate(ctx, retryPrompt, "json")
		if err2 != nil {
			return fmt.Errorf("retry generate failed: %w (original parse error: %w)", err2, err)
		}

		cleaned2 := stripJSONFences(raw2)
		if err3 := json.Unmarshal([]byte(cleaned2), target); err3 != nil {
			return fmt.Errorf("JSON parse failed after retry: %w (raw: %s)", err3, truncateForLog(cleaned2, 200))
		}
	}

	return nil
}

func (c *Client) generate(ctx context.Context, prompt string, format string) (string, error) {
	reqBody := generateRequest{
		Model:  c.Model,
		Prompt: prompt,
		Stream: false,
		Format: format,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshaling request: %w", err)
	}

	url := c.BaseURL + "/api/generate"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("ollama request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ollama returned %d: %s", resp.StatusCode, truncateForLog(string(respBody), 200))
	}

	var genResp generateResponse
	if err := json.Unmarshal(respBody, &genResp); err != nil {
		return "", fmt.Errorf("parsing response: %w", err)
	}

	return genResp.Response, nil
}

// stripJSONFences removes common markdown code fences from LLM output.
func stripJSONFences(s string) string {
	s = strings.TrimSpace(s)

	// Strip ```json ... ``` or ``` ... ```
	if strings.HasPrefix(s, "```") {
		// Find end of first line (the opening fence)
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		}
		// Strip closing fence
		if idx := strings.LastIndex(s, "```"); idx >= 0 {
			s = s[:idx]
		}
	}

	return strings.TrimSpace(s)
}

func truncateForLog(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
