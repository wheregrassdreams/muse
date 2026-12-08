// count-idents classifies every occurrence of a given identifier name in Go
// source, syntax-level (no type info), to measure how many occurrences a
// blind `sed \bNAME\b NEW` would touch and how many of those are NOT the
// package-level identifier the plan means to rename (sed false positives).
//
// Each *ast.Ident named NAME is exactly one sed hit. We classify each by its
// syntactic role:
//
//	typedecl  `type NAME ...`
//	funcdecl  `func NAME(`
//	method    method name in `func (r R) NAME(`
//	field     struct/interface field `NAME T`
//	key       literal key `NAME:` or `NAME: x`
//	sel       selector suffix `x.NAME`
//	label     label `NAME:`
//	plain     everything else (type/var/const/package use or decl)
//
// For a package-level type rename, "plain" plus typedecl are wanted; the
// rest are false positives sed cannot distinguish.
//
// Usage: count-idents -name Snapshot -dir native
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	name := flag.String("name", "", "identifier name to count")
	dir := flag.String("dir", ".", "directory to walk for .go files")
	flag.Parse()
	if *name == "" {
		fmt.Fprintln(os.Stderr, "need -name")
		os.Exit(2)
	}

	fset := token.NewFileSet()
	class := map[token.Pos]string{}
	total := 0

	annotate := func(id *ast.Ident, c string) {
		if id.Name == *name {
			if _, ok := class[id.Pos()]; !ok {
				class[id.Pos()] = c
			}
		}
	}

	filepath.Walk(*dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return nil // skip broken files
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.TypeSpec:
				if x.Name != nil {
					annotate(x.Name, "typedecl")
				}
			case *ast.FuncDecl:
				if x.Name != nil {
					if x.Recv == nil {
						annotate(x.Name, "funcdecl")
					} else {
						annotate(x.Name, "method")
					}
				}
				if x.Recv != nil {
					for _, r := range x.Recv.List {
						for _, id := range r.Names {
							annotate(id, "recv")
						}
					}
				}
			case *ast.Field:
				for _, id := range x.Names {
					annotate(id, "field")
				}
			case *ast.SelectorExpr:
				annotate(x.Sel, "sel")
			case *ast.KeyValueExpr:
				if id, ok := x.Key.(*ast.Ident); ok {
					annotate(id, "key")
				}
			case *ast.ValueSpec:
				for _, id := range x.Names {
					annotate(id, "vardecl")
				}
			case *ast.LabeledStmt:
				annotate(x.Label, "label")
			case *ast.Ident:
				if x.Name == *name {
					total++
					if _, ok := class[x.Pos()]; !ok {
						class[x.Pos()] = "plain"
					}
				}
			}
			return true
		})
		return nil
	})

	counts := map[string]int{}
	for _, c := range class {
		counts[c]++
	}
	order := []string{"typedecl", "funcdecl", "method", "recv", "field", "key", "sel", "vardecl", "label", "plain"}
	fmt.Printf("== %s ==\n", *name)
	for _, k := range order {
		if counts[k] > 0 {
			fmt.Printf("%-10s %d\n", k, counts[k])
		}
	}
	fmt.Printf("%-10s %d\n", "TOTAL", total)
	risky := counts["method"] + counts["field"] + counts["key"] + counts["sel"] + counts["recv"] + counts["label"] + counts["funcdecl"]
	fmt.Printf("%-10s %d\n", "RISKY", risky)
}
