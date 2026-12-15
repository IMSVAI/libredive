package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

var formatVerb = regexp.MustCompile(`%[+#]?[a-zA-Z]`)

// What a person reads is English in the code and translated in the catalog:
// every message tr gets, every progress line, every error, and the page's
// words. A new one without Korean fails here.
func TestEveryScreenTextIsInTheCatalog(t *testing.T) {
	english, korean := catalog.Messages("en"), catalog.Messages("ko")
	need := func(where, key string) {
		if english[key] == "" || korean[key] == "" {
			t.Errorf("%s: not in packages/go/i18n/locales/{en,ko}/windows.json: %q", where, key)
		}
	}
	// The console's only (English, like the logs).
	console := map[string]bool{
		"--dir needs a folder": true, "--language needs a language, such as en or ko, or system": true,
		"unknown option %s": true, "help": true, "empty image": true, "%v %s": true,
		"this installer is for Windows": true, "no GUI": true,
	}
	files, _ := filepath.Glob("*.go")
	app, _ := filepath.Glob("app/*.go")
	for _, file := range append(files, app...) {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		set := token.NewFileSet()
		tree, err := parser.ParseFile(set, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		literal := func(e ast.Expr) (string, bool) {
			switch e := e.(type) {
			case *ast.BasicLit:
				if e.Kind == token.STRING {
					if value, err := strconv.Unquote(e.Value); err == nil {
						return value, true
					}
				}
			case *ast.BinaryExpr:
				// "Copying " + name
				if left, ok := e.X.(*ast.BasicLit); ok && left.Kind == token.STRING {
					if value, err := strconv.Unquote(left.Value); err == nil {
						return value + "%s", true
					}
				}
			}
			return "", false
		}
		ast.Inspect(tree, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ValueSpec:
				// The wizard's named messages.
				if file != "wizard.go" {
					return true
				}
				for _, value := range n.Values {
					if key, ok := literal(value); ok {
						need(set.Position(n.Pos()).String(), key)
					}
				}
			case *ast.AssignStmt:
				for i, side := range n.Lhs {
					field, ok := side.(*ast.SelectorExpr)
					if !ok || i >= len(n.Rhs) || (field.Sel.Name != "status" && field.Sel.Name != "notice") {
						continue
					}
					if key, ok := literal(n.Rhs[i]); ok && key != "" {
						need(set.Position(n.Pos()).String(), key)
					}
				}
			case *ast.CallExpr:
				name := ""
				switch f := n.Fun.(type) {
				case *ast.SelectorExpr:
					name = f.Sel.Name
					if x, ok := f.X.(*ast.Ident); ok {
						name = x.Name + "." + name
					} else {
						name = "." + name
					}
				case *ast.Ident:
					name = f.Name
				}
				where := set.Position(n.Pos()).String()
				switch {
				case strings.HasSuffix(name, ".tr") && len(n.Args) > 0:
					if key, ok := literal(n.Args[0]); ok {
						need(where, key)
					}
				case name == "waiting" && len(n.Args) >= 3:
					for _, arg := range n.Args[1:3] {
						if key, ok := literal(arg); ok {
							need(where, key)
						}
					}
				case name == "in.progress" && len(n.Args) == 2, name == "errors.New", name == "fmt.Errorf":
					arg := n.Args[0]
					if name == "in.progress" {
						arg = n.Args[1]
					}
					format, ok := literal(arg)
					if !ok || console[format] || strings.HasPrefix(file, "icon") {
						return true
					}
					sample := formatVerb.ReplaceAllString(format, "7")
					if catalog.Text("ko", sample) == sample {
						t.Errorf("%s: stays English in Korean: %q", where, format)
					}
				}
			}
			return true
		})
	}

	page, err := os.ReadFile("setup.html")
	if err != nil {
		t.Fatal(err)
	}
	marked := regexp.MustCompile(`data-t>([^<]+)<`).FindAllStringSubmatch(string(page), -1)
	if len(marked) < 25 {
		t.Fatalf("only %d marked texts in setup.html", len(marked))
	}
	for _, found := range marked {
		need("setup.html", found[1])
	}
	for _, found := range regexp.MustCompile(`\bt\("([^"]+)"`).FindAllStringSubmatch(string(page), -1) {
		need("setup.html", found[1])
	}
	for _, key := range []string{"Update libredive", "Install libredive", "Close", "Finish", "System language"} {
		need("setup.html", key)
	}
}

// No language's words sit in the code: they go in the catalog.
func TestTheCodeHoldsEnglishOnly(t *testing.T) {
	var files []string
	for _, pattern := range []string{"*.go", "*.html", "app/*.go", "launcher/*.go"} {
		found, _ := filepath.Glob(pattern)
		files = append(files, found...)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			// What Korean Windows itself says when it refuses.
			if file == "installer.go" && strings.Contains(line, `strings.Contains(out, "거부")`) {
				continue
			}
			if strings.IndexFunc(line, func(r rune) bool { return unicode.Is(unicode.Hangul, r) }) >= 0 {
				t.Errorf("%s:%d: put this in the catalog: %s", file, i+1, strings.TrimSpace(line))
			}
		}
	}
}

func TestSetupLanguage(t *testing.T) {
	for _, c := range []struct {
		system      []string
		saved, flag string
		want        string
	}{
		{nil, "", "", "en"},
		{[]string{"ko-KR", "en-US"}, "", "", "ko"},
		{[]string{"en-US", "ko-KR"}, "", "", "en"},
		{[]string{"de-DE", "ko-KR"}, "", "", "ko"},
		{[]string{"de-DE"}, "", "", "en"},
		{[]string{"ko-KR"}, "en", "", "en"},
		{[]string{"ko-KR"}, "xx", "", "ko"},
		{[]string{"en-US"}, "en", "ko", "ko"},
		{[]string{"ko-KR"}, "en", "system", "ko"},
	} {
		f := &languageSystem{}
		f.languages, f.saved = c.system, c.saved
		if got := newLanguage(f, options{language: c.flag}).tag(); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

type languageSystem struct {
	windowsSystem
	languages []string
	saved     string
}

func (f *languageSystem) systemLanguages() []string { return f.languages }
func (f *languageSystem) savedLanguage() string     { return f.saved }
