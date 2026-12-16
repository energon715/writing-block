package llm

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// CodexCLIProvider invokes the local Codex CLI via os/exec (`codex exec -`).
type CodexCLIProvider struct {
	binPath string
	model   string
	timeout time.Duration
}

func NewCodexCLIProvider(binPath, model string, timeout time.Duration) *CodexCLIProvider {
	if binPath == "" {
		binPath = "codex"
	}
	if timeout <= 0 {
		timeout = 180 * time.Second
	}
	return &CodexCLIProvider{
		binPath: binPath,
		model:   model,
		timeout: timeout,
	}
}

func (p *CodexCLIProvider) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	start := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	var promptBuf strings.Builder
	if req.SystemPrompt != "" {
		promptBuf.WriteString("SYSTEM INSTRUCTIONS:\n")
		promptBuf.WriteString(req.SystemPrompt)
		promptBuf.WriteString("\n\n")
	}
	for _, m := range req.Messages {
		promptBuf.WriteString(strings.ToUpper(m.Role))
		promptBuf.WriteString(":\n")
		promptBuf.WriteString(m.Content)
		promptBuf.WriteString("\n\n")
	}
	if req.JSONMode {
		promptBuf.WriteString("Return ONLY valid raw JSON without markdown fences or commentary.\n")
	}

	outFile, err := os.CreateTemp("", "unblo-codex-*.txt")
	if err != nil {
		return GenerateResponse{}, fmt.Errorf("create codex output temp file: %w", err)
	}
	outPath := outFile.Name()
	_ = outFile.Close()
	defer os.Remove(outPath)

	args := []string{"exec", "--sandbox", "read-only", "--skip-git-repo-check", "-o", outPath}
	model := req.Model
	if model == "" {
		model = p.model
	}
	if model != "" {
		args = append(args, "-m", model)
	}
	args = append(args, "-")

	cmd := exec.CommandContext(runCtx, p.binPath, args...)
	cmd.Stdin = strings.NewReader(promptBuf.String())

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return GenerateResponse{}, &ProviderError{
			Provider:  "codex_cli",
			Message:   msg,
			Temporary: runCtx.Err() == context.DeadlineExceeded,
			Err:       err,
		}
	}

	var text string
	if fileBytes, err := os.ReadFile(outPath); err == nil {
		text = strings.TrimSpace(string(fileBytes))
	}
	if text == "" {
		text = strings.TrimSpace(stdout.String())
	}
	if text == "" {
		return GenerateResponse{}, &ProviderError{
			Provider:  "codex_cli",
			Message:   fmt.Sprintf("empty stdout (stderr: %s)", strings.TrimSpace(stderr.String())),
			Temporary: true,
		}
	}

	usedModel := model
	if usedModel == "" {
		usedModel = "codex-default"
	}

	return GenerateResponse{
		Text:             text,
		Provider:         "codex_cli",
		Model:            usedModel,
		PromptTokens:     len(promptBuf.String()) / 4,
		CompletionTokens: len(text) / 4,
		CostUSD:          0,
		Duration:         time.Since(start),
	}, nil
}
