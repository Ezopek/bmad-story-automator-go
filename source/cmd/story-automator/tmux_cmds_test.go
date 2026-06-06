package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

func captureStdoutStderr(t *testing.T, fn func() int) (int, string, string) {
	t.Helper()
	oldOut := os.Stdout
	oldErr := os.Stderr
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stderr pipe: %v", err)
	}
	os.Stdout = outW
	os.Stderr = errW

	code := fn()

	_ = outW.Close()
	_ = errW.Close()
	os.Stdout = oldOut
	os.Stderr = oldErr
	var outBuf, errBuf bytes.Buffer
	_, _ = io.Copy(&outBuf, outR)
	_, _ = io.Copy(&errBuf, errR)
	return code, outBuf.String(), errBuf.String()
}

func TestGetAgentCLI(t *testing.T) {
	t.Setenv("STORY_AUTOMATOR_AGENT_GEMINI_COMMAND", "")
	t.Setenv("AI_COMMAND_GEMINI", "")

	cases := []struct {
		agent string
		want  string
	}{
		{"", "claude --dangerously-skip-permissions"},
		{"claude", "claude --dangerously-skip-permissions"},
		{"codex", "codex exec"},
		{"gemini", "gemini -p"},
		{" Gemini ", "gemini -p"},
	}
	for _, tc := range cases {
		got, err := getAgentCLI(tc.agent)
		if err != nil {
			t.Fatalf("getAgentCLI(%q) returned error: %v", tc.agent, err)
		}
		if got != tc.want {
			t.Fatalf("getAgentCLI(%q)=%q, want %q", tc.agent, got, tc.want)
		}
	}
}

func TestGetAgentCLIRejectsUnknownByDefault(t *testing.T) {
	_, err := getAgentCLI("not-a-real-agent")
	if err == nil {
		t.Fatal("expected unsupported agent error")
	}
	if !strings.Contains(err.Error(), "unsupported agent") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGetAgentCLICustomCommand(t *testing.T) {
	t.Setenv("STORY_AUTOMATOR_AGENT_MY_AGENT_COMMAND", "my-agent --run")
	got, err := getAgentCLI("my-agent")
	if err != nil {
		t.Fatalf("custom command returned error: %v", err)
	}
	if got != "my-agent --run" {
		t.Fatalf("custom command=%q", got)
	}
}

func TestAgentProcessPattern(t *testing.T) {
	t.Setenv("STORY_AUTOMATOR_AGENT_GEMINI_PROCESS", "gemini-cli")
	if got := agentProcessPattern("gemini"); got != "gemini-cli" {
		t.Fatalf("custom gemini process pattern=%q", got)
	}

	t.Setenv("STORY_AUTOMATOR_AGENT_GEMINI_PROCESS", "")
	if got := agentProcessPattern("gemini"); got != "gemini" {
		t.Fatalf("default gemini process pattern=%q", got)
	}
	if got := agentProcessPattern("codex"); got != "codex" {
		t.Fatalf("codex process pattern=%q", got)
	}
	if got := agentProcessPattern("my-agent"); got != "my-agent" {
		t.Fatalf("custom default process pattern=%q", got)
	}
}

func TestDetectAgentFromProcessTree(t *testing.T) {
	if got := detectAgentFromProcessTree("123 gemini 456"); got != "gemini" {
		t.Fatalf("expected gemini, got %q", got)
	}
	if got := detectAgentFromProcessTree("123 codex 456"); got != "codex" {
		t.Fatalf("expected codex, got %q", got)
	}
	if got := detectAgentFromProcessTree("123 node 456"); got != "claude" {
		t.Fatalf("expected claude default, got %q", got)
	}
}

func TestEnvAgentName(t *testing.T) {
	if got := envAgentName("gemini-pro preview"); got != "GEMINI_PRO_PREVIEW" {
		t.Fatalf("envAgentName=%q", got)
	}
}

func TestBuildCmdGeminiReview(t *testing.T) {
	code, stdout, stderr := captureStdoutStderr(t, func() int {
		return tmuxWrapperBuildCmd([]string{"review", "1.2", "--agent", "gemini"})
	})
	if code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "gemini -p") {
		t.Fatalf("stdout missing gemini command: %s", stdout)
	}
	if strings.Contains(stdout, "claude --dangerously-skip-permissions") {
		t.Fatalf("gemini build fell back to claude: %s", stdout)
	}
}

func TestBuildCmdUnknownAgentFails(t *testing.T) {
	code, stdout, stderr := captureStdoutStderr(t, func() int {
		return tmuxWrapperBuildCmd([]string{"review", "1.2", "--agent", "gemini-pro"})
	})
	if code == 0 {
		t.Fatalf("expected failure, stdout=%s", stdout)
	}
	if strings.Contains(stdout, "claude --dangerously-skip-permissions") {
		t.Fatalf("unknown agent fell back to claude: %s", stdout)
	}
	if !strings.Contains(stderr, "unsupported agent") {
		t.Fatalf("stderr missing unsupported agent error: %s", stderr)
	}
}
