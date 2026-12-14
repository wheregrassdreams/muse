// pkg-symbols prints the top-level declarations of the Go files in one
// directory, one per line:
//
//	pkg<TAB>kind<TAB>receiver<TAB>name<TAB>file
//
// kind is func, method, type, var or const; receiver is empty except for
// methods. Test files are included and keep their own package name, so the
// caller can compare production and external-test packages separately.
// The command is deliberately tiny and dependency-free: merge-pkg.sh uses it
// to detect symbol collisions before merging two packages.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func receiverName(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.StarExpr:
		return receiverName(v.X)
	case *ast.IndexExpr:
		return receiverName(v.X)
	case *ast.IndexListExpr:
		return receiverName(v.X)
	case *ast.ParenExpr:
		return receiverName(v.X)
	case *ast.Ident:
		return v.Name
	}
	return "?"
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: pkg-symbols DIR")
		os.Exit(2)
	}
	dir := os.Args[1]
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
		return strings.HasSuffix(fi.Name(), ".go")
	}, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var lines []string
	for pkgName, pkg := range pkgs {
		for _, file := range pkg.Files {
			filePath := fset.Position(file.Pos()).Filename
			if filePath == "" {
				filePath = filepath.Join(dir, "?")
			}
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					kind, recv := "func", ""
					if d.Recv != nil && len(d.Recv.List) > 0 {
						kind = "method"
						recv = receiverName(d.Recv.List[0].Type)
					}
					lines = append(lines, fmt.Sprintf("%s\t%s\t%s\t%s\t%s",
						pkgName, kind, recv, d.Name.Name, filePath))
				case *ast.GenDecl:
					switch d.Tok {
					case token.TYPE:
						for _, spec := range d.Specs {
							if ts, ok := spec.(*ast.TypeSpec); ok {
								lines = append(lines, fmt.Sprintf("%s\ttype\t\t%s\t%s",
									pkgName, ts.Name.Name, filePath))
							}
						}
					case token.VAR, token.CONST:
						kind := "var"
						if d.Tok == token.CONST {
							kind = "const"
						}
						for _, spec := range d.Specs {
							if vs, ok := spec.(*ast.ValueSpec); ok {
								for _, name := range vs.Names {
									lines = append(lines, fmt.Sprintf("%s\t%s\t\t%s\t%s",
										pkgName, kind, name.Name, filePath))
								}
							}
						}
					}
				}
			}
		}
	}
	sort.Strings(lines)
	for _, line := range lines {
		fmt.Println(line)
	}
}
