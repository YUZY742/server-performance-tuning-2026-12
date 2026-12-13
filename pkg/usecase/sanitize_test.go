package usecase

import (
	"math/rand"
	"regexp"
	"strings"
	"testing"
)

func TestSanitizeText(t *testing.T) {
	tests := map[string]struct{ in, want string }{
		"HTML タグを取り除く":        {"<b>これは</b>第1話です。", "これは第1話です。"},
		"文字参照は元の文字に戻す":        {"A&amp;B &lt;3 &quot;x&quot; it&#39;s", `A&B <3 "x" it's`},
		"戻した < はタグとして扱わない":    {"&lt;b&gt;太字&lt;/b&gt;", "<b>太字</b>"},
		"知らない & はそのまま":        {"AT&T &copy;", "AT&T &copy;"},
		"閉じていない < は残す":        {"a < b", "a < b"},
		"空のタグ <> は残す (旧と同じ)":  {"a<>b", "a<>b"},
		"制御文字を取り除く":           {"a\tb\nc\x7f", "abc"},
		"連続する空白をまとめる":         {"a   b", "a b"},
		"タグや制御文字をはさんだ空白もまとめる": {"a <i></i>\t b", "a b"},
		"前後の空白を落とす":           {"  a b \n", "a b"},
		"普通の文章は変えない":          {"これは作品0999のシーズン1の第1話です。", "これは作品0999のシーズン1の第1話です。"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := sanitizeText(tt.in); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// 文字参照を含まない文章では、以前の正規表現版と同じ結果になることを、ランダムな文章で確かめる。
func TestSanitizeTextMatchesRegexVersion(t *testing.T) {
	old := func(s string) string {
		s = regexp.MustCompile(`<[^>]+>`).ReplaceAllString(s, "")
		s = regexp.MustCompile(`[\x00-\x1f\x7f]`).ReplaceAllString(s, "")
		s = regexp.MustCompile(`\s{2,}`).ReplaceAllString(s, " ")
		return strings.TrimSpace(s)
	}
	parts := []string{"a", "あ", " ", "  ", "\t", "\n", "<", ">", "<b>", "</i>", "x<y", "\x7f", "話", "\x01"}
	rnd := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		var b strings.Builder
		for j := rnd.Intn(12); j >= 0; j-- {
			b.WriteString(parts[rnd.Intn(len(parts))])
		}
		in := b.String()
		if got, want := sanitizeText(in), old(in); got != want {
			t.Fatalf("in %q: got %q, want %q", in, got, want)
		}
	}
}

func BenchmarkSanitizeText(b *testing.B) {
	s := strings.Repeat("ある日、<b>主人公</b>は &amp; 不思議な  扉を見つける。\t", 6)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		for j := 0; j < 43; j++ {
			_ = sanitizeText(s)
		}
	}
}
