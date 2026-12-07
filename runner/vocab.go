package main

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	vocabMaxTerms = 30
	// ponytail: char budget for one scan's material (CJK ≈ 1 token/char); diffs go in whole, transcripts share the rest
	vocabBudget = 120_000
)

// vocabRec is one recording in a vocab job (POST /api/runner/claim, kind "vocab").
type vocabRec struct {
	ID    int64       `json:"id"`
	Title string      `json:"title"`
	Diffs []vocabDiff `json:"diffs"` // segments where cleanup changed words
	Text  string      `json:"text"`  // cleaned transcript
}

type vocabDiff struct {
	Raw   string `json:"raw"`
	Clean string `json:"clean"`
}

// vocabTerm is one suggestion posted to /api/runner/vocab/{id}/result.
type vocabTerm struct {
	Term     string   `json:"term"`
	Misheard []string `json:"misheard"`
	Kind     string   `json:"kind"`
}

// suggestVocab runs a vocab job: one LLM call (LLM_PROVIDER) over the scan's recordings, then post the parsed terms.
func suggestVocab(ctx context.Context, cfg Config, t *task) error {
	reply, usage, err := llmAsk(ctx, cfg, StepVocab, vocabPrompt.Version, vocabPromptFor(t.Vocab, t.Skip, t.Recordings), nil)
	if err != nil {
		return err
	}
	t.recordUsage(ctx, StepVocab, usage)
	terms := parseVocab(reply, t.Vocab, t.Skip)
	slog.Info("vocab: suggestions", "scan", t.ID, "terms", len(terms))
	return t.post(ctx, "result", map[string]any{"terms": terms}, nil)
}

func vocabPromptFor(vocab, skip []string, recs []vocabRec) string {
	list := func(ws []string) string {
		if len(ws) == 0 {
			return "（無）"
		}
		return strings.Join(ws, "、")
	}
	var diffs strings.Builder
	for _, r := range recs {
		for _, d := range r.Diffs {
			fmt.Fprintf(&diffs, "%d|原：%s\n%d|改：%s\n", r.ID, d.Raw, r.ID, d.Clean)
		}
	}
	// transcripts share what the diffs leave of the budget
	per := (vocabBudget - utf8.RuneCountInString(diffs.String())) / max(len(recs), 1)
	var b strings.Builder
	if diffs.Len() > 0 {
		b.WriteString("## 整理前後不同的句子（行首是錄音 id）\n")
		b.WriteString(diffs.String())
		b.WriteString("\n")
	}
	for _, r := range recs {
		text := r.Text
		if utf8.RuneCountInString(text) > per {
			text = string([]rune(text)[:max(per, 0)])
		}
		fmt.Fprintf(&b, "## 逐字稿：錄音 %d「%s」\n%s\n\n", r.ID, r.Title, strings.TrimSpace(text))
	}
	return strings.NewReplacer("{vocab}", list(vocab), "{skip}", list(skip), "{material}", strings.TrimSpace(b.String())).Replace(vocabPrompt.Text)
}

// parseVocab reads the first JSON array of {term, misheard, kind} in reply (fences/prose tolerated) and keeps terms
// that are non-empty, at most 50 characters, not in vocab or skip (case-insensitive) and not repeated; at most vocabMaxTerms.
func parseVocab(reply string, vocab, skip []string) []vocabTerm {
	var items []vocabTerm
	if !firstJSONArray(reply, &items) {
		return []vocabTerm{}
	}
	seen := map[string]bool{}
	for _, w := range slices.Concat(vocab, skip) {
		seen[strings.ToLower(strings.TrimSpace(w))] = true
	}
	out := []vocabTerm{} // [] rather than null when nothing is left
	for _, it := range items {
		term := strings.TrimSpace(it.Term)
		key := strings.ToLower(term)
		if term == "" || utf8.RuneCountInString(term) > 50 || seen[key] {
			continue
		}
		seen[key] = true
		var mis []string
		for _, m := range it.Misheard {
			if m = strings.TrimSpace(m); m != "" && m != term {
				mis = append(mis, m)
			}
		}
		out = append(out, vocabTerm{Term: term, Misheard: mis, Kind: it.Kind})
		if len(out) == vocabMaxTerms {
			break
		}
	}
	return out
}
