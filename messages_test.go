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
	"unitMark":  true, // a line of the unit file
	"plistMark": true, // and of the agent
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

// kinds are the names of todo's sentinels, and the endings their texts would
// give a message.
var (
	kinds       = map[string]bool{"ErrNotFound": true, "ErrInvalid": true, "ErrConflict": true}
	kindEndings = regexp.MustCompile(`(^|: )(not found|invalid|conflict)$`)
)

// TestErrorsDontNameTheirKind keeps the text of todo's sentinels out of what
// a user reads, as in "task title is empty: invalid". The code uses a
// sentinel only to test for one: an error of its kind is made with
// todo.NotFoundf, Invalidf or Conflictf, whose message says all there is.
func TestErrorsDontNameTheirKind(t *testing.T) {
	defines := map[string]bool{ // the sentinels themselves, and the network's codes for them
		filepath.Join("internal", "todo", "errors.go"): true,
		filepath.Join("internal", "wire", "errors.go"): true,
	}
	fset := token.NewFileSet()
	tests, made := 0, 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "todotest" || strings.HasPrefix(d.Name(), ".")) && path != "." {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || defines[path] {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				switch name := called(call.Fun); name {
				case "errors.Is":
					tests++
					return false
				case "todo.NotFoundf", "todo.Invalidf", "todo.Conflictf", "NotFoundf", "Invalidf", "Conflictf":
					made++
					if lit, ok := call.Args[0].(*ast.BasicLit); ok {
						if s, err := strconv.Unquote(lit.Value); err != nil || kindEndings.MatchString(s) {
							t.Errorf("%s: the message %s ends in its kind", fset.Position(lit.Pos()), lit.Value)
						}
					}
				}
			}
			name := ""
			switch n := n.(type) {
			case *ast.SelectorExpr:
				if x, ok := n.X.(*ast.Ident); ok && x.Name != "todo" {
					return false // another package's, such as exec.ErrNotFound
				}
				name = n.Sel.Name
			case *ast.Ident:
				name = n.Name
			}
			if kinds[name] {
				t.Errorf("%s: %s is used other than in errors.Is: make the error with todo.NotFoundf, Invalidf or Conflictf", fset.Position(n.Pos()), name)
				return false
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if tests == 0 || made == 0 {
		t.Fatalf("found %d tests for an error and %d errors made, want some of each", tests, made)
	}
}

// called is the name of the function a call calls, with its package's.
func called(fun ast.Expr) string {
	switch fun := fun.(type) {
	case *ast.Ident:
		return fun.Name
	case *ast.SelectorExpr:
		if x, ok := fun.X.(*ast.Ident); ok {
			return x.Name + "." + fun.Sel.Name
		}
	}
	return ""
}
