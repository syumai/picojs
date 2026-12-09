package main

import (
	"errors"
	"fmt"
)

// JSError は、エンジンが投げた例外を「どの段階で・どのコンストラクタの名前で」で表す。
type JSError struct {
	Phase string // "parse" か "runtime"
	Name  string // "SyntaxError", "Test262Error" など
	Msg   string
}

func (e *JSError) Error() string { return e.Phase + ": " + e.Name + ": " + e.Msg }

// Outcome は、エンジンで 1 回実行した結果。
type Outcome struct {
	Err     error // 捕捉されなかった例外。無ければ nil
	Reached bool  // 末尾の印が print されたか
}

// judge は 1 回の実行の合否を決める。不合格なら理由も返す。
// requireReached が真なら、negative でないテストは末尾まで到達したことも条件にする。
func judge(m Meta, o Outcome, requireReached bool) (bool, string) {
	if m.Negative == nil {
		switch {
		case o.Err != nil:
			return false, "例外が出た: " + o.Err.Error()
		case requireReached && !o.Reached:
			return false, "末尾まで到達していない"
		}
		return true, ""
	}
	var je *JSError
	switch {
	case o.Err == nil:
		return false, "例外が出なかった"
	case !errors.As(o.Err, &je):
		return false, "JS の例外ではない: " + o.Err.Error()
	case je.Phase != m.Negative.Phase:
		return false, fmt.Sprintf("段階が違う: %s を期待したが %v", m.Negative.Phase, je)
	case je.Name != m.Negative.Type:
		return false, fmt.Sprintf("型が違う: %s を期待したが %v", m.Negative.Type, je)
	}
	return true, ""
}
