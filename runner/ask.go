package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	askMaxPicks = 8
	// ponytail: char budget for step-2 transcripts; CJK is ~1 token per char, so this stays well inside a 200k-token context
	askBudget = 150_000
)

// askEntry is one recording in an ask job's index (POST /api/runner/claim, kind "ask").
type askEntry struct {
	ID        int64    `json:"id"`
	Title     string   `json:"title"`
	Date      string   `json:"date"`
	DurationS *float64 `json:"duration_s,omitempty"`
	Speakers  []string `json:"speakers"`
	Summary   *string  `json:"summary,omitempty"`
}

// askDoc is one transcript from GET /api/runner/asks/{id}/transcripts.
type askDoc struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	Date       string `json:"date"`
	Transcript string `json:"transcript"`
}

// answer runs an ask job: pick relevant recordings from the index, fetch their transcripts, answer with citations.
func answer(ctx context.Context, cfg Config, t *task) error {
	valid := make(map[int64]bool, len(t.Index))
	var index strings.Builder
	for _, e := range t.Index {
		valid[e.ID] = true
		line, err := json.Marshal(e)
		if err != nil {
			return err
		}
		index.Write(line)
		index.WriteByte('\n')
	}
	var picked []int64
	if len(t.Index) > 0 {
		reply, usage, err := llmAsk(ctx, cfg, StepAsk, askPickPrompt.Version, strings.NewReplacer("{today}", t.Today, "{question}", t.Question, "{index}", index.String()).Replace(askPickPrompt.Text), t.Settings.Plan)
		if err != nil {
			return err
		}
		if usage != nil {
			t.recordUsage(ctx, StepAsk, usage)
		}
		picked = parsePicked(reply, valid, askMaxPicks)
	}
	slog.Info("ask: picked recordings", "ask", t.ID, "ids", picked)

	var docs []askDoc
	if len(picked) > 0 {
		ids := make([]string, len(picked))
		for i, id := range picked {
			ids[i] = strconv.FormatInt(id, 10)
		}
		q := url.Values{"ids": {strings.Join(ids, ",")}, "runner": {t.c.runner}}.Encode()
		if err := t.c.json(ctx, "GET", t.path("transcripts")+"?"+q, nil, &docs); err != nil {
			return err
		}
		var dropped []int64
		if docs, dropped = fitBudget(docs, askBudget); len(dropped) > 0 {
			slog.Warn("ask: transcripts over budget, dropped the least relevant", "ask", t.ID, "dropped", dropped, "budget_chars", askBudget)
		}
	}

	if len(docs) == 0 { // nothing to ground an answer in: say so without asking the LLM
		return t.post(ctx, "result", map[string]any{"answer_md": notFound(t.Question), "sources": []int64{}}, nil)
	}
	reply, usage, err := llmAsk(ctx, cfg, StepAsk, askAnswerPrompt.Version, answerPrompt(t.Question, t.Today, docs), t.Settings.Plan)
	if err != nil {
		return err
	}
	if usage != nil {
		t.recordUsage(ctx, StepAsk, usage)
	}
	md, dropped := checkCitations(stripFence(reply), lineStarts(docs))
	if dropped > 0 {
		slog.Warn("ask: dropped citations that match no transcript line", "ask", t.ID, "dropped", dropped)
	}
	sources := make([]int64, 0, len(docs))
	for _, d := range docs {
		sources = append(sources, d.ID)
	}
	return t.post(ctx, "result", map[string]any{"answer_md": md, "sources": sources}, nil)
}

func answerPrompt(question, today string, docs []askDoc) string {
	var b strings.Builder
	for _, d := range docs {
		fmt.Fprintf(&b, "## 錄音 %d：%s（%s）\n%s\n\n", d.ID, d.Title, d.Date, strings.TrimSpace(d.Transcript))
	}
	tr := cmp.Or(strings.TrimSpace(b.String()), "（沒有找到相關的錄音）")
	return strings.NewReplacer("{today}", today, "{question}", question, "{transcripts}", tr).Replace(askAnswerPrompt.Text)
}

// parsePicked reads the first JSON array in reply (fences and prose around it are fine) as recording ids:
// numbers, numeric strings or {"id": n} objects. Keeps ids in valid, in order, without duplicates, at most limit.
func parsePicked(reply string, valid map[int64]bool, limit int) []int64 {
	var items []any
	if !firstJSONArray(reply, &items) {
		return nil
	}
	var out []int64
	seen := map[int64]bool{}
	for _, it := range items {
		var id int64
		switch v := it.(type) {
		case float64:
			id = int64(v)
		case string:
			id, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		case map[string]any:
			if f, ok := v["id"].(float64); ok {
				id = int64(f)
			}
		}
		if valid[id] && !seen[id] {
			seen[id] = true
			out = append(out, id)
			if len(out) == limit {
				break
			}
		}
	}
	return out
}

// firstJSONArray decodes the first '[' in reply that starts a valid JSON value of v's type (a slice pointer).
func firstJSONArray(reply string, v any) bool {
	for rest := reply; ; rest = rest[1:] {
		i := strings.IndexByte(rest, '[')
		if i < 0 {
			return false
		}
		rest = rest[i:]
		if json.NewDecoder(strings.NewReader(rest)).Decode(v) == nil {
			return true
		}
	}
}

// fitBudget keeps transcripts (most relevant first) while their total length stays within budget chars and
// returns the ids it dropped. A first transcript that alone is over budget is cut to its first budget chars.
func fitBudget(docs []askDoc, budget int) (kept []askDoc, dropped []int64) {
	used := 0
	for _, d := range docs {
		n := utf8.RuneCountInString(d.Transcript)
		switch {
		case used+n <= budget:
			kept = append(kept, d)
			used += n
		case len(kept) == 0:
			d.Transcript = string([]rune(d.Transcript)[:budget])
			kept = append(kept, d)
			used = budget
		default:
			dropped = append(dropped, d.ID)
		}
	}
	return kept, dropped
}
