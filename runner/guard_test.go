package main

import (
	"slices"
	"testing"
)

func TestCheckCitations(t *testing.T) {
	starts := lineStarts([]askDoc{
		{ID: 12, Transcript: "[03:45] Amy: 先做匯出\n[75:10] Ken: 一月上線"},
		{ID: 5, Transcript: "[00:02] Sammy: 好"},
	})
	for _, c := range []struct {
		in, want string
		dropped  int
	}{
		{"先做匯出[[12@03:45]]", "先做匯出[[12@03:45]]", 0},
		{"差幾秒也算[[12@03:48]]", "差幾秒也算[[12@03:48]]", 0},
		{"超過一小時[[12@1:15:10]]", "超過一小時[[12@1:15:10]]", 0},
		{"時間不對[[12@20:00]]", "時間不對", 1},
		{"沒讀過的錄音[[99@03:45]]", "沒讀過的錄音", 1},
		{"一起[[12@03:45, 99@00:01]][[5@00:02]]", "一起[[12@03:45]][[5@00:02]]", 1},
		{"不是引用[[亂寫]]", "不是引用", 1},
	} {
		got, n := checkCitations(c.in, starts)
		if got != c.want || n != c.dropped {
			t.Errorf("checkCitations(%q) = %q, %d; want %q, %d", c.in, got, n, c.want, c.dropped)
		}
	}
}

func TestNotFound(t *testing.T) {
	for q, want := range map[string]string{
		"上週週會決定了什麼？":          "在你的錄音裡找不到相關內容。",
		"先週の会議で何を決めた？":        "録音の中に関連する内容が見つかりませんでした。",
		"What did we decide?": "I couldn't find anything about this in your recordings.",
	} {
		if got := notFound(q); got != want {
			t.Errorf("notFound(%q) = %q, want %q", q, got, want)
		}
	}
}

func TestUngroundedNumbers(t *testing.T) {
	tr := "[03:45] Amy: 預算 1,200 元，成長 15%\n[04:00] Ken: 兩週完成"
	got := ungroundedNumbers("預算 1200 元[[3@03:45]]，成長 15%，報價 3,000 元、3000 元", tr)
	if want := []string{"3,000"}; !slices.Equal(got, want) {
		t.Errorf("ungroundedNumbers = %q, want %q (timestamps and citations must not count)", got, want)
	}
}

func TestKnownOwner(t *testing.T) {
	tr := "[00:01] Sammy: 我來整理\n[00:05] Speaker 2: 請 Amy 確認"
	for owner, want := range map[string]string{
		"Sammy":       "Sammy",
		"Amy":         "Amy",
		"Speaker 2":   "Speaker 2",
		"Lin（我）":      "Lin（我）",
		"我":           "我",
		"Bob":         "",
		"未指定":         "",
		"Amy、Bob":     "Amy",
		"Sammy 和 Amy": "Sammy、Amy",
		"":            "",
	} {
		if got := knownOwner(owner, tr, "Lin"); got != want {
			t.Errorf("knownOwner(%q) = %q, want %q", owner, got, want)
		}
	}
}

func TestDrifted(t *testing.T) {
	for _, c := range []struct {
		raw, clean string
		want       bool
	}{
		{"我們下週先做匯出功能然後權限延到一月", "我們下週先做匯出功能，然後權限延到一月。", false},
		{"我们下周先做导出功能然后权限延到一月", "我們下週先做匯出功能，然後權限延到一月。", false}, // 簡轉繁: same length
		{"我們下週先做匯出功能然後權限延到一月", "下週做匯出。", true},
		{"好", "好的我知道了沒有問題", false}, // too short to judge
		{"我們下週先做匯出功能", "我們下週先做匯出功能，另外也要準備第四季的完整路線圖給全組", true},
	} {
		if got := drifted(c.raw, c.clean); got != c.want {
			t.Errorf("drifted(%q, %q) = %v, want %v", c.raw, c.clean, got, c.want)
		}
	}
}
