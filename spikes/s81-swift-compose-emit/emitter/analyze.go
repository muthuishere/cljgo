package main

import (
	"fmt"
	"strings"

	"github.com/muthuishere/cljgo/pkg/lang"
	"github.com/muthuishere/cljgo/pkg/reader"
)

// Analyze reads DSL source through cljgo's PRODUCTION reader — not a bespoke
// parser — so the thing tested is the thing that ships, and so `^{:key ...}`
// metadata, keyword namespacing and number parsing behave exactly as Clojure
// does everywhere else in the toolchain.
func Analyze(src string) (*Program, []diag) {
	forms, err := reader.New(strings.NewReader(src)).ReadAll()
	if err != nil {
		return nil, []diag{{0, "read error: " + err.Error()}}
	}

	p := &Program{}
	var ds []diag

	// pass 1: collect declared events, so :on-tap can be checked against them
	for _, f := range forms {
		if l, ok := f.(*lang.List); ok && headIs(l, "defevent") {
			if kw, ok := nth(l, 1).(lang.Keyword); ok {
				p.Events = append(p.Events, kwName(kw))
			}
		}
	}

	// pass 2: views
	for _, f := range forms {
		l, ok := f.(*lang.List)
		if !ok {
			continue
		}
		switch {
		case headIs(l, "ns"):
			if s, ok := nth(l, 1).(*lang.Symbol); ok {
				p.NS = s.Name()
			}
		case headIs(l, "defnative"):
			n, d := analyzeNative(l)
			ds = append(ds, d...)
			if n != nil {
				p.Natives = append(p.Natives, n)
			}
		case headIs(l, "defui"):
			v, d := analyzeView(p, l)
			ds = append(ds, d...)
			if v != nil {
				p.Views = append(p.Views, v)
			}
		}
	}
	if len(p.Views) == 0 && len(ds) == 0 {
		ds = append(ds, diag{0, "no defui forms found"})
	}
	return p, ds
}

func analyzeNative(l *lang.List) (*Native, []diag) {
	name, ok := nth(l, 1).(*lang.Symbol)
	if !ok {
		return nil, []diag{{lineOf(l), "defnative: expected a name symbol"}}
	}
	n := &Native{Name: name.Name(), Line: lineOf(l)}
	opts, _ := nth(l, 2).(lang.IPersistentMap)
	if opts == nil {
		return nil, []diag{{n.Line, "defnative " + n.Name + ": needs {:props .. :ios \"..\" :android \"..\"}"}}
	}
	n.IOS, _ = opts.ValAt(lang.NewKeyword("ios")).(string)
	n.Android, _ = opts.ValAt(lang.NewKeyword("android")).(string)
	var ds []diag
	if n.IOS == "" || n.Android == "" {
		// Both sides are required. A native component that exists on only one
		// platform is a hole the DSL would hide until an Android build failed.
		ds = append(ds, diag{n.Line, "defnative " + n.Name + ": both :ios and :android names are required"})
	}
	if props, ok := opts.ValAt(lang.NewKeyword("props")).(lang.IPersistentMap); ok {
		for s := seqOf(props); s != nil; s = s.Next() {
			e, ok := s.First().(*lang.MapEntry)
			if !ok {
				continue
			}
			k, _ := e.Key().(lang.Keyword)
			pr := Prop{Name: kwName(k)}
			switch t := e.Val().(type) {
			case lang.Keyword:
				pr.Type = kwName(t)
			case *lang.Vector:
				if t.Count() == 2 {
					pr.Type = "vec-of"
					if el, ok := t.Nth(1).(lang.Keyword); ok {
						pr.Elem = kwName(el)
					}
				}
			}
			n.Props = append(n.Props, pr)
		}
	}
	sortProps(n.Props)
	return n, ds
}

func analyzeView(p *Program, l *lang.List) (*View, []diag) {
	var ds []diag
	name, ok := nth(l, 1).(*lang.Symbol)
	if !ok {
		return nil, []diag{{0, "defui: expected a name symbol"}}
	}
	v := &View{Name: name.Name(), Line: lineOf(l)}

	// {:props {...}}
	opts, _ := nth(l, 2).(lang.IPersistentMap)
	if opts == nil {
		return nil, []diag{{v.Line, "defui " + v.Name + ": missing options map with :props"}}
	}
	props, _ := opts.ValAt(lang.NewKeyword("props")).(lang.IPersistentMap)
	if props == nil {
		// Props are declared, not inferred. That is what lets the emitter
		// generate a typed Swift struct and a Kotlin @Immutable data class —
		// and @Immutable is what keeps Compose able to SKIP recomposition.
		return nil, []diag{{v.Line, "defui " + v.Name + ": :props is required (Compose needs @Immutable typed props to stay skippable)"}}
	}
	for s := seqOf(props); s != nil; s = s.Next() {
		e, ok := s.First().(*lang.MapEntry)
		if !ok {
			continue
		}
		k, _ := e.Key().(lang.Keyword)
		pr := Prop{Name: kwName(k)}
		switch t := e.Val().(type) {
		case lang.Keyword:
			pr.Type = kwName(t)
		case *lang.Vector: // [:vec-of :task]
			if t.Count() == 2 {
				pr.Type = "vec-of"
				if el, ok := t.Nth(1).(lang.Keyword); ok {
					pr.Elem = kwName(el)
				}
			}
		}
		if pr.Type == "" {
			ds = append(ds, diag{v.Line, fmt.Sprintf("defui %s: prop %s has an unreadable type", v.Name, pr.Name)})
		}
		v.Props = append(v.Props, pr)
	}
	sortProps(v.Props)

	body := nth(l, 3)
	scope := scopeCtx{views: p, props: v.Props, line: v.Line}
	n, d := analyzeNode(body, scope, "")
	ds = append(ds, d...)
	v.Body = n
	return v, ds
}

type scopeCtx struct {
	views *Program
	props []Prop
	binds []string // `for` bindings in scope
	// line is the nearest ENCLOSING form's line. The reader annotates only
	// lists and symbols — vector/map literals carry no position, deliberately,
	// because JVM Clojure's (meta [1 2]) is nil and polluting user ^metadata
	// with position keys would be wrong (pkg/reader/reader.go annotate()).
	// So an element inherits its enclosing form's line rather than reporting 0.
	line int
}

func (s scopeCtx) at(v any) int {
	if l := lineOf(v); l != 0 {
		return l
	}
	return s.line
}

func (s scopeCtx) known(name string) bool {
	for _, p := range s.props {
		if p.Name == name {
			return true
		}
	}
	for _, b := range s.binds {
		if b == name {
			return true
		}
	}
	return false
}

// analyzeNode walks one body form. `parent` carries the enclosing scope kind
// ("stack" / "list" / "") so scope-dependent rules are checked at COMPILE time
// rather than discovered as a Kotlin compile error later.
func analyzeNode(form any, sc scopeCtx, parent string) (Node, []diag) {
	switch f := form.(type) {
	case string:
		return &Lit{V: f}, nil

	case *lang.List: // (if ...) / (for ...)
		switch {
		case headIs(f, "if"):
			if l := lineOf(f); l != 0 {
				sc.line = l
			}
			cond, d1 := analyzeExpr(nth(f, 1), sc)
			then, d2 := analyzeNode(nth(f, 2), sc, parent)
			els, d3 := analyzeNode(nth(f, 3), sc, parent)
			return &If{Cond: cond, Then: then, Else: els}, cat(d1, d2, d3)
		case headIs(f, "for"):
			if l := lineOf(f); l != 0 {
				sc.line = l
			}
			bindV, _ := nth(f, 1).(*lang.Vector)
			if bindV == nil || bindV.Count() != 2 {
				return nil, []diag{{lineOf(f), "for: expected [binding coll]"}}
			}
			bs, _ := bindV.Nth(0).(*lang.Symbol)
			coll, d1 := analyzeExpr(bindV.Nth(1), sc)
			inner := sc
			if bs != nil {
				inner.binds = append(append([]string{}, sc.binds...), bs.Name())
			}
			body, d2 := analyzeNode(nth(f, 2), inner, parent)
			key := keyOf(nth(f, 2), inner)
			ds := cat(d1, d2)
			if key == nil {
				// Keyless lists are UNGRAMMATICAL, not merely discouraged.
				// Without a key Compose falls back to position and reuses the
				// wrong slots on insert/remove, and SwiftUI loses identity.
				ds = append(ds, diag{lineOf(f), "for: every item needs ^{:key ...} — keyless lists are not emittable"})
			}
			name := ""
			if bs != nil {
				name = bs.Name()
			}
			return &For{Bind: name, Coll: coll, Key: key, Body: body}, ds
		}
		return nil, []diag{{lineOf(f), "only (if ...) and (for ...) are allowed in a view body; logic belongs in defevent"}}

	case *lang.Vector: // [:tag {props} children...]
		return analyzeElem(f, sc, parent)
	}
	return nil, []diag{{sc.line, fmt.Sprintf("unexpected form in view body: %T", form)}}
}

func analyzeElem(v *lang.Vector, sc scopeCtx, parent string) (Node, []diag) {
	var ds []diag
	line := sc.at(v)
	if v.Count() == 0 {
		return nil, []diag{{line, "empty element"}}
	}
	tagKw, ok := v.Nth(0).(lang.Keyword)
	if !ok {
		// [component-name props] — a call to another defui
		if s, ok := v.Nth(0).(*lang.Symbol); ok {
			e := &Elem{Tag: "@" + s.Name(), Props: map[string]Expr{}, Line: line}
			if v.Count() > 1 {
				if m, ok := v.Nth(1).(lang.IPersistentMap); ok {
					e.Props, ds = exprMap(m, sc)
				} else if arg, ok := v.Nth(1).(*lang.Symbol); ok {
					e.Props["_"] = ERef{Name: arg.Name()}
					if !sc.known(arg.Name()) {
						ds = append(ds, diag{line, "unknown binding: " + arg.Name()})
					}
				}
			}
			return e, ds
		}
		return nil, []diag{{line, "element must start with a keyword tag"}}
	}
	tag := kwName(tagKw)
	w, known := vocabulary[tag]
	if !known {
		// A closed vocabulary is the design, not a limitation — anything else
		// is an imported native component. Failing loudly here is the point.
		return nil, []diag{{line, fmt.Sprintf("unknown widget :%s — the vocabulary is closed; import a native component instead", tag)}}
	}

	e := &Elem{Tag: tag, Props: map[string]Expr{}, Line: line}
	idx := 1
	if v.Count() > 1 {
		if m, ok := v.Nth(1).(lang.IPersistentMap); ok {
			idx = 2
			pm, d := exprMap(m, sc)
			ds = append(ds, d...)
			// pull out the structured keys
			for k, val := range pm {
				switch k {
				case "modifiers", "on-tap", "on-change":
				default:
					e.Props[k] = val
				}
			}
			if mods, ok := m.ValAt(lang.NewKeyword("modifiers")).(*lang.Vector); ok {
				e.Modifiers, d = analyzeMods(mods, sc, parent, line)
				ds = append(ds, d...)
			}
			for _, ev := range []string{"on-tap", "on-change"} {
				if raw, ok := m.ValAt(lang.NewKeyword(ev)).(*lang.Vector); ok {
					evt, d := analyzeEvent(raw, sc, line)
					ds = append(ds, d...)
					if evt != nil {
						if !sc.views.hasEvent(evt.ID) {
							ds = append(ds, diag{line, "unknown event :" + evt.ID + " — no matching defevent"})
						}
						e.Event = evt
					}
				}
			}
		}
	}

	childScope := ""
	switch {
	case w.stackScope:
		childScope = "stack"
	case w.listScope:
		childScope = "list"
	}
	for i := idx; i < v.Count(); i++ {
		if !w.container {
			ds = append(ds, diag{line, fmt.Sprintf(":%s takes no children", tag)})
			break
		}
		c, d := analyzeNode(v.Nth(i), sc, childScope)
		ds = append(ds, d...)
		if c != nil {
			e.Children = append(e.Children, c)
		}
	}
	e.Key = keyOf(v, sc)
	if parent == "list" && e.Key == nil {
		ds = append(ds, diag{line, "items inside :list need ^{:key ...}"})
	}
	return e, ds
}

func analyzeMods(v *lang.Vector, sc scopeCtx, parent string, line int) ([]Mod, []diag) {
	var out []Mod
	var ds []diag
	for i := 0; i < v.Count(); i++ {
		mv, ok := v.Nth(i).(*lang.Vector)
		if !ok || mv.Count() == 0 {
			ds = append(ds, diag{line, "each modifier must be a vector [:name args...]"})
			continue
		}
		nk, ok := mv.Nth(0).(lang.Keyword)
		if !ok {
			ds = append(ds, diag{line, "modifier name must be a keyword"})
			continue
		}
		m := Mod{Name: kwName(nk), Args: map[string]Expr{}}
		if need, scoped := scopedModifiers[m.Name]; scoped && parent != need {
			// Modifier.weight() is a RowScope/ColumnScope MEMBER in Compose.
			// Emitted outside a stack it does not compile — so reject it here,
			// where the error can name the DSL line.
			ds = append(ds, diag{line, fmt.Sprintf(":%s is only legal directly inside a stack (it is a %sScope member)", m.Name, need)})
		}
		for j := 1; j < mv.Count(); j++ {
			switch a := mv.Nth(j).(type) {
			case lang.IPersistentMap:
				am, d := exprMap(a, sc)
				ds = append(ds, d...)
				for k, val := range am {
					m.Args[k] = val
				}
			default:
				ex, d := analyzeExpr(a, sc)
				ds = append(ds, d...)
				m.Pos = append(m.Pos, ex)
			}
		}
		out = append(out, m)
	}
	return out, ds
}

func analyzeEvent(v *lang.Vector, sc scopeCtx, line int) (*Event, []diag) {
	if v.Count() == 0 {
		return nil, []diag{{line, "event vector is empty"}}
	}
	kw, ok := v.Nth(0).(lang.Keyword)
	if !ok {
		return nil, []diag{{line, "event must start with a keyword id"}}
	}
	e := &Event{ID: kwName(kw), Payload: map[string]Expr{}}
	var ds []diag
	if v.Count() > 1 {
		if m, ok := v.Nth(1).(lang.IPersistentMap); ok {
			e.Payload, ds = exprMap(m, sc)
		}
	}
	return e, ds
}

// ------------------------------------------------------------------- exprs

func analyzeExpr(form any, sc scopeCtx) (Expr, []diag) {
	switch f := form.(type) {
	case nil:
		return nil, nil
	case string:
		return EStr{V: f}, nil
	case int64:
		return EInt{V: f}, nil
	case int:
		return EInt{V: int64(f)}, nil
	case bool:
		return EBool{V: f}, nil
	case lang.Keyword:
		return EKw{V: kwName(f)}, nil
	case *lang.Symbol:
		if !sc.known(f.Name()) {
			return ERef{Name: f.Name()}, []diag{{sc.at(f), "unknown binding: " + f.Name() + " (declare it in :props)"}}
		}
		return ERef{Name: f.Name()}, nil
	case *lang.List:
		// (:id t) — keyword-as-accessor. Checked BEFORE the symbol case,
		// because a Keyword head is not a Symbol and would otherwise fall
		// through to "expected a function call".
		if kw, ok := f.First().(lang.Keyword); ok {
			recv, d := analyzeExpr(nth(f, 1), sc)
			return EField{Recv: recv, Field: kwName(kw)}, d
		}
		h, _ := f.First().(*lang.Symbol)
		if h == nil {
			return nil, []diag{{lineOf(f), "expected a function call"}}
		}
		if h.Name() == "if" { // value-position if — see EIf
			c, d1 := analyzeExpr(nth(f, 1), sc)
			t, d2 := analyzeExpr(nth(f, 2), sc)
			e, d3 := analyzeExpr(nth(f, 3), sc)
			return EIf{Cond: c, Then: t, Else: e}, cat(d1, d2, d3)
		}
		arity, allowed := allowedCalls[h.Name()]
		if !allowed {
			return nil, []diag{{lineOf(f), "call to '" + h.Name() + "' is not allowed in a view body; only " + allowedList() + " are (logic belongs in defevent)"}}
		}
		var args []Expr
		var ds []diag
		for i := 1; i <= arity; i++ {
			a, d := analyzeExpr(nth(f, i), sc)
			ds = append(ds, d...)
			args = append(args, a)
		}
		return ECall{Fn: h.Name(), Args: args}, ds
	}
	// (:id t) reads as a list whose head is a Keyword
	if l, ok := form.(*lang.List); ok {
		if kw, ok := l.First().(lang.Keyword); ok {
			recv, d := analyzeExpr(nth(l, 1), sc)
			return EField{Recv: recv, Field: kwName(kw)}, d
		}
	}
	return nil, []diag{{0, fmt.Sprintf("unsupported expression: %T", form)}}
}

func exprMap(m lang.IPersistentMap, sc scopeCtx) (map[string]Expr, []diag) {
	out := map[string]Expr{}
	var ds []diag
	for s := seqOf(m); s != nil; s = s.Next() {
		e, ok := s.First().(*lang.MapEntry)
		if !ok {
			continue
		}
		k, ok := e.Key().(lang.Keyword)
		if !ok {
			continue
		}
		// Structured keys are consumed by dedicated analyzers, not as
		// expressions: :modifiers is an ordered vector, and :on-* are event
		// vectors whose head is an id, not a value.
		switch kwName(k) {
		case "modifiers", "on-tap", "on-change":
			continue
		}
		ex, d := analyzeExpr(e.Val(), sc)
		ds = append(ds, d...)
		if ex != nil {
			out[kwName(k)] = ex
		}
	}
	return out, ds
}
