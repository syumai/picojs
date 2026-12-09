// test262 の最小ランナー。エンジンは Engine インターフェースの裏に隠す。
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Engine は 1 回の実行ごとに新しい realm でソースを評価する。
// print はホストの print 関数（test262 が必須とするもの）の行き先。
type Engine interface {
	Run(src string, print func(string)) error // 成功なら nil、例外なら *JSError
}

// Options は、ランナーの動きを変える指定。
type Options struct {
	Simple  bool // features・includes のあるテストを飛ばす
	Reached bool // 末尾到達チェックをする
}

// skipReason は、このランナーが扱わないテストなら理由を返す。
func skipReason(m Meta, opt Options) string {
	switch {
	case m.Has("module"):
		return "module"
	case m.Has("async"):
		return "async"
	case opt.Simple && len(m.Features) > 0:
		return "features"
	case opt.Simple && len(m.Includes) > 0:
		return "includes"
	}
	return ""
}

// runTest は 1 件のテストを実行する。すべての実行に合格したときだけ合格。
// 戻り値の reasons は、不合格だった実行ごとの理由。
func runTest(eng Engine, src string, readHarness func(string) (string, error), opt Options) (pass bool, skip string, reasons []string, err error) {
	m, err := parseMeta(src)
	if err != nil {
		return false, "", nil, err
	}
	if skip = skipReason(m, opt); skip != "" {
		return false, skip, nil, nil
	}
	runs, err := buildRuns(m, src, readHarness, opt.Reached)
	if err != nil {
		return false, "", nil, err
	}
	pass = true
	for _, r := range runs {
		var o Outcome
		o.Err = eng.Run(r.Src, func(s string) { o.Reached = o.Reached || s == reachedMark })
		if ok, why := judge(m, o, opt.Reached); !ok {
			pass = false
			reasons = append(reasons, fmt.Sprintf("strict=%v: %s", r.Strict, why))
		}
	}
	return pass, "", reasons, nil
}

func main() {
	root := flag.String("test262", "../test262", "test262 のディレクトリ")
	var opt Options
	flag.BoolVar(&opt.Simple, "simple", false, "features・includes のあるテストを飛ばす")
	flag.BoolVar(&opt.Reached, "reached", false, "negative でないテストは、末尾まで実行されたことも合格の条件にする")
	verbose := flag.Bool("v", false, "不合格の理由を表示")
	flag.Parse()

	readHarness := func(name string) (string, error) {
		b, err := os.ReadFile(filepath.Join(*root, "harness", name))
		return string(b), err
	}
	eng := newEngine()
	var pass, fail, skip int
	for _, arg := range flag.Args() {
		err := filepath.WalkDir(filepath.Join(*root, "test", arg), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			// _FIXTURE はほかのテストから読み込まれる部品で、単独では実行しない
			if d.IsDir() || !strings.HasSuffix(p, ".js") || strings.Contains(p, "_FIXTURE") {
				return nil
			}
			src, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			ok, skipped, reasons, err := runTest(eng, string(src), readHarness, opt)
			switch {
			case err != nil:
				return fmt.Errorf("%s: %w", p, err)
			case skipped != "":
				skip++
			case ok:
				pass++
			default:
				fail++
				if *verbose {
					for _, r := range reasons {
						fmt.Printf("FAIL %s (%s)\n", p, r)
					}
				}
			}
			return nil
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	fmt.Printf("pass=%d fail=%d skip=%d\n", pass, fail, skip)
}
