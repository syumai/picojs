package minijs

import "fmt"

// ---- AST ----

type Node interface{}

type (
	Program struct{ Body []Node }

	VarDecl struct {
		Names []string
		Inits []Node // 初期化子が無ければ nil
	}
	FuncDecl   struct{ Fn *FuncLit }
	ExprStmt   struct{ X Node }
	ReturnStmt struct{ X Node } // 値が無ければ nil
	IfStmt     struct{ Cond, Then, Else Node }
	BlockStmt  struct{ Body []Node }
	ThrowStmt  struct{ X Node }
	TryStmt    struct {
		Block   *BlockStmt
		Param   string
		Catch   *BlockStmt // 無ければ nil
		Finally *BlockStmt // 無ければ nil
	}
	SwitchStmt struct {
		Disc  Node
		Cases []SwitchCase
	}
	SwitchCase struct {
		Test Node // default なら nil
		Body []Node
	}
	ForStmt   struct{ Init, Test, Update, Body Node }
	EmptyStmt struct{}

	NumLit   struct{ V float64 }
	StrLit   struct{ V string }
	Ident    struct{ Name string }
	ThisExpr struct{}
	FuncLit  struct {
		Name   string
		Params []string
		Body   []Node
	}
	UnaryExpr struct {
		Op string
		X  Node
	} // + - ! typeof
	UpdateExpr struct {
		Op string
		X  Node
	} // 後置の ++ --
	BinaryExpr struct {
		Op   string
		L, R Node
	} // && || も含む
	AssignExpr struct {
		Op        string
		Target, V Node
	} // = +=
	CondExpr struct{ Cond, Then, Else Node }
	CallExpr struct {
		Callee Node
		Args   []Node
	}
	NewExpr struct {
		Callee Node
		Args   []Node
	}
	MemberExpr struct {
		Obj  Node
		Prop Node // a.b なら StrLit{"b"}
	}
)

// ---- parser ----

type parser struct {
	toks []token
	pos  int
}

// Parse はソースを構文解析する。誤りは *SyntaxError か *NotImplemented で返す。
func Parse(src string) (prog *Program, err error) {
	toks, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(error)
			if !ok {
				panic(r)
			}
			prog, err = nil, e
		}
	}()
	p := &parser{toks: toks}
	var body []Node
	for p.peek().kind != tEOF {
		body = append(body, p.statement())
	}
	return &Program{Body: body}, nil
}

func (p *parser) peek() token { return p.toks[p.pos] }
func (p *parser) next() token { t := p.toks[p.pos]; p.pos++; return t }
func (p *parser) is(text string) bool {
	t := p.peek()
	return (t.kind == tPunct || t.kind == tIdent) && t.text == text
}
func (p *parser) eat(text string) bool {
	if p.is(text) {
		p.pos++
		return true
	}
	return false
}
func (p *parser) expect(text string) {
	if !p.eat(text) {
		panic(&SyntaxError{fmt.Sprintf("expected %q but got %q", text, p.peek().text)})
	}
}
func (p *parser) ident() string {
	t := p.next()
	if t.kind != tIdent {
		panic(&SyntaxError{fmt.Sprintf("expected identifier but got %q", t.text)})
	}
	return t.text
}

// semicolon は文の終わりを読む。; が無くても、} の前・ファイルの終わり・改行の後なら挿入する（ASI）。
func (p *parser) semicolon() {
	if p.eat(";") || p.is("}") || p.peek().kind == tEOF || p.peek().nl {
		return
	}
	panic(&SyntaxError{fmt.Sprintf("unexpected %q", p.peek().text)})
}

var unsupportedStmts = map[string]bool{
	"let": true, "const": true, "class": true, "while": true, "do": true,
	"break": true, "continue": true, "with": true, "debugger": true, "import": true, "export": true,
}

func (p *parser) statement() Node {
	t := p.peek()
	if t.kind == tIdent && unsupportedStmts[t.text] {
		panic(&NotImplemented{"statement " + t.text})
	}
	switch {
	case p.eat(";"):
		return &EmptyStmt{}
	case p.is("{"):
		return p.block()
	case p.eat("var"):
		d := &VarDecl{}
		for {
			d.Names = append(d.Names, p.ident())
			var init Node
			if p.eat("=") {
				init = p.assign()
			}
			d.Inits = append(d.Inits, init)
			if !p.eat(",") {
				break
			}
		}
		p.semicolon()
		return d
	case p.eat("function"):
		return &FuncDecl{Fn: p.funcRest(p.ident())}
	case p.eat("return"):
		s := &ReturnStmt{}
		if !p.is(";") && !p.is("}") && !p.peek().nl {
			s.X = p.expr()
		}
		p.semicolon()
		return s
	case p.eat("if"):
		p.expect("(")
		s := &IfStmt{Cond: p.expr()}
		p.expect(")")
		s.Then = p.statement()
		if p.eat("else") {
			s.Else = p.statement()
		}
		return s
	case p.eat("throw"):
		s := &ThrowStmt{X: p.expr()}
		p.semicolon()
		return s
	case p.eat("try"):
		s := &TryStmt{Block: p.block()}
		if p.eat("catch") {
			p.expect("(")
			s.Param = p.ident()
			p.expect(")")
			s.Catch = p.block()
		}
		if p.eat("finally") {
			s.Finally = p.block()
		}
		if s.Catch == nil && s.Finally == nil {
			panic(&SyntaxError{"try without catch or finally"})
		}
		return s
	case p.eat("switch"):
		p.expect("(")
		s := &SwitchStmt{Disc: p.expr()}
		p.expect(")")
		p.expect("{")
		for !p.eat("}") {
			var c SwitchCase
			if p.eat("default") {
				p.expect(":")
			} else {
				p.expect("case")
				c.Test = p.expr()
				p.expect(":")
			}
			for !p.is("case") && !p.is("default") && !p.is("}") {
				c.Body = append(c.Body, p.statement())
			}
			s.Cases = append(s.Cases, c)
		}
		return s
	case p.eat("for"):
		p.expect("(")
		s := &ForStmt{}
		if !p.is(";") {
			if p.is("var") {
				s.Init = p.statement() // var 宣言は ; まで読む
			} else {
				s.Init = &ExprStmt{X: p.expr()}
				p.expect(";")
			}
		} else {
			p.expect(";")
		}
		if !p.is(";") {
			s.Test = p.expr()
		}
		p.expect(";")
		if !p.is(")") {
			s.Update = p.expr()
		}
		p.expect(")")
		s.Body = p.statement()
		return s
	}
	s := &ExprStmt{X: p.expr()}
	p.semicolon()
	return s
}

func (p *parser) block() *BlockStmt {
	p.expect("{")
	b := &BlockStmt{}
	for !p.eat("}") {
		if p.peek().kind == tEOF {
			panic(&SyntaxError{"unexpected end of input"})
		}
		b.Body = append(b.Body, p.statement())
	}
	return b
}

func (p *parser) funcRest(name string) *FuncLit {
	f := &FuncLit{Name: name}
	p.expect("(")
	for !p.eat(")") {
		f.Params = append(f.Params, p.ident())
		if !p.is(")") {
			p.expect(",")
		}
	}
	f.Body = p.block().Body
	return f
}

// ---- 式（優先順位の低い順） ----

func (p *parser) expr() Node {
	x := p.assign()
	if p.is(",") {
		panic(&NotImplemented{"comma operator"})
	}
	return x
}

func (p *parser) assign() Node {
	l := p.cond()
	if p.is("=") || p.is("+=") {
		op := p.next().text
		switch l.(type) {
		case *Ident, *MemberExpr:
		default:
			panic(&SyntaxError{"invalid assignment target"})
		}
		return &AssignExpr{Op: op, Target: l, V: p.assign()}
	}
	if p.is("-=") {
		panic(&NotImplemented{"operator -="})
	}
	return l
}

func (p *parser) cond() Node {
	c := p.binary(0)
	if !p.eat("?") {
		return c
	}
	t := p.assign()
	p.expect(":")
	return &CondExpr{Cond: c, Then: t, Else: p.assign()}
}

// 二項演算子の優先順位（大きいほど強く結び付く）
var binPrec = map[string]int{
	"||": 1, "&&": 2,
	"==": 3, "!=": 3, "===": 3, "!==": 3,
	"<": 4, ">": 4, "<=": 4, ">=": 4, "instanceof": 4, "in": 4,
	"+": 5, "-": 5,
	"*": 6, "/": 6, "%": 6,
}

// binary は Pratt パーサー（優先順位の上昇法）で二項演算子を読む。
func (p *parser) binary(minPrec int) Node {
	l := p.unary()
	for {
		t := p.peek()
		prec, ok := binPrec[t.text]
		if !ok || (t.kind != tPunct && t.kind != tIdent) || prec <= minPrec {
			return l
		}
		p.next()
		l = &BinaryExpr{Op: t.text, L: l, R: p.binary(prec)}
	}
}

func (p *parser) unary() Node {
	for _, op := range []string{"+", "-", "!", "typeof"} {
		if p.eat(op) {
			return &UnaryExpr{Op: op, X: p.unary()}
		}
	}
	for _, op := range []string{"++", "--", "delete", "void"} {
		if p.is(op) {
			panic(&NotImplemented{"prefix operator " + op})
		}
	}
	x := p.callMember()
	if (p.is("++") || p.is("--")) && !p.peek().nl {
		return &UpdateExpr{Op: p.next().text, X: x}
	}
	return x
}

func (p *parser) callMember() Node {
	var x Node
	if p.eat("new") {
		callee := p.memberOnly(p.primary())
		n := &NewExpr{Callee: callee}
		if p.is("(") {
			n.Args = p.args()
		}
		x = n
	} else {
		x = p.primary()
	}
	for {
		switch {
		case p.eat("."):
			x = &MemberExpr{Obj: x, Prop: &StrLit{V: p.ident()}}
		case p.eat("["):
			x = &MemberExpr{Obj: x, Prop: p.expr()}
			p.expect("]")
		case p.is("("):
			x = &CallExpr{Callee: x, Args: p.args()}
		default:
			return x
		}
	}
}

// memberOnly は new の直後のメンバー参照だけを読む（呼び出しの括弧は new の引数）。
func (p *parser) memberOnly(x Node) Node {
	for p.eat(".") {
		x = &MemberExpr{Obj: x, Prop: &StrLit{V: p.ident()}}
	}
	return x
}

func (p *parser) args() []Node {
	p.expect("(")
	var args []Node
	for !p.eat(")") {
		args = append(args, p.assign())
		if !p.is(")") {
			p.expect(",")
		}
	}
	return args
}

func (p *parser) primary() Node {
	t := p.next()
	switch t.kind {
	case tNum:
		return &NumLit{V: t.num}
	case tStr:
		return &StrLit{V: t.text}
	case tIdent:
		switch t.text {
		case "function":
			name := ""
			if p.peek().kind == tIdent {
				name = p.ident()
			}
			return p.funcRest(name)
		case "this":
			return &ThisExpr{}
		}
		return &Ident{Name: t.text}
	case tPunct:
		switch t.text {
		case "(":
			x := p.expr()
			p.expect(")")
			return x
		case "[", "{":
			panic(&NotImplemented{"array or object literal"})
		case "/":
			panic(&NotImplemented{"regular expression literal"})
		}
	}
	panic(&SyntaxError{fmt.Sprintf("unexpected %q", t.text)})
}
