package verifyconst

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoVerifyFunctionReturnsConstant fails when a function named Verify*
// returns only constant values and does not call anything. That is the
// placeholder pattern where verification always succeeds or always fails.
func TestNoVerifyFunctionReturnsConstant(t *testing.T) {
	root := moduleRoot(t)
	offenders := scanDir(t, root)
	if len(offenders) > 0 {
		t.Fatalf("Verify* functions return a constant:\n%s", strings.Join(offenders, "\n"))
	}
}

func TestCheckerFlagsConstantVerify(t *testing.T) {
	const src = `package p
func VerifyAlways() bool { return true }
func VerifyPair() (bool, error) { return true, nil }
func VerifyLen(b []byte) bool { return len(b) > 0 }
func VerifyCompare(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	return true
}
func NotVerify() bool { return true }
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	flagged := constantVerifyFuncs(fset, file)
	got := strings.Join(flagged, ",")
	if !strings.Contains(got, "VerifyAlways") || !strings.Contains(got, "VerifyPair") {
		t.Fatalf("flagged %q", got)
	}
	if strings.Contains(got, "VerifyLen") || strings.Contains(got, "NotVerify") {
		t.Fatalf("flagged %q", got)
	}
	// VerifyCompare returns only literals but calls len, so it is not the
	// constant-return placeholder this test rejects.
	if strings.Contains(got, "VerifyCompare") {
		t.Fatalf("flagged %q", got)
	}
}

func scanDir(t *testing.T, root string) []string {
	t.Helper()
	fset := token.NewFileSet()
	var offenders []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "vendor", "tools", "build", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		offenders = append(offenders, constantVerifyFuncs(fset, file)...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return offenders
}

func constantVerifyFuncs(fset *token.FileSet, file *ast.File) []string {
	var names []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || fn.Name == nil {
			continue
		}
		if !strings.HasPrefix(fn.Name.Name, "Verify") {
			continue
		}
		if !hasResults(fn) {
			continue
		}
		if returnsOnlyConstants(fn) {
			names = append(names, fset.Position(fn.Pos()).String()+": "+fn.Name.Name)
		}
	}
	return names
}

func hasResults(fn *ast.FuncDecl) bool {
	return fn.Type.Results != nil && len(fn.Type.Results.List) > 0
}

func returnsOnlyConstants(fn *ast.FuncDecl) bool {
	var (
		returns int
		calls   int
	)
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CallExpr:
			calls++
		case *ast.ReturnStmt:
			returns++
			if len(node.Results) == 0 {
				return false
			}
			for _, result := range node.Results {
				if !isConstantExpr(result) {
					calls++ // treat a non-constant result as disqualifying
				}
			}
		}
		return true
	})
	return returns > 0 && calls == 0
}

func isConstantExpr(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.BasicLit:
		return true
	case *ast.Ident:
		switch e.Name {
		case "true", "false", "nil", "iota":
			return true
		default:
			return false
		}
	case *ast.UnaryExpr:
		return isConstantExpr(e.X)
	case *ast.ParenExpr:
		return isConstantExpr(e.X)
	default:
		return false
	}
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}
