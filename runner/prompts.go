package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"strings"
)

// The prompts sent to the LLM, one file each under prompts/. A prompt's version is "<name>@" plus the first 8 hex
// digits of its text's SHA-256: any edit gets a new version without anyone bumping a number. Each LLM call reports the
// version with its usage, so an output can be traced to the prompt that made it.
type prompt struct{ Text, Version string }

func newPrompt(name, file string) prompt {
	text := strings.TrimSuffix(file, "\n") // an editor's final newline is not part of the prompt
	sum := sha256.Sum256([]byte(text))
	return prompt{text, name + "@" + hex.EncodeToString(sum[:4])}
}

var (
	//go:embed prompts/summary-meeting.md
	summaryMeetingMD string
	//go:embed prompts/cleanup.md
	cleanupMD string
	//go:embed prompts/title.md
	titleMD string
	//go:embed prompts/actions.md
	actionsMD string
	//go:embed prompts/ask-pick.md
	askPickMD string
	//go:embed prompts/ask-answer.md
	askAnswerMD string
	//go:embed prompts/vocab.md
	vocabMD string

	summaryMeetingPrompt = newPrompt("summary-meeting", summaryMeetingMD)
	cleanupPrompt        = newPrompt("cleanup", cleanupMD)
	titlePrompt          = newPrompt("title", titleMD)
	actionsPrompt        = newPrompt("actions", actionsMD)
	askPickPrompt        = newPrompt("ask-pick", askPickMD)
	askAnswerPrompt      = newPrompt("ask-answer", askAnswerMD)
	vocabPrompt          = newPrompt("vocab", vocabMD)
)
