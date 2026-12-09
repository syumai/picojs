package main

import "strings"

// reachedMark は、テストの末尾まで実行されたことを確かめるための印。
const reachedMark = "__TEST262_REACHED__"

// Run は、エンジンに渡す 1 回分の実行。
type Run struct {
	Strict bool   // strict モードで実行するか
	Src    string // エンジンに渡すソースの全体
}

// modes は、フラグから「strict で実行するか」の並びを決める。
// フラグが無ければ、非 strict と strict の 2 回。
func modes(m Meta) []bool {
	switch {
	case m.Has("raw"), m.Has("noStrict"):
		return []bool{false}
	case m.Has("onlyStrict"):
		return []bool{true}
	}
	return []bool{false, true}
}

// buildRuns は、テストファイルから実行の並びを組み立てる。
// readHarness は harness/ の下のファイルを名前で読む関数。
// reached が真なら、negative でないテストの末尾に印を print する 1 行を足す。
func buildRuns(m Meta, test string, readHarness func(name string) (string, error), reached bool) ([]Run, error) {
	var b strings.Builder
	if !m.Has("raw") {
		// assert.js → sta.js → includes の順に、テストと同じスクリプトへ連結する
		names := append([]string{"assert.js", "sta.js"}, m.Includes...)
		for _, name := range names {
			s, err := readHarness(name)
			if err != nil {
				return nil, err
			}
			b.WriteString(s)
			b.WriteString("\n")
		}
	}
	b.WriteString(test)
	if reached && m.Negative == nil {
		b.WriteString("\n;print(\"" + reachedMark + "\");\n")
	}
	body := b.String()

	var runs []Run
	for _, strict := range modes(m) {
		src := body
		if strict {
			// ディレクティブはプログラムの先頭でなければ効かないので、harness よりも前に置く
			src = "\"use strict\";\n" + src
		}
		runs = append(runs, Run{Strict: strict, Src: src})
	}
	return runs, nil
}
