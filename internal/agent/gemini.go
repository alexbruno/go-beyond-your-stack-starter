package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
)

// geminiEndpoint builds the Gemini generateContent endpoint for a model.
// The model is path-escaped as defense in depth; ValidateConfig is the
// primary gate and rejects path-segment characters for Gemini.
func geminiEndpoint(model string) string {
	return "https://generativelanguage.googleapis.com/v1beta/models/" + url.PathEscape(model) + ":generateContent"
}

// geminiRequest is the Gemini generateContent request body.
type geminiRequest struct {
	Contents          []geminiContent  `json:"contents"`
	SystemInstruction *geminiContent   `json:"systemInstruction,omitempty"`
	GenConfig         *geminiGenConfig `json:"generationConfig,omitempty"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiGenConfig struct {
	Temperature float64 `json:"temperature"`
}

// geminiResponse is the Gemini generateContent response body.
type geminiResponse struct {
	Candidates []geminiCandidate `json:"candidates"`
}

type geminiCandidate struct {
	Content geminiContent `json:"content"`
}

// Gemini is the Gemini provider adapter.
type Gemini struct {
	APIKey   string
	Model    string
	endpoint string // test override; defaults to geminiEndpoint(Model). BaseURL is unused by Gemini.
}

// Generate calls the Gemini generateContent endpoint.
func (g Gemini) Generate(ctx context.Context, system, user string) (string, error) {
	endpoint := g.endpoint
	if endpoint == "" {
		endpoint = geminiEndpoint(g.Model)
	}
	reqBody := geminiRequest{
		Contents: []geminiContent{
			{
				Parts: []geminiPart{
					{Text: user},
				},
			},
		},
		SystemInstruction: &geminiContent{
			Parts: []geminiPart{
				{Text: system},
			},
		},
		GenConfig: &geminiGenConfig{Temperature: 0.2},
	}
	data, err := json.Marshal(reqBody)
	if err != nil {
		return "", ProviderError{Category: ErrProvider, Message: err.Error()}
	}

	headers := map[string]string{
		"x-goog-api-key": g.APIKey,
	}
	text, err := generateJSON(ctx, endpoint, bytes.NewReader(data), headers, extractGeminiText)
	if err != nil {
		return "", err
	}
	return text, nil
}

func extractGeminiText(data []byte) (string, error) {
	var resp geminiResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", fmt.Errorf("parse gemini response: %w", err)
	}
	for _, c := range resp.Candidates {
		for _, p := range c.Content.Parts {
			if p.Text != "" {
				return p.Text, nil
			}
		}
	}
	return "", io.ErrUnexpectedEOF
}

// compile-time check that Gemini implements Provider.
var _ Provider = Gemini{}
