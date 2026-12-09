package main

import (
	"errors"
	"slices"
	"strings"
)

// Meta は、テストファイルのメタデータ（frontmatter）のうち、ランナーが使うキーだけを持つ。
type Meta struct {
	Flags    []string  // 実行方法の指定（onlyStrict, noStrict, raw, module, async など）
	Includes []string  // assert.js と sta.js の後に読み込む harness のファイル
	Features []string  // テストが使う ES2015 以降の機能の名前
	Negative *Negative // 例外を期待するテストなら非 nil
}

// Negative は、期待する例外の段階と、例外のコンストラクタの名前。
type Negative struct {
	Phase string // "parse", "resolution", "runtime" のどれか
	Type  string // "SyntaxError", "Test262Error" など
}

func (m Meta) Has(flag string) bool { return slices.Contains(m.Flags, flag) }

// list は、リストを値に持つキーの格納先を返す。
func (m *Meta) list(key string) *[]string {
	switch key {
	case "flags":
		return &m.Flags
	case "includes":
		return &m.Includes
	case "features":
		return &m.Features
	}
	return nil
}

// parseMeta は /*--- と ---*/ の間を 1 行ずつ読む。
// YAML のすべてではなく、test262 のメタデータに出てくる書き方だけを扱う。
//
//	flags: [onlyStrict]      … 1 行のリスト
//	includes:                … 複数行のリスト
//	  - compareArray.js
//	negative:                … 入れ子のマップ
//	  phase: parse
//	  type: SyntaxError
func parseMeta(src string) (Meta, error) {
	var m Meta
	_, rest, ok := strings.Cut(src, "/*---")
	if !ok {
		return m, errors.New("frontmatter が無い")
	}
	fm, _, ok := strings.Cut(rest, "---*/")
	if !ok {
		return m, errors.New("frontmatter が閉じていない")
	}
	// 改行が CR だけのテストファイルもあるので、行の区切りをそろえてから分ける
	fm = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(fm)
	key := "" // いま読んでいるトップレベルのキー
	for _, line := range strings.Split(fm, "\n") {
		text := strings.TrimSpace(line)
		if text == "" {
			continue
		}
		indented := line[0] == ' ' || line[0] == '\t'
		if !indented {
			// トップレベルの "key: value"
			k, v, _ := strings.Cut(text, ":")
			key, v = k, strings.TrimSpace(v)
			if l := m.list(key); l != nil && strings.HasPrefix(v, "[") {
				*l = inlineList(v)
			}
			if key == "negative" {
				m.Negative = &Negative{}
			}
			continue
		}
		// インデントされた行は、直前のトップレベルのキーの続き
		if l := m.list(key); l != nil {
			if item, ok := strings.CutPrefix(text, "-"); ok {
				*l = append(*l, strings.TrimSpace(item))
			}
		} else if key == "negative" {
			k, v, _ := strings.Cut(text, ":")
			switch k {
			case "phase":
				m.Negative.Phase = strings.TrimSpace(v)
			case "type":
				m.Negative.Type = strings.TrimSpace(v)
			}
		}
		// description などの続きの行は読み飛ばす
	}
	if m.Negative != nil && (m.Negative.Phase == "" || m.Negative.Type == "") {
		return m, errors.New("negative に phase か type が無い")
	}
	return m, nil
}

// inlineList は "[a, b]" を []string{"a", "b"} にする。
func inlineList(v string) []string {
	v = strings.TrimSuffix(strings.TrimPrefix(v, "["), "]")
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
