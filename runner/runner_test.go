package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParseMeta(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want Meta
	}{
		{
			name: "キーが無い",
			src:  "/*---\ndescription: x\n---*/\n",
			want: Meta{},
		},
		{
			name: "1 行のリスト",
			src:  "/*---\nflags: [onlyStrict, noStrict]\nfeatures: [Symbol]\n---*/",
			want: Meta{Flags: []string{"onlyStrict", "noStrict"}, Features: []string{"Symbol"}},
		},
		{
			name: "複数行のリスト",
			src:  "/*---\nincludes:\n  - compareArray.js\n  - propertyHelper.js\n---*/",
			want: Meta{Includes: []string{"compareArray.js", "propertyHelper.js"}},
		},
		{
			name: "negative",
			src:  "/*---\nnegative:\n  phase: parse\n  type: SyntaxError\nflags: [raw]\n---*/",
			want: Meta{Flags: []string{"raw"}, Negative: &Negative{Phase: "parse", Type: "SyntaxError"}},
		},
		{
			name: "description の続きの行は読まない",
			src:  "/*---\ndescription: |\n  flags: [raw]\n  - a.js\nincludes: [a.js]\n---*/",
			want: Meta{Includes: []string{"a.js"}},
		},
		{
			name: "改行が CR だけ",
			src:  "/*---\rflags: [onlyStrict]\rincludes: [a.js]\r---*/",
			want: Meta{Flags: []string{"onlyStrict"}, Includes: []string{"a.js"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseMeta(tt.src)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseMetaError(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"frontmatter が無い", "var x;"},
		{"閉じていない", "/*---\nflags: [raw]\n"},
		{"negative に type が無い", "/*---\nnegative:\n  phase: parse\n---*/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parseMeta(tt.src); err == nil {
				t.Error("エラーにならなかった")
			}
		})
	}
}

func TestBuildRuns(t *testing.T) {
	readHarness := func(name string) (string, error) { return "<" + name + ">", nil }
	const test = "TEST"
	const mark = "\n;print(\"" + reachedMark + "\");\n"
	tests := []struct {
		name    string
		meta    Meta
		reached bool
		want    []Run
	}{
		{
			name: "フラグ無しは非 strict と strict の 2 回",
			meta: Meta{},
			want: []Run{
				{false, "<assert.js>\n<sta.js>\nTEST"},
				{true, "\"use strict\";\n<assert.js>\n<sta.js>\nTEST"},
			},
		},
		{
			name: "includes は sta.js の後に書かれた順で",
			meta: Meta{Flags: []string{"noStrict"}, Includes: []string{"b.js", "a.js"}},
			want: []Run{{false, "<assert.js>\n<sta.js>\n<b.js>\n<a.js>\nTEST"}},
		},
		{
			name: "onlyStrict は strict の 1 回",
			meta: Meta{Flags: []string{"onlyStrict"}},
			want: []Run{{true, "\"use strict\";\n<assert.js>\n<sta.js>\nTEST"}},
		},
		{
			name: "raw は harness を読まず、非 strict の 1 回",
			meta: Meta{Flags: []string{"raw"}},
			want: []Run{{false, "TEST"}},
		},
		{
			name:    "末尾到達チェックの印",
			meta:    Meta{Flags: []string{"noStrict"}},
			reached: true,
			want:    []Run{{false, "<assert.js>\n<sta.js>\nTEST" + mark}},
		},
		{
			name:    "negative には印を足さない",
			meta:    Meta{Flags: []string{"noStrict"}, Negative: &Negative{"parse", "SyntaxError"}},
			reached: true,
			want:    []Run{{false, "<assert.js>\n<sta.js>\nTEST"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := buildRuns(tt.meta, test, readHarness, tt.reached)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestJudge(t *testing.T) {
	parseSyntax := &Negative{Phase: "parse", Type: "SyntaxError"}
	tests := []struct {
		name           string
		meta           Meta
		outcome        Outcome
		requireReached bool
		want           bool
	}{
		{"例外なし", Meta{}, Outcome{}, false, true},
		{"例外あり", Meta{}, Outcome{Err: &JSError{"runtime", "Test262Error", ""}}, false, false},
		{"末尾まで到達", Meta{}, Outcome{Reached: true}, true, true},
		{"末尾まで到達していない", Meta{}, Outcome{}, true, false},
		{"negative: 段階と型が一致", Meta{Negative: parseSyntax}, Outcome{Err: &JSError{"parse", "SyntaxError", ""}}, false, true},
		{"negative: 例外が出ない", Meta{Negative: parseSyntax}, Outcome{}, false, false},
		{"negative: 段階が違う", Meta{Negative: parseSyntax}, Outcome{Err: &JSError{"runtime", "SyntaxError", ""}}, false, false},
		{"negative: 型が違う", Meta{Negative: parseSyntax}, Outcome{Err: &JSError{"parse", "NotImplemented", ""}}, false, false},
		{"negative: JS の例外ではない", Meta{Negative: parseSyntax}, Outcome{Err: errors.New("boom")}, false, false},
		{"negative には末尾到達を求めない", Meta{Negative: parseSyntax}, Outcome{Err: &JSError{"parse", "SyntaxError", ""}}, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, why := judge(tt.meta, tt.outcome, tt.requireReached); got != tt.want {
				t.Errorf("got %v (%s), want %v", got, why, tt.want)
			}
		})
	}
}

// fakeEngine は、strict の実行かどうかで結果を変えられる偽のエンジン。
type fakeEngine struct {
	failStrict bool
	srcs       []string
}

func (e *fakeEngine) Run(src string, print func(string)) error {
	e.srcs = append(e.srcs, src)
	if e.failStrict && strings.HasPrefix(src, "\"use strict\";") {
		return &JSError{"runtime", "Test262Error", "strict で失敗"}
	}
	print(reachedMark)
	return nil
}

func TestRunTest(t *testing.T) {
	readHarness := func(string) (string, error) { return "", nil }
	tests := []struct {
		name       string
		src        string
		failStrict bool
		opt        Options
		wantPass   bool
		wantSkip   string
		wantRuns   int
	}{
		{"2 回とも合格", "/*---\n---*/", false, Options{}, true, "", 2},
		{"strict だけ失敗しても不合格", "/*---\n---*/", true, Options{}, false, "", 2},
		{"noStrict なら strict では実行しない", "/*---\nflags: [noStrict]\n---*/", true, Options{}, true, "", 1},
		{"module は飛ばす", "/*---\nflags: [module]\n---*/", false, Options{}, false, "module", 0},
		{"-simple なら includes のあるテストを飛ばす", "/*---\nincludes: [a.js]\n---*/", false, Options{Simple: true}, false, "includes", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			eng := &fakeEngine{failStrict: tt.failStrict}
			pass, skip, _, err := runTest(eng, tt.src, readHarness, tt.opt)
			if err != nil {
				t.Fatal(err)
			}
			if pass != tt.wantPass || skip != tt.wantSkip || len(eng.srcs) != tt.wantRuns {
				t.Errorf("got pass=%v skip=%q runs=%d, want pass=%v skip=%q runs=%d",
					pass, skip, len(eng.srcs), tt.wantPass, tt.wantSkip, tt.wantRuns)
			}
		})
	}
}
