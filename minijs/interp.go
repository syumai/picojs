package minijs

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ---- 値 ----

type Value interface{} // Undefined, bool, float64, string, *Object

type Undefined struct{}

type Object struct {
	props map[string]Value
	proto *Object
	fn    *FuncLit // JS の関数なら非 nil
	env   *Env     // 関数が閉じ込めた環境
	// Go で書いた関数なら非 nil
	native func(this Value, args []Value) (Value, error)
}

func newObject(proto *Object) *Object { return &Object{props: map[string]Value{}, proto: proto} }

func (o *Object) get(key string) Value {
	for p := o; p != nil; p = p.proto {
		if v, ok := p.props[key]; ok {
			return v
		}
	}
	return Undefined{}
}

// RuntimeError はエンジンの中で起きた例外（本来は ReferenceError などのオブジェクトを投げる）。
type RuntimeError struct{ Name, Msg string }

func (e *RuntimeError) Error() string { return e.Name + ": " + e.Msg }

// ---- 環境 ----

type Env struct {
	vars   map[string]Value
	parent *Env
}

func (e *Env) lookup(name string) (Value, bool) {
	for s := e; s != nil; s = s.parent {
		if v, ok := s.vars[name]; ok {
			return v, true
		}
	}
	return nil, false
}

func (e *Env) assign(name string, v Value) {
	for s := e; s != nil; s = s.parent {
		if _, ok := s.vars[name]; ok {
			s.vars[name] = v
			return
		}
	}
	root := e
	for root.parent != nil {
		root = root.parent
	}
	root.vars[name] = v // 非 strict では宣言の無い代入はグローバルに作られる
}

// ---- 実行 ----

type Interp struct {
	global    *Env
	objProto  *Object
	funcProto *Object
}

// Exec は新しい realm を作って、構文解析済みのプログラムを評価する。print はホストの print 関数。
func Exec(prog *Program, print func(string)) error {
	in := &Interp{global: &Env{vars: map[string]Value{}}}
	in.objProto = newObject(nil)
	in.funcProto = newObject(in.objProto)
	in.global.vars["undefined"] = Undefined{}
	in.global.vars["print"] = in.nativeFunc(func(_ Value, args []Value) (Value, error) {
		s, ok := args[0].(string)
		if !ok {
			return nil, &NotImplemented{"print with a non-string argument"}
		}
		print(s)
		return Undefined{}, nil
	})
	_, _, err := in.execBlock(prog.Body, in.global)
	return err
}

func (in *Interp) nativeFunc(f func(Value, []Value) (Value, error)) *Object {
	o := newObject(in.funcProto)
	o.native = f
	return o
}

// makeFunc は関数オブジェクトを作る。prototype プロパティも最初から付ける。
func (in *Interp) makeFunc(f *FuncLit, env *Env) *Object {
	o := newObject(in.funcProto)
	o.fn, o.env = f, env
	proto := newObject(in.objProto)
	proto.props["constructor"] = o
	o.props["prototype"] = proto
	return o
}

type ctrl int

const (
	normal ctrl = iota
	returned
)

// execBlock は関数宣言を先に束縛（巻き上げ）してから、文を順に実行する。
func (in *Interp) execBlock(body []Node, env *Env) (ctrl, Value, error) {
	for _, s := range body {
		if d, ok := s.(*FuncDecl); ok {
			env.vars[d.Fn.Name] = in.makeFunc(d.Fn, env)
		}
	}
	for _, s := range body {
		c, v, err := in.exec(s, env)
		if err != nil || c != normal {
			return c, v, err
		}
	}
	return normal, nil, nil
}

func (in *Interp) exec(s Node, env *Env) (ctrl, Value, error) {
	switch s := s.(type) {
	case *FuncDecl, *EmptyStmt:
		return normal, nil, nil
	case *ExprStmt:
		_, err := in.eval(s.X, env)
		return normal, nil, err
	case *ReturnStmt:
		var v Value = Undefined{}
		if s.X != nil {
			var err error
			if v, err = in.eval(s.X, env); err != nil {
				return normal, nil, err
			}
		}
		return returned, v, nil
	case *IfStmt:
		c, err := in.eval(s.Cond, env)
		if err != nil {
			return normal, nil, err
		}
		b, ok := c.(bool)
		if !ok {
			return normal, nil, &NotImplemented{"ToBoolean of non-boolean"}
		}
		if b {
			return in.exec(s.Then, env)
		} else if s.Else != nil {
			return in.exec(s.Else, env)
		}
		return normal, nil, nil
	case *BlockStmt:
		return in.execBlock(s.Body, env)
	case *TryStmt:
		c, v, err := in.execBlock(s.Block.Body, env)
		if err != nil || s.Finally != nil {
			return normal, nil, &NotImplemented{"catch or finally"}
		}
		return c, v, nil
	}
	return normal, nil, &NotImplemented{fmt.Sprintf("statement %T", s)}
}

func (in *Interp) eval(x Node, env *Env) (Value, error) {
	switch x := x.(type) {
	case *NumLit:
		return x.V, nil
	case *StrLit:
		return x.V, nil
	case *Ident:
		if v, ok := env.lookup(x.Name); ok {
			return v, nil
		}
		return nil, &RuntimeError{"ReferenceError", x.Name + " is not defined"}
	case *FuncLit:
		return in.makeFunc(x, env), nil
	case *MemberExpr:
		o, key, err := in.ref(x, env)
		if err != nil {
			return nil, err
		}
		return o.get(key), nil
	case *AssignExpr:
		v, err := in.eval(x.V, env)
		if err != nil {
			return nil, err
		}
		if x.Op != "=" {
			return nil, &NotImplemented{"operator " + x.Op}
		}
		switch t := x.Target.(type) {
		case *Ident:
			env.assign(t.Name, v)
		case *MemberExpr:
			o, key, err := in.ref(t, env)
			if err != nil {
				return nil, err
			}
			o.props[key] = v
		}
		return v, nil
	case *CallExpr:
		return in.call(x, env)
	case *UnaryExpr:
		v, err := in.eval(x.X, env)
		if err != nil {
			return nil, err
		}
		if x.Op != "+" {
			return nil, &NotImplemented{"unary " + x.Op}
		}
		return toNumber(v)
	case *BinaryExpr:
		return in.binary(x, env)
	}
	return nil, &NotImplemented{fmt.Sprintf("expression %T", x)}
}

// ref はメンバー参照のオブジェクトとキーを求める。
func (in *Interp) ref(m *MemberExpr, env *Env) (*Object, string, error) {
	ov, err := in.eval(m.Obj, env)
	if err != nil {
		return nil, "", err
	}
	o, ok := ov.(*Object)
	if !ok {
		return nil, "", &NotImplemented{"property access on a primitive"}
	}
	k, ok := m.Prop.(*StrLit)
	if !ok {
		return nil, "", &NotImplemented{"computed property access"}
	}
	return o, k.V, nil
}

func (in *Interp) call(c *CallExpr, env *Env) (Value, error) {
	fv, err := in.eval(c.Callee, env)
	if err != nil {
		return nil, err
	}
	f, ok := fv.(*Object)
	if !ok || (f.fn == nil && f.native == nil) {
		return nil, &RuntimeError{"TypeError", "not a function"}
	}
	args := make([]Value, len(c.Args))
	for i, a := range c.Args {
		if args[i], err = in.eval(a, env); err != nil {
			return nil, err
		}
	}
	if f.native != nil {
		return f.native(Undefined{}, args)
	}
	fenv := &Env{vars: map[string]Value{}, parent: f.env}
	for i, p := range f.fn.Params {
		if i < len(args) {
			fenv.vars[p] = args[i]
		} else {
			fenv.vars[p] = Undefined{}
		}
	}
	ctl, v, err := in.execBlock(f.fn.Body, fenv)
	if err != nil {
		return nil, err
	}
	if ctl == returned {
		return v, nil
	}
	return Undefined{}, nil
}

func (in *Interp) binary(b *BinaryExpr, env *Env) (Value, error) {
	l, err := in.eval(b.L, env)
	if err != nil {
		return nil, err
	}
	if b.Op == "||" {
		lb, ok := l.(bool)
		if !ok {
			return nil, &NotImplemented{"ToBoolean of non-boolean"}
		}
		if lb {
			return l, nil
		}
		return in.eval(b.R, env)
	}
	r, err := in.eval(b.R, env)
	if err != nil {
		return nil, err
	}
	switch b.Op {
	case "===":
		return strictEquals(l, r)
	case "!==":
		eq, err := strictEquals(l, r)
		if err != nil {
			return nil, err
		}
		return !eq.(bool), nil
	case "/":
		ln, err := toNumber(l)
		if err != nil {
			return nil, err
		}
		rn, err := toNumber(r)
		if err != nil {
			return nil, err
		}
		return ln.(float64) / rn.(float64), nil
	}
	return nil, &NotImplemented{"binary " + b.Op}
}

// strictEquals は IsStrictlyEqual。数値は float64 の比較なので NaN !== NaN、+0 === -0 になる。
func strictEquals(l, r Value) (Value, error) {
	switch l := l.(type) {
	case float64:
		rn, ok := r.(float64)
		return ok && l == rn, nil
	case string:
		rs, ok := r.(string)
		return ok && l == rs, nil
	case bool:
		rb, ok := r.(bool)
		return ok && l == rb, nil
	case Undefined:
		_, ok := r.(Undefined)
		return ok, nil
	case *Object:
		ro, ok := r.(*Object)
		return ok && l == ro, nil
	}
	return nil, &NotImplemented{fmt.Sprintf("=== on %T", l)}
}

// toNumber は ToNumber。文字列は StringToNumber の一部（空白だけなら 0、10 進数）だけを扱う。
func toNumber(v Value) (Value, error) {
	switch v := v.(type) {
	case float64:
		return v, nil
	case string:
		s := strings.Trim(v, " \t\n\r")
		if s == "" {
			return 0.0, nil
		}
		if n, err := strconv.ParseFloat(s, 64); err == nil && !strings.ContainsAny(s, "xXnN_") {
			return n, nil
		}
		return nil, &NotImplemented{"StringToNumber of " + strconv.Quote(v)}
	case Undefined:
		return math.NaN(), nil
	}
	return nil, &NotImplemented{fmt.Sprintf("ToNumber of %T", v)}
}
