package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const openAIEndpoint = "https://api.openai.com/v1/chat/completions"
const chatCompletionsSuffix = "/chat/completions"

// openAIRequest is the OpenAI chat/completions request body (also used by Custom).
type openAIRequest struct {
	Model       string      `json:"model"`
	Messages    []openAIMsg `json:"messages"`
	Temperature float64     `json:"temperature"`
}

type openAIMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// openAIResponse is the OpenAI chat/completions response body.
type openAIResponse struct {
	Choices []openAIChoice `json:"choices"`
}

type openAIChoice struct {
	Message openAIMsg `json:"message"`
}

// OpenAI is the OpenAI provider adapter.
type OpenAI struct {
	APIKey   string
	Model    string
	endpoint string // test override; defaults to openAIEndpoint
}

// Generate calls the OpenAI chat/completions endpoint.
func (o OpenAI) Generate(ctx context.Context, system, user string) (string, error) {
	endpoint := o.endpoint
	if endpoint == "" {
		endpoint = openAIEndpoint
	}
	return openAIGenerate(ctx, endpoint, o.APIKey, o.Model, system, user)
}

// Custom is the Custom (OpenAI-compatible) provider adapter.
type Custom struct {
	APIKey  string
	Model   string
	BaseURL string // normalized API root (no trailing slash)
}

// Generate calls <baseUrl>/chat/completions.
func (c Custom) Generate(ctx context.Context, system, user string) (string, error) {
	endpoint := c.BaseURL
	if !strings.HasSuffix(endpoint, chatCompletionsSuffix) {
		endpoint = endpoint + chatCompletionsSuffix
	}
	return openAIGenerate(ctx, endpoint, c.APIKey, c.Model, system, user)
}

func openAIGenerate(ctx context.Context, endpoint, apiKey, model, system, user string) (string, error) {
	reqBody := openAIRequest{
		Model:       model,
		Temperature: 0.2,
		Messages: []openAIMsg{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
	}
	data, err := json.Marshal(reqBody)
	if err != nil {
		return "", ProviderError{Category: ErrProvider, Message: err.Error()}
	}

	headers := map[string]string{
		"Authorization": "Bearer " + apiKey,
	}
	text, err := generateJSON(ctx, endpoint, strings.NewReader(string(data)), headers, extractOpenAIText)
	if err != nil {
		return "", err
	}
	return text, nil
}

func extractOpenAIText(data []byte) (string, error) {
	var resp openAIResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", fmt.Errorf("parse openai response: %w", err)
	}
	if len(resp.Choices) == 0 {
		return "", io.ErrUnexpectedEOF
	}
	return strings.TrimSpace(resp.Choices[0].Message.Content), nil
}

// compile-time checks.
var (
	_ Provider = OpenAI{}
	_ Provider = Custom{}
)
