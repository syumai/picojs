TEST262 := test262
BIN     := bin
# run で実行するテスト（test262/test からの相対パス。複数可）
TESTS   ?= language/expressions/unary-plus/11.4.6-2-1.js
# run に渡すランナーのフラグ
FLAGS   ?= -reached

.PHONY: help setup build build-fakes test vet run run-one run-simple run-all run-fakes clean

help: ## コマンドの一覧を表示する
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-12s %s\n", $$1, $$2}'

setup: ## test262 の submodule を取得する（固定したコミットを depth 1 で）
	git submodule update --init --depth 1 $(TEST262)

build: ## picojs をつないだランナーをビルドする
	go build -o $(BIN)/picojs ./runner

build-fakes: ## 偽のエンジン（null・alwaysSyntax）をつないだランナーをビルドする
	go build -tags null -o $(BIN)/null ./runner
	go build -tags alwaysSyntax -o $(BIN)/alwaysSyntax ./runner

test: ## Go の単体テストを実行する
	go test ./...

vet: ## go vet を実行する
	go vet ./...

run: build ## TESTS のテストを FLAGS で実行する（例: make run TESTS=language/asi FLAGS="-reached -v"）
	$(BIN)/picojs -test262 $(TEST262) $(FLAGS) $(TESTS)

run-one: build ## 選んだ 1 件を実行する
	$(BIN)/picojs -test262 $(TEST262) -reached language/expressions/unary-plus/11.4.6-2-1.js

run-simple: build ## features・includes の無いテスト（language・built-ins・annexB）を実行する
	$(BIN)/picojs -test262 $(TEST262) -reached -simple language built-ins annexB

run-all: build ## language と built-ins をすべて実行する（module・async は飛ばす）
	$(BIN)/picojs -test262 $(TEST262) -reached language built-ins

run-fakes: build-fakes ## 偽のエンジンで、末尾到達チェックの有無による合格数を比べる
	@for e in null alwaysSyntax; do \
	  for f in "" -reached; do \
	    printf '%-13s %-9s ' $$e "$${f:-(なし)}"; $(BIN)/$$e -test262 $(TEST262) $$f language built-ins; \
	  done; \
	done

clean: ## ビルドしたバイナリを消す
	rm -rf $(BIN)
