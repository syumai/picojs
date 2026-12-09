// Package minijs は、test262 の 1 ケースを通すためだけの最小の JS エンジン。
package minijs

import (
	"fmt"
	"strings"
)

type tokKind int

const (
	tEOF tokKind = iota
	tIdent
	tNum
	tStr
	tPunct
)

type token struct {
	kind tokKind
	text string // 識別子・記号はそのまま、文字列はエスケープを解いた中身
	num  float64
	nl   bool // 直前に改行があったか（ASI に使う）
}

// 長いものから順に並べる（最長一致）
var puncts = []string{
	"===", "!==", "==", "!=", "<=", ">=", "&&", "||", "++", "--", "+=", "-=",
	"{", "}", "(", ")", "[", "]", ";", ",", ".", "?", ":",
	"=", "<", ">", "+", "-", "*", "/", "%", "!",
}

// SyntaxError は構文の誤り。NotImplemented は、正しいかもしれないが未対応のもの。
type SyntaxError struct{ Msg string }
type NotImplemented struct{ Msg string }

func (e *SyntaxError) Error() string    { return "SyntaxError: " + e.Msg }
func (e *NotImplemented) Error() string { return "NotImplemented: " + e.Msg }

func tokenize(src string) ([]token, error) {
	var toks []token
	nl := false
	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case lineTerminatorLen(src[i:]) > 0:
			nl = true
			i += lineTerminatorLen(src[i:])
		case c == ' ' || c == '\t':
			i++
		case strings.HasPrefix(src[i:], "//"):
			// 1 行コメントは、次の行終端子（LF・CR・U+2028・U+2029）の手前で終わる
			for i < len(src) && lineTerminatorLen(src[i:]) == 0 {
				i++
			}
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return nil, &SyntaxError{"unterminated comment"}
			}
			if strings.ContainsAny(src[i:i+2+end], "\n\r\u2028\u2029") {
				nl = true
			}
			i += 2 + end + 2
		case isIdentStart(c):
			j := i
			for j < len(src) && (isIdentStart(src[j]) || isDigit(src[j])) {
				j++
			}
			toks = append(toks, token{kind: tIdent, text: src[i:j], nl: nl})
			i, nl = j, false
		case isDigit(c):
			j := i
			for j < len(src) && isDigit(src[j]) {
				j++
			}
			if j < len(src) && (src[j] == '.' || src[j] == 'e' || src[j] == 'E' || src[j] == 'x' || src[j] == 'X') {
				return nil, &NotImplemented{"numeric literal other than decimal integers"}
			}
			var n float64
			for _, d := range src[i:j] {
				n = n*10 + float64(d-'0')
			}
			toks = append(toks, token{kind: tNum, num: n, text: src[i:j], nl: nl})
			i, nl = j, false
		case c == '"' || c == '\'':
			var b strings.Builder
			j := i + 1
			for ; j < len(src) && src[j] != c; j++ {
				if src[j] == '\n' {
					return nil, &SyntaxError{"unterminated string"}
				}
				if src[j] == '\\' {
					return nil, &NotImplemented{"escape sequence in string"}
				}
				b.WriteByte(src[j])
			}
			if j >= len(src) {
				return nil, &SyntaxError{"unterminated string"}
			}
			toks = append(toks, token{kind: tStr, text: b.String(), nl: nl})
			i, nl = j+1, false
		default:
			p := ""
			for _, cand := range puncts {
				if strings.HasPrefix(src[i:], cand) {
					p = cand
					break
				}
			}
			if p == "" {
				return nil, &NotImplemented{fmt.Sprintf("character %q", c)}
			}
			toks = append(toks, token{kind: tPunct, text: p, nl: nl})
			i, nl = i+len(p), false
		}
	}
	return append(toks, token{kind: tEOF, nl: true}), nil
}

// lineTerminatorLen は、s が行終端子で始まるならそのバイト数を、そうでなければ 0 を返す。
func lineTerminatorLen(s string) int {
	switch {
	case strings.HasPrefix(s, "\r\n"):
		return 2
	case s[0] == '\n' || s[0] == '\r':
		return 1
	case strings.HasPrefix(s, "\u2028"), strings.HasPrefix(s, "\u2029"):
		return 3
	}
	return 0
}

func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z')
}
func isDigit(c byte) bool { return '0' <= c && c <= '9' }
