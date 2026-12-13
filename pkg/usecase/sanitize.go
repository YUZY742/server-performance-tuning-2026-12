package usecase

import "strings"

// sanitizeText は、外部から取り込んだ文章 (説明文や表示名) を、画面に出せる形に整える。
// HTML タグと制御文字を取り除き、文字参照 (&amp; など) は元の文字に戻し、連続する空白を 1 つにまとめる。
//
// 以前は正規表現を呼ぶたびに 4 つ作り、文字列を 4 回なめ直していた (基礎課題 #5)。
// ここでは正規表現を使わず、1 回なめるだけで同じことをする。
func sanitizeText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := false
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '<':
			// <...> を 1 つのタグとして飛ばす (旧: <[^>]+>)。閉じていなければ、そのまま文字として残す
			if j := strings.IndexByte(s[i+1:], '>'); j > 0 {
				i += j + 2
				continue
			}
		case c == '&':
			if r, n := decodeEntity(s[i:]); n > 0 {
				b.WriteByte(r)
				lastSpace = false
				i += n
				continue
			}
		case c < 0x20 || c == 0x7f:
			// 制御文字 (タブ・改行を含む) は取り除く (旧: [\x00-\x1f\x7f])
			i++
			continue
		case c == ' ':
			// 連続する空白は 1 つにまとめる (旧: \s{2,})
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
			i++
			continue
		}
		b.WriteByte(c)
		lastSpace = false
		i++
	}
	return strings.TrimSpace(b.String())
}

var entities = []struct {
	name string
	char byte
}{
	{"&amp;", '&'}, {"&lt;", '<'}, {"&gt;", '>'}, {"&quot;", '"'}, {"&#39;", '\''},
}

// decodeEntity は、s の先頭が対応する文字参照なら、その文字と長さを返す。
func decodeEntity(s string) (byte, int) {
	for _, e := range entities {
		if strings.HasPrefix(s, e.name) {
			return e.char, len(e.name)
		}
	}
	return 0, 0
}

func sanitizeListEpisodes(resp *ListEpisodesResponse) {
	for _, e := range resp.Episodes {
		e.DisplayName = sanitizeText(e.DisplayName)
		e.Description = sanitizeText(e.Description)
	}
	for _, s := range resp.Series {
		s.DisplayName = sanitizeText(s.DisplayName)
		s.Description = sanitizeText(s.Description)
	}
	for _, s := range resp.Seasons {
		s.DisplayName = sanitizeText(s.DisplayName)
	}
}
