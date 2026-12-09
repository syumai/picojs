# minimum-js-engine

test262 のテストを 1 件だけ正直に通すことを目標に、Go の標準ライブラリだけでゼロから書いた最小の JS エンジンと、test262 のランナーです。

- `minijs/`: エンジン本体（字句解析 `lexer.go`・構文解析 `parser.go`・評価器 `interp.go`）
- `runner/`: test262 のランナー（メタデータの読み取り・ソースの組み立て・合否の判定）と、エンジンをつなぐ部分

## 使い方

```shell
git clone --depth 1 https://github.com/tc39/test262.git ../test262
go build -o runner/runner ./runner
./runner/runner -test262 ../test262 -reached language/expressions/unary-plus/11.4.6-2-1.js
# pass=1 fail=0 skip=0
```

| フラグ | 意味 |
|---|---|
| `-test262` | test262 のディレクトリ（既定は `../test262`） |
| `-reached` | negative でないテストは、末尾まで実行されたことも合格の条件にする |
| `-simple` | `features`・`includes` のあるテストを飛ばす |
| `-v` | 不合格の理由を表示する |

ビルドタグで、差し込むエンジンを切り替えられます。タグなしは `minijs`、`-tags null` は何もしないエンジン、`-tags alwaysSyntax` は常に構文エラーを返すエンジンです。

```shell
go test ./...
```
