# picojs

test262 のテストを 1 件だけ正直に通すことを目標に、Go の標準ライブラリだけでゼロから書いた最小の JS エンジンと、test262 のランナーです。

- `lexer.go`・`parser.go`・`interp.go`: エンジン本体（パッケージ `picojs`。字句解析・構文解析・評価器）
- `runner/`: test262 のランナー（メタデータの読み取り・ソースの組み立て・合否の判定）と、エンジンをつなぐ部分
- `test262/`: [tc39/test262](https://github.com/tc39/test262) の submodule（`b0f0d09` に固定）

## 使い方

```shell
make setup     # test262 の submodule を取得する
make run-one   # 選んだ 1 件を実行する
# pass=1 fail=0 skip=0
```

`make help` でコマンドの一覧を表示します。

| コマンド | 内容 |
|---|---|
| `make setup` | test262 の submodule を取得する（固定したコミットを depth 1 で） |
| `make build` | picojs をつないだランナーを `bin/picojs` にビルドする |
| `make test` / `make vet` | Go の単体テスト / `go vet` |
| `make run-one` | 選んだ 1 件（`language/expressions/unary-plus/11.4.6-2-1.js`）を実行する |
| `make run-simple` | `features`・`includes` の無いテスト（language・built-ins・annexB）を実行する |
| `make run-all` | language と built-ins をすべて実行する（module・async は飛ばす） |
| `make run-fakes` | 偽のエンジン（null・alwaysSyntax）で、末尾到達チェックの有無による合格数を比べる |
| `make run TESTS=... FLAGS=...` | 任意のテストを任意のフラグで実行する（例: `make run TESTS=language/asi FLAGS="-reached -v"`） |
| `make clean` | `bin/` を消す |

ランナーのフラグは次のとおりです。

| フラグ | 意味 |
|---|---|
| `-test262` | test262 のディレクトリ（既定は `test262`） |
| `-reached` | negative でないテストは、末尾まで実行されたことも合格の条件にする |
| `-simple` | `features`・`includes` のあるテストを飛ばす |
| `-v` | 不合格の理由を表示する |
