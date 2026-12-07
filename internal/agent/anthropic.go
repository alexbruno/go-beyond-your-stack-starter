package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const anthropicEndpoint = "https://api.anthropic.com/v1/messages"
const anthropicVersion = "2023-06-01"

// anthropicRequest is the Anthropic messages request body.
type anthropicRequest struct {
	Model     string         `json:"model"`
	MaxTokens int            `json:"max_tokens"`
	System    string         `json:"system"`
	Messages  []anthropicMsg `json:"messages"`
}

type anthropicMsg struct {
	Role    string         `json:"role"`
	Content []anthropicCnt `json:"content"`
}

type anthropicCnt struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// anthropicResponse is the Anthropic messages response body.
type anthropicResponse struct {
	Content []anthropicRespCnt `json:"content"`
}

type anthropicRespCnt struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Anthropic is the Anthropic provider adapter.
type Anthropic struct {
	APIKey   string
	Model    string
	endpoint string // test override; defaults to anthropicEndpoint
}

// Generate calls the Anthropic messages endpoint.
func (a Anthropic) Generate(ctx context.Context, system, user string) (string, error) {
	endpoint := a.endpoint
	if endpoint == "" {
		endpoint = anthropicEndpoint
	}
	reqBody := anthropicRequest{
		Model:     a.Model,
		MaxTokens: 1200,
		System:    system,
		Messages: []anthropicMsg{
			{
				Role: "user",
				Content: []anthropicCnt{
					{Type: "text", Text: user},
				},
			},
		},
	}
	data, err := json.Marshal(reqBody)
	if err != nil {
		return "", ProviderError{Category: ErrProvider, Message: err.Error()}
	}

	headers := map[string]string{
		"x-api-key":         a.APIKey,
		"anthropic-version": anthropicVersion,
	}
	text, err := generateJSON(ctx, endpoint, strings.NewReader(string(data)), headers, extractAnthropicText)
	if err != nil {
		return "", err
	}
	return text, nil
}

func extractAnthropicText(data []byte) (string, error) {
	var resp anthropicResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", fmt.Errorf("parse anthropic response: %w", err)
	}
	for _, c := range resp.Content {
		if c.Type == "text" && c.Text != "" {
			return c.Text, nil
		}
	}
	return "", io.ErrUnexpectedEOF
}

// compile-time check that Anthropic implements Provider.
var _ Provider = Anthropic{}
