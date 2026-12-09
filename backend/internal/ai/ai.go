// Package ai calls Claude for the AI counsellor and interview scoring.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// DefaultModel is used unless CLAUDE_MODEL says otherwise.
const DefaultModel = "claude-opus-5-5"

// ErrRefused means the model declined to answer.
var ErrRefused = errors.New("the model declined to answer")

// Turn is one message in a conversation.
type Turn struct {
	Role string // "user" or "assistant"
	Text string
}

// Usage is the token count of one call.
type Usage struct{ Input, Output int }

// Client wraps the Anthropic SDK. A nil *Client means AI is not configured.
type Client struct {
	api   anthropic.Client
	model string
}

// New returns a client, or nil when no API key is set.
func New(apiKey, model string, opts ...option.RequestOption) *Client {
	if apiKey == "" {
		return nil
	}
	if model == "" {
		model = DefaultModel
	}
	opts = append([]option.RequestOption{option.WithAPIKey(apiKey)}, opts...)
	return &Client{api: anthropic.NewClient(opts...), model: model}
}

func (c *Client) Configured() bool { return c != nil }

func (c *Client) params(system string, turns []Turn, maxTokens int64, effort anthropic.BetaOutputConfigEffort) anthropic.BetaMessageNewParams {
	msgs := make([]anthropic.BetaMessageParam, 0, len(turns))
	for _, t := range turns {
		block := anthropic.NewBetaTextBlock(t.Text)
		if t.Role == "assistant" {
			msgs = append(msgs, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{
				Content: []anthropic.BetaContentBlockParamUnion{block},
			}})
		} else {
			msgs = append(msgs, anthropic.NewBetaUserMessage(block))
		}
	}
	return anthropic.BetaMessageNewParams{
		Model:     c.model,
		MaxTokens: maxTokens,
		// The system prompt is the same for every request, so cache it.
		System:       []anthropic.BetaTextBlockParam{{Text: system, CacheControl: anthropic.NewBetaCacheControlEphemeralParam()}},
		Messages:     msgs,
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: effort},
		// If the model declines on policy grounds, let the API retry on its recommended fallback.
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	}
}

func textOf(m *anthropic.BetaMessage) string {
	var b strings.Builder
	for _, block := range m.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String()
}

// Chat streams a reply, calling onText with each piece of text as it arrives.
func (c *Client) Chat(ctx context.Context, system string, turns []Turn, onText func(string)) (string, Usage, error) {
	stream := c.api.Beta.Messages.NewStreaming(ctx, c.params(system, turns, 4000, anthropic.BetaOutputConfigEffortLow))
	msg := anthropic.BetaMessage{}
	for stream.Next() {
		ev := stream.Current()
		if err := msg.Accumulate(ev); err != nil {
			return "", Usage{}, err
		}
		if d, ok := ev.AsAny().(anthropic.BetaRawContentBlockDeltaEvent); ok {
			if t, ok := d.Delta.AsAny().(anthropic.BetaTextDelta); ok && t.Text != "" {
				onText(t.Text)
			}
		}
	}
	if err := stream.Err(); err != nil {
		return "", Usage{}, err
	}
	u := Usage{Input: int(msg.Usage.InputTokens + msg.Usage.CacheReadInputTokens + msg.Usage.CacheCreationInputTokens), Output: int(msg.Usage.OutputTokens)}
	if msg.StopReason == anthropic.BetaStopReasonRefusal {
		return "", u, ErrRefused
	}
	return textOf(&msg), u, nil
}

// JSON asks for a reply matching schema (a pointer to a Go struct) and decodes it into out.
func (c *Client) JSON(ctx context.Context, system, prompt string, schema, out any) (Usage, error) {
	p := c.params(system, []Turn{{Role: "user", Text: prompt}}, 16000, anthropic.BetaOutputConfigEffortMedium)
	p.OutputConfig.Format = anthropic.BetaJSONOutputFormatParam{Schema: schema}
	msg, err := c.api.Beta.Messages.New(ctx, p)
	if err != nil {
		return Usage{}, err
	}
	u := Usage{Input: int(msg.Usage.InputTokens + msg.Usage.CacheReadInputTokens + msg.Usage.CacheCreationInputTokens), Output: int(msg.Usage.OutputTokens)}
	switch msg.StopReason {
	case anthropic.BetaStopReasonRefusal:
		return u, ErrRefused
	case anthropic.BetaStopReasonMaxTokens:
		return u, errors.New("the response was cut off")
	}
	if err := json.Unmarshal([]byte(textOf(msg)), out); err != nil {
		return u, fmt.Errorf("decode model output: %w", err)
	}
	return u, nil
}
