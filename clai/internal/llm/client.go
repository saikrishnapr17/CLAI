package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Defaults target a local Ollama server, which exposes an OpenAI-compatible API.
const (
	defaultModel   = "qwen2.5:7b"
	defaultBaseURL = "http://localhost:11434/v1"
	maxHistory     = 6 // request/command pairs remembered for follow-ups
	requestTimeout = 120 * time.Second
)

type Client struct {
	Model      string
	BaseURL    string
	APIKey     string // optional; local servers don't need one
	HTTPClient *http.Client
	history    []chatMessage
}

// NewClient builds a client. CLAI_MODEL, CLAI_BASE_URL and CLAI_API_KEY override the defaults.
func NewClient() *Client {
	return &Client{
		Model:      envOr("CLAI_MODEL", defaultModel),
		BaseURL:    strings.TrimRight(envOr("CLAI_BASE_URL", defaultBaseURL), "/"),
		APIKey:     os.Getenv("CLAI_API_KEY"),
		HTTPClient: &http.Client{Timeout: requestTimeout},
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float32       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
	Stream      bool          `json:"stream"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

var (
	ErrTimeout     = errors.New("the model took too long to answer")
	ErrUnreachable = errors.New("cannot reach the local model server")
)

// CheckReady verifies the server is up and the model is available.
func (c *Client) CheckReady() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/models", nil)
	if err != nil {
		return err
	}
	c.auth(req)
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w at %s (is Ollama running? start it with: ollama serve)", ErrUnreachable, c.BaseURL)
	}
	defer resp.Body.Close()

	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&list) != nil {
		return nil // server answers but has no model list; let the first request report problems
	}
	var names []string
	for _, m := range list.Data {
		if m.ID == c.Model {
			return nil
		}
		names = append(names, m.ID)
	}
	return fmt.Errorf("model %q is not installed (have: %s). Install it with: ollama pull %s",
		c.Model, strings.Join(names, ", "), c.Model)
}

// Translate converts a natural-language request into a shell command.
func (c *Client) Translate(userInput, systemPrompt string) (string, error) {
	return c.ask(userInput, systemPrompt)
}

// Fix asks for a corrected command after command failed with errOutput.
// hint is optional extra help, such as similarly named files that exist.
func (c *Client) Fix(command string, exitCode int, errOutput, hint, systemPrompt string) (string, error) {
	if len(errOutput) > 1500 {
		errOutput = "..." + errOutput[len(errOutput)-1500:]
	}
	if hint != "" {
		hint = "\nHint: " + hint + "\n"
	}
	msg := fmt.Sprintf(`The command I just ran failed.
Command: %s
Exit code: %d
Error output:
%s
%s
Most failures are a small mistake: a misspelled or wrong file or folder name, a wrong extension, a missing flag, or a tool that isn't installed. Compare the error with the directory contents above and reply with a corrected command that does what was intended. Reply with only the command.
Only if no different command could possibly work, reply exactly: CANNOT_TRANSLATE`, command, exitCode, errOutput, hint)
	return c.ask(msg, systemPrompt)
}

func (c *Client) ask(userInput, systemPrompt string) (string, error) {
	userMsg := chatMessage{Role: "user", Content: userInput}

	msgs := []chatMessage{{Role: "system", Content: systemPrompt}}
	msgs = append(msgs, c.history...)
	msgs = append(msgs, userMsg)

	data, err := json.Marshal(chatRequest{
		Model:       c.Model,
		Messages:    msgs,
		Temperature: 0.1,
		MaxTokens:   300,
	})
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	c.auth(req)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Timeout") {
			return "", ErrTimeout
		}
		return "", fmt.Errorf("%w at %s: %v", ErrUnreachable, c.BaseURL, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var cr chatResponse
	jsonErr := json.Unmarshal(body, &cr)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if jsonErr == nil && cr.Error != nil && cr.Error.Message != "" {
			return "", fmt.Errorf("model server error (%d): %s", resp.StatusCode, cr.Error.Message)
		}
		return "", fmt.Errorf("model server error (%d): %s", resp.StatusCode, string(body))
	}
	if jsonErr != nil {
		return "", fmt.Errorf("failed to parse model response: %w", jsonErr)
	}
	if len(cr.Choices) == 0 {
		return "", errors.New("the model returned no answer")
	}

	command := CleanCommand(cr.Choices[0].Message.Content)

	c.history = append(c.history, userMsg, chatMessage{Role: "assistant", Content: command})
	if len(c.history) > maxHistory*2 {
		c.history = c.history[len(c.history)-maxHistory*2:]
	}
	return command, nil
}

func (c *Client) auth(req *http.Request) {
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
