package textcode

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Call names a function whose calls carry a code and its English text, and
// at which argument each is.
type Call struct {
	Func       string
	Code, Text int
}

// Collect reads the Go files of dir (without tests) and returns the English
// text of every code passed to one of calls. Code and text must be string
// literals or string constants of the package; a code with two different
// texts is an error. Tests use it to keep the web's list of codes current.
func Collect(dir string, calls ...Call) (map[string]string, error) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		return nil, err
	}
	consts := map[string]string{}
	var files []*ast.File
	for _, p := range pkgs {
		for _, f := range p.Files {
			files = append(files, f)
			for _, d := range f.Decls {
				g, ok := d.(*ast.GenDecl)
				if !ok || g.Tok != token.CONST {
					continue
				}
				for _, s := range g.Specs {
					vs := s.(*ast.ValueSpec)
					for i, n := range vs.Names {
						if i < len(vs.Values) {
							if v, ok := literal(vs.Values[i], nil); ok {
								consts[n.Name] = v
							}
						}
					}
				}
			}
		}
	}
	want := map[string]Call{}
	for _, c := range calls {
		want[c.Func] = c
	}
	out := map[string]string{}
	var problems []string
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			ce, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			id, ok := ce.Fun.(*ast.Ident)
			if !ok {
				return true
			}
			c, ok := want[id.Name]
			if !ok || len(ce.Args) <= max(c.Code, c.Text) {
				return true
			}
			pos := fset.Position(ce.Pos())
			code, ok1 := literal(ce.Args[c.Code], consts)
			text, ok2 := literal(ce.Args[c.Text], consts)
			if !ok1 || !ok2 {
				problems = append(problems, fmt.Sprintf("%s: the code and text of %s must be written out", pos, id.Name))
				return true
			}
			if old, ok := out[code]; ok && old != text {
				problems = append(problems, fmt.Sprintf("%s: code %s has two texts: %q and %q", pos, code, old, text))
				return true
			}
			out[code] = text
			return true
		})
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return nil, fmt.Errorf("%s", strings.Join(problems, "\n"))
	}
	return out, nil
}

// literal is the value of a string literal, a constant of consts, or a
// concatenation of those.
func literal(e ast.Expr, consts map[string]string) (string, bool) {
	switch v := e.(type) {
	case *ast.BasicLit:
		if v.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(v.Value)
		return s, err == nil
	case *ast.Ident:
		s, ok := consts[v.Name]
		return s, ok
	case *ast.BinaryExpr:
		if v.Op != token.ADD {
			return "", false
		}
		a, ok1 := literal(v.X, consts)
		b, ok2 := literal(v.Y, consts)
		return a + b, ok1 && ok2
	case *ast.ParenExpr:
		return literal(v.X, consts)
	}
	return "", false
}

// Sync compares texts with the JSON file at path (relative to the calling
// test) and rewrites it when update is set. The file is what the web checks
// its catalogs against.
func Sync(path string, texts map[string]string, update bool) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(texts); err != nil {
		return err
	}
	if update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return os.WriteFile(path, buf.Bytes(), 0o644)
	}
	have, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(have, buf.Bytes()) {
		return fmt.Errorf("%s is not up to date: run go test with -update-texts", path)
	}
	return nil
}
