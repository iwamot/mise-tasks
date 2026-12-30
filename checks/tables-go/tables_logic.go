package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// outside are the packages that a pure function has no use for. Those with
// both pure and other functions have the other ones listed.
var outside = map[string][]string{
	"os": nil, "os/exec": nil, "os/signal": nil, "io": nil, "bufio": nil, "log": nil, "log/slog": nil,
	"net": nil, "net/http": nil, "math/rand": nil, "math/rand/v2": nil, "crypto/rand": nil, "sync": nil,
	"sync/atomic": nil, "context": nil,
	"time":          {"Now", "Since", "Until", "Sleep", "After", "Tick", "NewTimer", "NewTicker", "LoadLocation", "Local"},
	"fmt":           {"Print", "Printf", "Println", "Scan", "Scanf", "Scanln"},
	"path/filepath": {"Abs", "EvalSymlinks", "Glob", "Walk", "WalkDir"},
	"runtime/debug": {"ReadBuildInfo", "PrintStack", "Stack"},
}

// changing are the functions that change the slice or map they are given.
var changing = []string{
	"append", "clear", "copy", "delete",
	"slices.Sort", "slices.SortFunc", "slices.SortStableFunc", "slices.Reverse", "slices.Delete", "slices.DeleteFunc",
	"slices.Insert", "slices.Replace", "slices.Compact", "slices.CompactFunc", "maps.Copy", "maps.DeleteFunc", "maps.Insert",
}

// comparing are the functions that a test may compare with.
var comparing = []string{"slices.Equal", "maps.Equal", "reflect.DeepEqual"}

// finding is what is wrong at a line of a file.
type finding struct {
	line int
	text string
}

// isLogic reports whether a file holds pure functions or their tests.
func isLogic(path string) bool {
	return strings.HasSuffix(path, "_logic.go") || strings.HasSuffix(path, "_logic_test.go")
}

// findings are what is wrong in the *_logic.go and *_logic_test.go files of
// one directory, given as their texts by path.
func findings(files map[string]string) []string {
	paths := slices.Sorted(maps.Keys(files))
	var pure, tested []string
	for _, path := range paths {
		if !strings.HasSuffix(path, "_test.go") {
			pure = append(pure, slices.Collect(maps.Keys(functions(files[path])))...)
		}
	}
	found := map[string][]finding{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			for name, line := range functions(files[path]) {
				if !strings.HasPrefix(name, "Test") {
					found[path] = append(found[path], finding{line, name + " is no test: write its values in the tables"})
					continue
				}
				under, wrong := tableOf(files[path], name, pure)
				tested = append(tested, under)
				found[path] = append(found[path], wrong...)
			}
		} else {
			found[path] = append(outsideUses(files[path]), impurities(files[path])...)
		}
	}
	for _, path := range paths {
		if !strings.HasSuffix(path, "_test.go") {
			for name, line := range functions(files[path]) {
				if !slices.Contains(tested, name) {
					found[path] = append(found[path], finding{line, name + " has no table"})
				}
			}
		}
	}
	var out []string
	for _, path := range paths {
		for _, f := range inOrder(found[path]) {
			out = append(out, fmt.Sprintf("%s:%d: %s", path, f.line, f.text))
		}
	}
	return out
}

// inOrder gives findings by line, and by text on one line.
func inOrder(found []finding) []finding {
	return slices.SortedFunc(slices.Values(found), func(a, b finding) int {
		if a.line != b.line {
			return a.line - b.line
		}
		return strings.Compare(a.text, b.text)
	})
}

// parsed gives the syntax of a file, as far as it can be read.
func parsed(text string) (*token.FileSet, *ast.File) {
	set := token.NewFileSet()
	file, _ := parser.ParseFile(set, "", text, parser.SkipObjectResolution)
	return set, file
}

// functions are the functions and methods of a file, with their lines.
func functions(text string) map[string]int {
	set, file := parsed(text)
	found := map[string]int{}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok {
			found[fn.Name.Name] = set.Position(fn.Pos()).Line
		}
	}
	return found
}

// outsideUses are the uses of what a pure function has no use for.
func outsideUses(text string) []finding {
	set, file := parsed(text)
	var found []finding
	for _, spec := range file.Imports {
		path := strings.Trim(spec.Path.Value, `"`)
		if names, listed := outside[path]; listed && names == nil {
			found = append(found, finding{set.Position(spec.Pos()).Line, "a pure function has no use for " + path})
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		for path, names := range outside {
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == filepath.Base(path) && slices.Contains(names, sel.Sel.Name) {
				found = append(found, finding{set.Position(sel.Pos()).Line, "a pure function cannot call " + called(sel)})
			}
		}
		return true
	})
	return found
}

// impurities are what the functions of a file do besides giving a value.
func impurities(text string) []finding {
	set, file := parsed(text)
	var found []finding
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		name := fn.Name.Name
		given := parameters(fn)
		for _, field := range fn.Type.Params.List {
			if _, ok := field.Type.(*ast.FuncType); ok {
				found = append(found, finding{set.Position(field.Pos()).Line, name + " takes a function"})
			}
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if does := effect(n, given); does != "" {
				found = append(found, finding{set.Position(n.Pos()).Line, name + " " + does})
			}
			return true
		})
	}
	return found
}

// parameters are the names of what a function is given, its receiver included.
func parameters(fn *ast.FuncDecl) []string {
	fields := fn.Type.Params.List
	if fn.Recv != nil {
		fields = slices.Concat(fn.Recv.List, fields)
	}
	var names []string
	for _, field := range fields {
		for _, name := range field.Names {
			names = append(names, name.Name)
		}
	}
	return names
}

// effect says what a part of a function does besides giving a value, or
// nothing. The function is given what has the names in given.
func effect(n ast.Node, given []string) string {
	const changes = "changes what it is given"
	switch n := n.(type) {
	case *ast.AssignStmt:
		for _, left := range n.Lhs {
			if _, plain := left.(*ast.Ident); !plain && slices.Contains(given, root(left)) {
				return changes
			}
		}
	case *ast.IncDecStmt:
		if _, plain := n.X.(*ast.Ident); !plain && slices.Contains(given, root(n.X)) {
			return changes
		}
	case *ast.CallExpr:
		name := called(n.Fun)
		if name == "panic" {
			return "panics"
		}
		if len(n.Args) > 0 && slices.Contains(changing, name) && slices.Contains(given, root(n.Args[0])) {
			return changes + " with " + name
		}
	case *ast.GoStmt, *ast.DeferStmt:
		return "does more than give a value"
	}
	return ""
}

// tableOf gives the pure function that a test calls, and what keeps the test
// from being one loop over a table with one call and one comparison.
func tableOf(text, test string, pure []string) (string, []finding) {
	set, file := parsed(text)
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != test {
			continue
		}
		wrong := func(n ast.Node, text string) finding {
			return finding{set.Position(n.Pos()).Line, test + " " + text}
		}
		if len(fn.Body.List) != 1 {
			return "", []finding{wrong(fn, "is not one loop over a table")}
		}
		loop, ok := fn.Body.List[0].(*ast.RangeStmt)
		if !ok {
			return "", []finding{wrong(fn, "is not one loop over a table")}
		}
		check, call := comparison(loop)
		if call == nil {
			return "", []finding{wrong(loop, "has another loop than `if got := f(...); got != want { t.Errorf(...) }`")}
		}
		under := last(call.Fun)
		if !slices.Contains(pure, under) {
			return "", []finding{wrong(check, "calls no function of the *_logic.go beside it")}
		}
		var found []finding
		if _, ok := loop.X.(*ast.CompositeLit); !ok {
			found = append(found, wrong(loop, "has its table elsewhere"))
		}
		if want := "Test" + strings.ToUpper(under[:1]) + under[1:]; !strings.HasPrefix(test, want) {
			found = append(found, wrong(fn, "tests "+under+": name it "+want))
		}
		for _, arg := range call.Args {
			if _, ok := arg.(*ast.SelectorExpr); !ok {
				found = append(found, wrong(arg, "puts an argument together: write it in the row"))
			}
		}
		for _, n := range calls(loop.X) {
			if slices.Contains(pure, last(n.Fun)) {
				found = append(found, wrong(n, "has a row computed by "+last(n.Fun)))
			}
		}
		for _, n := range calls(check.Cond) {
			if !slices.Contains(comparing, called(n.Fun)) && last(n.Fun) != "Error" {
				found = append(found, wrong(n, "compares with "+called(n.Fun)))
			}
		}
		return under, found
	}
	return "", nil
}

// comparison gives the one comparison of a loop and the call it is of, or nil
// for both where the loop is of another form.
func comparison(loop *ast.RangeStmt) (*ast.IfStmt, *ast.CallExpr) {
	if len(loop.Body.List) != 1 {
		return nil, nil
	}
	check, ok := loop.Body.List[0].(*ast.IfStmt)
	if !ok || check.Else != nil || len(check.Body.List) != 1 {
		return nil, nil
	}
	got, ok := check.Init.(*ast.AssignStmt)
	if !ok {
		return nil, nil
	}
	call, ok := got.Rhs[0].(*ast.CallExpr)
	if !ok {
		return nil, nil
	}
	return check, call
}

// calls are the calls in an expression.
func calls(e ast.Expr) []*ast.CallExpr {
	var found []*ast.CallExpr
	ast.Inspect(e, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			found = append(found, call)
		}
		return true
	})
	return found
}

// root is the name an expression such as a.b[1].c starts with.
func root(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			return x.Name
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		default:
			return ""
		}
	}
}

// called is what a call names, with its package if it has one.
func called(e ast.Expr) string {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		return root(sel.X) + "." + sel.Sel.Name
	}
	return root(e)
}

// last is what a call names without the package or the value it is of.
func last(e ast.Expr) string {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		return sel.Sel.Name
	}
	return root(e)
}
