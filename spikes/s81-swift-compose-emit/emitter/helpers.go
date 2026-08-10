package main

import (
	"sort"
	"strings"

	"github.com/muthuishere/cljgo/pkg/lang"
)

func nth(l *lang.List, i int) any {
	var s lang.ISeq = l
	for n := 0; n < i && s != nil; n++ {
		s = s.Next()
	}
	if s == nil {
		return nil
	}
	return s.First()
}

func headIs(l *lang.List, name string) bool {
	s, ok := l.First().(*lang.Symbol)
	return ok && s.Name() == name
}

func kwName(k lang.Keyword) string {
	if ns, ok := k.Namespace().(string); ok && ns != "" {
		return ns + "/" + k.Name()
	}
	return k.Name()
}

func seqOf(v any) lang.ISeq {
	s, ok := v.(lang.Seqable)
	if !ok {
		return nil
	}
	return s.Seq()
}

// lineOf reads the :line the reader attached. Location is not decoration —
// a diagnostic that cannot name the source line is not much better than none.
func lineOf(v any) int {
	o, ok := v.(lang.IObj)
	if !ok || o.Meta() == nil {
		return 0
	}
	if n, ok := o.Meta().ValAt(lang.NewKeyword("line")).(int64); ok {
		return int(n)
	}
	if n, ok := o.Meta().ValAt(lang.NewKeyword("line")).(int); ok {
		return n
	}
	return 0
}

// keyOf extracts ^{:key expr} metadata from a form.
func keyOf(v any, sc scopeCtx) Expr {
	o, ok := v.(lang.IObj)
	if !ok || o.Meta() == nil {
		return nil
	}
	raw := o.Meta().ValAt(lang.NewKeyword("key"))
	if raw == nil {
		return nil
	}
	e, _ := analyzeExpr(raw, sc)
	return e
}

func cat(ds ...[]diag) []diag {
	var out []diag
	for _, d := range ds {
		out = append(out, d...)
	}
	return out
}

func sortProps(p []Prop) {
	sort.Slice(p, func(i, j int) bool { return p[i].Name < p[j].Name })
}

func allowedList() string {
	var ks []string
	for k := range allowedCalls {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return strings.Join(ks, " ")
}

func (p *Program) hasEvent(id string) bool {
	for _, e := range p.Events {
		if e == id {
			return true
		}
	}
	return false
}

// pascal turns task-row into TaskRow; camel turns it into taskRow.
func pascal(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '/' || r == '_' })
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]))
		b.WriteString(p[1:])
	}
	return b.String()
}

func camel(s string) string {
	p := pascal(s)
	if p == "" {
		return p
	}
	return strings.ToLower(p[:1]) + p[1:]
}

func sortStrings(s []string) { sort.Strings(s) }
