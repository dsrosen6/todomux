package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/dsrosen6/todomux"

// TestDependencyRule checks the package boundaries: todo depends on no other
// todomux package, tui only on todo, wire only on todo, httpserver and
// httpclient only on todo and wire, mcpserver only on todo and the app's date
// format, daemon and browser on none, only cli imports cobra or viper, and only mcpserver
// the MCP SDK.
func TestDependencyRule(t *testing.T) {
	imports := packageImports(t)
	if len(imports) == 0 {
		t.Fatal("found no packages")
	}
	for pkg, deps := range imports {
		for _, dep := range deps {
			internal, isInternal := strings.CutPrefix(dep, module+"/")
			switch {
			case isUnder(pkg, "internal/todo") && isInternal && !isUnder(internal, "internal/todo"):
				t.Errorf("%s imports %s; todo must not depend on other todomux packages", pkg, dep)
			case isUnder(pkg, "internal/tui") && isInternal && !isUnder(internal, "internal/todo") && !isUnder(internal, "internal/tui"):
				t.Errorf("%s imports %s; tui may depend only on todo", pkg, dep)
			case isUnder(pkg, "internal/wire") && isInternal && !isUnder(internal, "internal/todo"):
				t.Errorf("%s imports %s; wire may depend only on todo", pkg, dep)
			case isUnder(pkg, "internal/httpserver") && isInternal && !isUnder(internal, "internal/todo") && !isUnder(internal, "internal/wire") && !isUnder(internal, "internal/httpserver"):
				t.Errorf("%s imports %s; httpserver may depend only on todo and wire", pkg, dep)
			case isUnder(pkg, "internal/httpclient") && isInternal && !isUnder(internal, "internal/todo") && !isUnder(internal, "internal/wire"):
				t.Errorf("%s imports %s; httpclient may depend only on todo and wire", pkg, dep)
			case isUnder(pkg, "internal/mcpserver") && isInternal && !isUnder(internal, "internal/todo") && internal != "internal/tui/datefmt":
				t.Errorf("%s imports %s; mcpserver may depend only on todo and tui/datefmt", pkg, dep)
			case (isUnder(dep, "github.com/modelcontextprotocol") || isUnder(dep, "github.com/google/jsonschema-go")) && pkg != "internal/mcpserver":
				t.Errorf("%s imports %s; only internal/mcpserver may", pkg, dep)
			case isUnder(pkg, "internal/daemon") && isInternal:
				t.Errorf("%s imports %s; daemon must not depend on other todomux packages", pkg, dep)
			case isUnder(pkg, "internal/browser") && isInternal:
				t.Errorf("%s imports %s; browser must not depend on other todomux packages", pkg, dep)
			case (isUnder(dep, "github.com/spf13/cobra") || isUnder(dep, "github.com/spf13/viper")) && pkg != "internal/cli":
				t.Errorf("%s imports %s; only internal/cli may", pkg, dep)
			}
		}
	}
}

// packageImports maps each package directory (relative to the module root)
// to the imports of its non-test files.
func packageImports(t *testing.T) map[string][]string {
	t.Helper()
	imports := map[string][]string{}
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (strings.HasPrefix(d.Name(), ".") && p != ".") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		pkg := filepath.ToSlash(filepath.Dir(p))
		for _, imp := range f.Imports {
			dep, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			imports[pkg] = append(imports[pkg], dep)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return imports
}

// isUnder reports whether p is dir or inside it.
func isUnder(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, dir+"/")
}
