package main

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Program-only checks on LLM output: no extra model calls (docs/SPEC.md "Accuracy guards").

var (
	citeRe     = regexp.MustCompile(`\[\[([^\]]+)\]\]`)
	citePartRe = regexp.MustCompile(`^\s*(\d+)\s*@\s*((?:\d+:)?\d+:\d{2})\s*$`)
	lineTimeRe = regexp.MustCompile(`(?m)^\[(\d+):(\d{2})\]`)
	numberRe   = regexp.MustCompile(`\d[\d,]*(?:\.\d+)?`)
)

// citeSlack is how far (seconds) a cited time may be from the start of a transcript line.
const citeSlack = 5

// lineStarts maps each transcript's id to the start times (seconds) of its "[mm:ss] Name: text" lines.
func lineStarts(docs []askDoc) map[int64][]int {
	out := make(map[int64][]int, len(docs))
	for _, d := range docs {
		times := []int{}
		for _, m := range lineTimeRe.FindAllStringSubmatch(d.Transcript, -1) {
			mm, _ := strconv.Atoi(m[1])
			ss, _ := strconv.Atoi(m[2])
			times = append(times, mm*60+ss)
		}
		out[d.ID] = times
	}
	return out
}

// clockSeconds reads "mm:ss" or "h:mm:ss".
func clockSeconds(s string) int {
	n := 0
	for p := range strings.SplitSeq(s, ":") {
		v, _ := strconv.Atoi(p)
		n = n*60 + v
	}
	return n
}

// checkCitations keeps the [[id@mm:ss]] citations (several may share one bracket, comma-separated) whose
// recording is among starts and whose time is within citeSlack of one of its lines; it returns the text
// without the others and how many it dropped.
func checkCitations(md string, starts map[int64][]int) (string, int) {
	dropped := 0
	out := citeRe.ReplaceAllStringFunc(md, func(all string) string {
		var kept []string
		for part := range strings.SplitSeq(all[2:len(all)-2], ",") {
			if m := citePartRe.FindStringSubmatch(part); m != nil {
				id, _ := strconv.ParseInt(m[1], 10, 64)
				if nearLine(starts[id], clockSeconds(m[2])) {
					kept = append(kept, m[1]+"@"+m[2])
					continue
				}
			}
			dropped++
		}
		if len(kept) == 0 {
			return ""
		}
		return "[[" + strings.Join(kept, ", ") + "]]"
	})
	return out, dropped
}

func nearLine(times []int, t int) bool {
	for _, s := range times {
		if abs(s-t) <= citeSlack {
			return true
		}
	}
	return false
}

// notFound is the reply to a question no recording was picked for, in the question's script.
func notFound(question string) string {
	switch {
	case strings.ContainsFunc(question, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana) }):
		return "録音の中に関連する内容が見つかりませんでした。"
	case strings.ContainsFunc(question, func(r rune) bool { return unicode.Is(unicode.Han, r) }):
		return "在你的錄音裡找不到相關內容。"
	default:
		return "I couldn't find anything about this in your recordings."
	}
}

// ungroundedNumbers lists the numbers in a summary (citations left out) that the transcript never says.
// ponytail: digits only; a summary writing 3,000 for a spoken 三千 is reported too. Normalize numerals if this feeds the UI.
func ungroundedNumbers(summary, transcript string) []string {
	said := map[string]bool{}
	for _, n := range numberRe.FindAllString(lineTimeRe.ReplaceAllString(transcript, ""), -1) {
		said[strings.ReplaceAll(n, ",", "")] = true
	}
	var out []string
	for _, n := range numberRe.FindAllString(citeRe.ReplaceAllString(summary, ""), -1) {
		if k := strings.ReplaceAll(n, ",", ""); !said[k] {
			out = append(out, n)
			said[k] = true // report each once
		}
	}
	return out
}

var ownerSplitRe = regexp.MustCompile(`\s*(?:、|,|，|/|＆|&| 和 | and )\s*`)

// knownOwner keeps the names in owner that the transcript mentions (speaker names are in every line), plus the
// user themselves; "" when none is left.
func knownOwner(owner, transcript, me string) string {
	var kept []string
	for name := range strings.SplitSeq(ownerSplitRe.ReplaceAllString(owner, "、"), "、") {
		bare := strings.TrimSpace(strings.NewReplacer("（我）", "", "(我)", "").Replace(name))
		switch {
		case bare == "":
		case bare == "我", me != "" && bare == me, strings.Contains(transcript, bare):
			kept = append(kept, strings.TrimSpace(name))
		}
	}
	return strings.Join(kept, "、")
}

// drifted reports a proofread line that grew or shrank too much to be a proofread: the model rewrote it.
// Counts letters and digits only, so punctuation and spacing fixes never count.
func drifted(raw, clean string) bool {
	count := func(s string) int {
		n := 0
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				n++
			}
		}
		return n
	}
	a, b := count(raw), count(clean)
	return a >= 10 && (float64(b) < float64(a)*0.6 || float64(b) > float64(a)*1.5)
}
