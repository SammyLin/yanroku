package main

import (
	"regexp"
	"strings"
	"testing"
)

func TestPrompts(t *testing.T) {
	all := []prompt{summaryMeetingPrompt, cleanupPrompt, titlePrompt, actionsPrompt, askPickPrompt, askAnswerPrompt, vocabPrompt}
	seen := map[string]bool{}
	for _, p := range all {
		if !regexp.MustCompile(`^[a-z-]+@[0-9a-f]{8}$`).MatchString(p.Version) || seen[p.Version] {
			t.Errorf("bad or repeated version %q", p.Version)
		}
		seen[p.Version] = true
		if strings.TrimSpace(p.Text) == "" || strings.HasSuffix(p.Text, "\n") {
			t.Errorf("%s: empty or ends in a newline", p.Version)
		}
	}
	if newPrompt("x", "a\n") != newPrompt("x", "a") || newPrompt("x", "a") == newPrompt("x", "b") {
		t.Error("the version must ignore a final newline and change with the text")
	}
}
