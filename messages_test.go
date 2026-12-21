package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// unmarkedCommand finds the commands messages name most: todomux's own and
// go install.
var unmarkedCommand = regexp.MustCompile(`\brun todomux\b|\btodomux (serve|update|mcp|show|add|config)\b|\bgo install\b`)

// notMessages are constants that name a command in what isn't a message.
var notMessages = map[string]bool{
	"unitMark": true, // a line of the unit file
}

// TestCommandsInMessagesAreMarked keeps every command a message names
// marked, so that the command line can quote it and the app color it: with
// backticks in a quoted string, and with the single quotes it prints in
// help text, which is a raw string that can't hold backticks, or a flag's
// usage, where pflag takes backticks to name the flag's value. A cobra
// Example is all commands, and isn't marked.
func TestCommandsInMessagesAreMarked(t *testing.T) {
	fset := token.NewFileSet()
	checked := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) && path != "." {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		skip, help := map[*ast.BasicLit]bool{}, map[*ast.BasicLit]bool{}
		within := func(n ast.Node, set map[*ast.BasicLit]bool) {
			ast.Inspect(n, func(n ast.Node) bool {
				if lit, ok := n.(*ast.BasicLit); ok {
					set[lit] = true
				}
				return true
			})
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.KeyValueExpr:
				if key, ok := n.Key.(*ast.Ident); ok && key.Name == "Example" {
					within(n.Value, skip)
				}
			case *ast.ValueSpec:
				for _, name := range n.Names {
					if notMessages[name.Name] {
						within(n, skip)
					}
				}
			case *ast.CallExpr:
				if flagSet(n.Fun) {
					within(n, help)
				}
			}
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING || skip[lit] {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatalf("%s: %v", fset.Position(lit.Pos()), err)
			}
			mark := "`"
			if strings.HasPrefix(lit.Value, "`") || help[lit] {
				mark = "'"
			}
			checked++
			if m := unmarkedCommand.FindString(unmarked(s, mark)); m != "" {
				t.Errorf("%s: %q names a command: put the command between %s and %s", fset.Position(lit.Pos()), m, mark, mark)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("found no strings")
	}
}

// flagSet reports whether fun is a method of a command's flags, as in
// cmd.Flags().StringVar.
func flagSet(fun ast.Expr) bool {
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	call, ok := sel.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	flags, ok := call.Fun.(*ast.SelectorExpr)
	return ok && (flags.Sel.Name == "Flags" || flags.Sel.Name == "PersistentFlags")
}

// unmarked is s without what is marked in it, a mark with no second one
// marking the rest (the string goes on in another, after a value).
func unmarked(s, mark string) string {
	var b strings.Builder
	for {
		before, after, found := strings.Cut(s, mark)
		b.WriteString(before)
		if !found {
			return b.String()
		}
		_, rest, closed := strings.Cut(after, mark)
		if !closed {
			return b.String()
		}
		s = rest
	}
}
