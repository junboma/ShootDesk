package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestFixedValidationPatternsRetainInputRules(t *testing.T) {
	for _, test := range []struct {
		pattern, valid, invalid string
	}{
		{`^#[0-9a-fA-F]{6}$`, "#17aE75", "#177e75<script>"},
		{`^([01]\d|2[0-3]):[0-5]\d$`, "23:59", "24:00"},
		{`^[a-f0-9]{64}$`, strings.Repeat("a", 64), strings.Repeat("A", 64)},
		{`^[a-z0-9][a-z0-9_.@-]{2,63}$`, "member.name-1", "A name"},
		{`^/(docx|docs|wiki|sheets|base|mindnotes)/[^/]+`, "/docx/document/page", "/unknown/document"},
		{`^[0-6]$`, "0", "7"},
		{`^[0-9]+$`, "0001", "1.5"},
		{`^[0-9]{5}$`, "10001", "100010"},
		{`^[A-Z_]{3,64}$`, "INVALID_USER_KEY", "invalid"},
		{`^[A-Za-z0-9_@.:-]+$`, "calendar@provider.test", "calendar/path"},
		{`^[A-Za-z0-9_]+$`, "Table_1", "Table-1"},
		{`^[a-f0-9]{32}$`, strings.Repeat("1", 32), strings.Repeat("1", 31)},
		{`^[a-zA-Z0-9_-]{1,64}$`, "reference_1-A", "reference/1"},
	} {
		if !match(test.pattern, test.valid) || match(test.pattern, test.invalid) {
			t.Fatalf("validation changed for %q", test.pattern)
		}
	}
	before := len(validationPatterns)
	if !match(`^future-[0-9]{2}$`, "future-42") || match(`^future-[0-9]{2}$`, "future-no") {
		t.Fatal("unregistered patterns changed their previous matching behavior")
	}
	eq(t, len(validationPatterns), before)
}

// Match's callers are intentionally a finite set of source-code rules, not an
// external regular-expression interface or a runtime cache admission path.
func TestEveryValidationPatternIsFixedAndRegistered(t *testing.T) {
	files, err := filepath.Glob("*.go")
	must(err)
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		tree, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		must(err)
		ast.Inspect(tree, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			name, ok := call.Fun.(*ast.Ident)
			if !ok || name.Name != "match" {
				return true
			}
			value, ok := call.Args[0].(*ast.BasicLit)
			if !ok || value.Kind != token.STRING {
				t.Errorf("%s: dynamic validation pattern is not supported", file)
				return true
			}
			pattern, err := strconv.Unquote(value.Value)
			if err != nil || validationPatterns[pattern] == nil {
				t.Errorf("%s: unregistered fixed validation pattern %q", file, value.Value)
			}
			return true
		})
	}
}

func BenchmarkFixedPatternValidation(b *testing.B) {
	const pattern = `^#[0-9a-fA-F]{6}$`
	b.Run("compile-every-call-baseline", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			if !regexp.MustCompile(pattern).MatchString("#177e75") {
				b.Fatal("valid color rejected")
			}
		}
	})
	b.Run("fixed-pattern-registry", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			if !match(pattern, "#177e75") {
				b.Fatal("valid color rejected")
			}
		}
	})
}
