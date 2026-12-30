package main

import (
	"go/ast"
	"go/token"
	"maps"
	"reflect"
	"slices"
	"testing"
)

var (
	a   = &ast.Ident{Name: "a"}
	b   = &ast.Ident{Name: "b"}
	one = &ast.BasicLit{Kind: token.INT, Value: "1"}
	aB  = &ast.SelectorExpr{X: a, Sel: b}
	ofA = &ast.CallExpr{Fun: a}
	inB = &ast.CallExpr{Fun: b, Args: []ast.Expr{ofA}}
	got = &ast.AssignStmt{Lhs: []ast.Expr{b}, Tok: token.DEFINE, Rhs: []ast.Expr{ofA}}
	set = &ast.AssignStmt{Lhs: []ast.Expr{b}, Tok: token.DEFINE, Rhs: []ast.Expr{one}}
	say = &ast.BlockStmt{List: []ast.Stmt{&ast.ExprStmt{X: ofA}}}
	ifA = &ast.IfStmt{Init: got, Cond: a, Body: say}
)

const loopStart = "package p\nfunc TestF(t *testing.T) {\n\tfor _, tt := range []struct{ n, want int }{{1, 2}} {\n"

func TestIsLogic(t *testing.T) {
	for _, tt := range []struct {
		path string
		want bool
	}{
		{"a/b_logic.go", true},
		{"a/b_logic_test.go", true},
		{"a/b.go", false},
		{"a/b_test.go", false},
		{"a/b_logic.txt", false},
		{"b_logic/a.go", false},
		{"", false},
	} {
		if got := isLogic(tt.path); got != tt.want {
			t.Errorf("isLogic(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestFindings(t *testing.T) {
	for _, tt := range []struct {
		files map[string]string
		want  []string
	}{
		{nil, nil},
		{map[string]string{
			"p/a_logic.go":      "package p\nfunc f(n int) int { return n }\n",
			"p/a_logic_test.go": loopStart + "\t\tif got := f(tt.n); got != tt.want {\n\t\t\tt.Error(got)\n\t\t}\n\t}\n}\n",
		}, nil},
		// A function may be tested beside another file of its directory.
		{map[string]string{
			"p/a_logic.go":      "package p\nfunc f(n int) int { return n }\n",
			"p/b_logic_test.go": loopStart + "\t\tif got := f(tt.n); got != tt.want {\n\t\t\tt.Error(got)\n\t\t}\n\t}\n}\n",
		}, nil},
		{map[string]string{
			"p/a_logic.go":      "package p\nimport \"os\"\nfunc f() {}\nfunc g() { panic(1) }\n",
			"p/a_logic_test.go": "package p\nfunc help() {}\nfunc TestF(t *testing.T) {}\n",
		}, []string{
			"p/a_logic.go:2: a pure function has no use for os",
			"p/a_logic.go:3: f has no table",
			"p/a_logic.go:4: g has no table",
			"p/a_logic.go:4: g panics",
			"p/a_logic_test.go:2: help is no test: write its values in the tables",
			"p/a_logic_test.go:3: TestF is not one loop over a table",
		}},
	} {
		if got := findings(tt.files); !slices.Equal(got, tt.want) {
			t.Errorf("findings(%q) = %q, want %q", tt.files, got, tt.want)
		}
	}
}

func TestInOrder(t *testing.T) {
	for _, tt := range []struct{ found, want []finding }{
		{nil, nil},
		{[]finding{{3, "a"}, {1, "c"}, {1, "b"}}, []finding{{1, "b"}, {1, "c"}, {3, "a"}}},
	} {
		if got := inOrder(tt.found); !slices.Equal(got, tt.want) {
			t.Errorf("inOrder(%v) = %v, want %v", tt.found, got, tt.want)
		}
	}
}

func TestParsed(t *testing.T) {
	for _, tt := range []struct {
		text string
		name string
	}{
		{"package p\nfunc f() {}\n", "p"},
		// What can be read of a file with a mistake in it.
		{"package p\nfunc f() {}\nfunc", "p"},
	} {
		if _, got := parsed(tt.text); got.Name.Name != tt.name {
			t.Errorf("parsed(%q) is %s, want %s", tt.text, got.Name.Name, tt.name)
		}
	}
}

func TestFunctions(t *testing.T) {
	for _, tt := range []struct {
		text string
		want map[string]int
	}{
		{"package p\nvar x = 1\n", nil},
		{"package p\n// f does.\nfunc f() {}\n\nfunc (t T) g() {}\n", map[string]int{"f": 3, "g": 5}},
		{"", nil},
	} {
		if got := functions(tt.text); !maps.Equal(got, tt.want) {
			t.Errorf("functions(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

func TestOutsideUses(t *testing.T) {
	for _, tt := range []struct {
		text string
		want []finding
	}{
		{"package p\nimport \"strings\"\nvar x = strings.ToUpper(\"a\")\n", nil},
		{"package p\nimport (\n\t\"strings\"\n\t\"os\"\n)\n", []finding{{4, "a pure function has no use for os"}}},
		{"package p\nimport \"fmt\"\nfunc f() { fmt.Println(fmt.Sprint(1)) }\n", []finding{{3, "a pure function cannot call fmt.Println"}}},
		{"package p\nimport \"time\"\nvar x = time.Now\nvar y = time.UTC\n", []finding{{3, "a pure function cannot call time.Now"}}},
	} {
		if got := outsideUses(tt.text); !slices.Equal(got, tt.want) {
			t.Errorf("outsideUses(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

func TestImpurities(t *testing.T) {
	for _, tt := range []struct {
		text string
		want []finding
	}{
		{"package p\nfunc f(a []int) []int {\n\tb := append([]int{}, a...)\n\tb[0]++\n\treturn b\n}\n", nil},
		{"package p\nfunc f(g func()) {}\n", []finding{{2, "f takes a function"}}},
		{"package p\nfunc f(a []int) {\n\ta[0] = 1\n\tpanic(a)\n}\n", []finding{{3, "f changes what it is given"}, {4, "f panics"}}},
		{"package p\nfunc (t *T) f() { t.n++ }\n", []finding{{2, "f changes what it is given"}}},
		{"package p\nfunc f()\n", nil},
	} {
		if got := impurities(tt.text); !slices.Equal(got, tt.want) {
			t.Errorf("impurities(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

func TestParameters(t *testing.T) {
	for _, tt := range []struct {
		fn   *ast.FuncDecl
		want []string
	}{
		{&ast.FuncDecl{Type: &ast.FuncType{Params: &ast.FieldList{}}}, nil},
		{&ast.FuncDecl{Type: &ast.FuncType{Params: &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{a, b}}}}}}, []string{"a", "b"}},
		{&ast.FuncDecl{
			Recv: &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{a}}}},
			Type: &ast.FuncType{Params: &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{b}}}}},
		}, []string{"a", "b"}},
		// Neither has a name.
		{&ast.FuncDecl{
			Recv: &ast.FieldList{List: []*ast.Field{{Type: a}}},
			Type: &ast.FuncType{Params: &ast.FieldList{List: []*ast.Field{{Type: b}}}},
		}, nil},
	} {
		if got := parameters(tt.fn); !slices.Equal(got, tt.want) {
			t.Errorf("parameters(%v) = %v, want %v", tt.fn, got, tt.want)
		}
	}
}

func TestEffect(t *testing.T) {
	for _, tt := range []struct {
		n     ast.Node
		given []string
		want  string
	}{
		{&ast.AssignStmt{Lhs: []ast.Expr{aB}}, []string{"a"}, "changes what it is given"},
		{&ast.AssignStmt{Lhs: []ast.Expr{b, aB}}, []string{"a"}, "changes what it is given"},
		{&ast.AssignStmt{Lhs: []ast.Expr{aB}}, []string{"b"}, ""},
		// The name alone is the function's own.
		{&ast.AssignStmt{Lhs: []ast.Expr{a}}, []string{"a"}, ""},
		{&ast.IncDecStmt{X: aB}, []string{"a"}, "changes what it is given"},
		{&ast.IncDecStmt{X: a}, []string{"a"}, ""},
		{&ast.CallExpr{Fun: &ast.Ident{Name: "panic"}}, nil, "panics"},
		{&ast.CallExpr{Fun: &ast.Ident{Name: "append"}, Args: []ast.Expr{a}}, []string{"a"}, "changes what it is given with append"},
		{&ast.CallExpr{Fun: &ast.Ident{Name: "append"}, Args: []ast.Expr{b, a}}, []string{"a"}, ""},
		{&ast.CallExpr{Fun: &ast.Ident{Name: "append"}}, []string{"a"}, ""},
		{&ast.CallExpr{Fun: &ast.Ident{Name: "len"}, Args: []ast.Expr{a}}, []string{"a"}, ""},
		{&ast.GoStmt{Call: ofA}, nil, "does more than give a value"},
		{&ast.DeferStmt{Call: ofA}, nil, "does more than give a value"},
		{a, []string{"a"}, ""},
		{nil, nil, ""},
	} {
		if got := effect(tt.n, tt.given); got != tt.want {
			t.Errorf("effect(%v, %q) = %q, want %q", tt.n, tt.given, got, tt.want)
		}
	}
}

func TestTableOf(t *testing.T) {
	for _, tt := range []struct {
		text  string
		test  string
		pure  []string
		under string
		want  []finding
	}{
		{loopStart + "if got := f(tt.n); got != tt.want { t.Error(got) } } }", "TestF", []string{"f"}, "f", nil},
		{loopStart + "if got := f(tt.n); !slices.Equal(got, tt.want) { t.Error(got) } } }", "TestF", []string{"f"}, "f", nil},
		{loopStart + "if got := f(tt.n); got.Error() != tt.want { t.Error(got) } } }", "TestF", []string{"f"}, "f", nil},
		{loopStart + "if got := f(tt.n); got != tt.want { t.Error(got) } } }", "TestF", []string{"g"}, "", []finding{{4, "TestF calls no function of the *_logic.go beside it"}}},
		{loopStart + "if got := f(tt.n + 1); same(got, tt.want) { t.Error(got) } } }", "TestF", []string{"f"}, "f", []finding{
			{4, "TestF puts an argument together: write it in the row"},
			{4, "TestF compares with same"},
		}},
		{loopStart + "f(tt.n) } }", "TestF", []string{"f"}, "", []finding{{3, "TestF has another loop than `if got := f(...); got != want { t.Errorf(...) }`"}}},
		{"package p\nfunc TestG(t *testing.T) { for _, tt := range rows { if got := f(tt.n); got { t.Error() } } }", "TestG", []string{"f"}, "f", []finding{
			{2, "TestG has its table elsewhere"},
			{2, "TestG tests f: name it TestF"},
		}},
		{"package p\nfunc TestF(t *testing.T) { for _, tt := range []int{f(1)} { if got := f(tt.n); got { t.Error() } } }", "TestF", []string{"f"}, "f", []finding{{2, "TestF has a row computed by f"}}},
		{"package p\nfunc TestF(t *testing.T) { f(1) }", "TestF", []string{"f"}, "", []finding{{2, "TestF is not one loop over a table"}}},
		{"package p\nfunc TestF(t *testing.T) {}", "TestF", []string{"f"}, "", []finding{{2, "TestF is not one loop over a table"}}},
		{"package p", "TestF", nil, "", nil},
	} {
		if under, got := tableOf(tt.text, tt.test, tt.pure); under != tt.under || !slices.Equal(got, tt.want) {
			t.Errorf("tableOf(%q, %s, %q) = %q, %v, want %q, %v", tt.text, tt.test, tt.pure, under, got, tt.under, tt.want)
		}
	}
}

func TestComparison(t *testing.T) {
	for _, tt := range []struct {
		loop  *ast.RangeStmt
		check *ast.IfStmt
		call  *ast.CallExpr
	}{
		{&ast.RangeStmt{Body: &ast.BlockStmt{List: []ast.Stmt{ifA}}}, ifA, ofA},
		{&ast.RangeStmt{Body: &ast.BlockStmt{}}, nil, nil},
		{&ast.RangeStmt{Body: &ast.BlockStmt{List: []ast.Stmt{ifA, ifA}}}, nil, nil},
		{&ast.RangeStmt{Body: &ast.BlockStmt{List: []ast.Stmt{got}}}, nil, nil},
		{&ast.RangeStmt{Body: &ast.BlockStmt{List: []ast.Stmt{&ast.IfStmt{Cond: a, Body: say}}}}, nil, nil},
		{&ast.RangeStmt{Body: &ast.BlockStmt{List: []ast.Stmt{&ast.IfStmt{Init: set, Cond: a, Body: say}}}}, nil, nil},
		{&ast.RangeStmt{Body: &ast.BlockStmt{List: []ast.Stmt{&ast.IfStmt{Init: got, Cond: a, Body: say, Else: say}}}}, nil, nil},
		{&ast.RangeStmt{Body: &ast.BlockStmt{List: []ast.Stmt{&ast.IfStmt{Init: got, Cond: a, Body: &ast.BlockStmt{}}}}}, nil, nil},
	} {
		if check, call := comparison(tt.loop); check != tt.check || call != tt.call {
			t.Errorf("comparison(%v) = %v, %v, want %v, %v", tt.loop, check, call, tt.check, tt.call)
		}
	}
}

func TestCalls(t *testing.T) {
	for _, tt := range []struct {
		e    ast.Expr
		want []*ast.CallExpr
	}{
		{a, nil},
		{ofA, []*ast.CallExpr{ofA}},
		{inB, []*ast.CallExpr{inB, ofA}},
	} {
		if got := calls(tt.e); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("calls(%v) = %v, want %v", tt.e, got, tt.want)
		}
	}
}

func TestRoot(t *testing.T) {
	for _, tt := range []struct {
		e    ast.Expr
		want string
	}{
		{a, "a"},
		{aB, "a"},
		{&ast.IndexExpr{X: aB, Index: b}, "a"},
		{&ast.SliceExpr{X: aB}, "a"},
		{&ast.StarExpr{X: a}, "a"},
		{&ast.ParenExpr{X: &ast.StarExpr{X: a}}, "a"},
		{ofA, ""},
		{one, ""},
		{nil, ""},
	} {
		if got := root(tt.e); got != tt.want {
			t.Errorf("root(%v) = %q, want %q", tt.e, got, tt.want)
		}
	}
}

func TestCalled(t *testing.T) {
	for _, tt := range []struct {
		e    ast.Expr
		want string
	}{
		{a, "a"},
		{aB, "a.b"},
		{&ast.SelectorExpr{X: ofA, Sel: b}, ".b"},
		{one, ""},
	} {
		if got := called(tt.e); got != tt.want {
			t.Errorf("called(%v) = %q, want %q", tt.e, got, tt.want)
		}
	}
}

func TestLast(t *testing.T) {
	for _, tt := range []struct {
		e    ast.Expr
		want string
	}{
		{a, "a"},
		{aB, "b"},
		{&ast.SelectorExpr{X: ofA, Sel: b}, "b"},
		{one, ""},
	} {
		if got := last(tt.e); got != tt.want {
			t.Errorf("last(%v) = %q, want %q", tt.e, got, tt.want)
		}
	}
}
