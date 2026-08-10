// Package main — s81 UI emitter: Clojure DSL -> SwiftUI + Jetpack Compose.
//
// The tree below is a UI-specific domain model, deliberately NOT a general IR.
// A general IR would be a second code path for every language semantic, which
// the simplicity doctrine refuses. This models ~25 widget forms and nothing
// else; anything outside the vocabulary is an imported native component.
package main

import "fmt"

// ---------------------------------------------------------------- expressions

// Expr is the closed set of expressions the DSL admits inside a view body.
// It is intentionally tiny: view bodies are shapes, not programs. Logic lives
// in defevent handlers, which run in the C core and are never emitted.
type Expr interface{ isExpr() }

type ERef struct{ Name string }        // a declared prop, e.g. title
type EStr struct{ V string }           // "hello"
type EInt struct{ V int64 }            //
type EBool struct{ V bool }            //
type EKw struct{ V string }            // :check-circle-fill
type ECall struct {                    // a whitelisted pure predicate
	Fn   string
	Args []Expr
}
// EIf is `if` in VALUE position: (if done :check-circle-fill :circle).
// This is preferred over a view-level if wherever it applies. A view-level
// branch produces two structurally DIFFERENT nodes, so both frameworks tear
// down and rebuild on switch — no transition is possible and Compose loses the
// slot. A value-level branch keeps ONE node whose property changes, which is
// the shape symbolEffect(.replace) / animateContentSize need to morph.
type EIf struct{ Cond, Then, Else Expr }

type EField struct { // (:id t) / (get t :id) — keyword access on a binding
	Recv  Expr
	Field string
}

func (ERef) isExpr()   {}
func (EStr) isExpr()   {}
func (EInt) isExpr()   {}
func (EBool) isExpr()  {}
func (EKw) isExpr()    {}
func (ECall) isExpr()  {}
func (EField) isExpr() {}
func (EIf) isExpr()    {}

// callable predicates. Closed on purpose: an open set would mean emitting
// arbitrary Clojure into Swift and Kotlin, which is the unaffordable fork.
var allowedCalls = map[string]int{
	"not":    1,
	"empty?": 1,
	"=":      2,
	"not=":   2,
	"<":      2,
	">":      2,
}

// ---------------------------------------------------------------------- nodes

type Node interface{ isNode() }

// Elem is a widget: [:hstack {props} children...]
type Elem struct {
	Tag       string
	Props     map[string]Expr
	Modifiers []Mod  // ORDERED — Compose modifier order is semantic
	Event     *Event // :on-tap [:evt {payload}]
	Children  []Node
	Key       Expr // from ^{:key ...}; required inside :list
	Line      int
}

// If lowers to a literal if/else INSIDE the view builder — never a view value.
// Assigning either branch to a variable is what forces AnyView and kills
// SwiftUI's diffing, so the emitter has no path that produces one.
type If struct {
	Cond       Expr
	Then, Else Node
}

// For lowers to ForEach(_, id:) / items(key=). The key is mandatory.
type For struct {
	Bind string
	Coll Expr
	Key  Expr
	Body Node
}

// Lit is a bare string child: [:text "Add"]
type Lit struct{ V string }

func (*Elem) isNode() {}
func (*If) isNode()   {}
func (*For) isNode()  {}
func (*Lit) isNode()  {}

type Mod struct {
	Name string
	Args map[string]Expr
	Pos  []Expr
}

type Event struct {
	ID      string // "task/toggled"
	Payload map[string]Expr
}

// ----------------------------------------------------------------- view + prop

type Prop struct {
	Name string
	Type string // :long :string :bool :vec-of
	Elem string // element type when Type == "vec-of"
}

// View is one defui — and therefore exactly ONE Swift struct and ONE
// @Composable, with a fixed name and signature. That stability is what keeps
// Xcode Previews and Live Edit on their body-patch fast paths; only bodies
// change between regenerations.
type View struct {
	Name  string
	Props []Prop
	Body  Node
	Line  int
}

type Program struct {
	NS      string
	Views   []*View
	Natives []*Native
	Events  []string // declared defevent ids, for validating :on-tap targets
}

// Native is an IMPORTED hand-written component. This is the primary extension
// point, not an escape hatch: the built-in vocabulary is closed on purpose, so
// anything outside it (canvas, charts, camera, maps, Lottie) arrives as a real
// SwiftUI View and a real @Composable that a human wrote once per platform.
// The DSL knows only its NAME and its PROP TYPES.
type Native struct {
	Name    string
	Props   []Prop
	IOS     string // Swift type name
	Android string // Kotlin composable name
	Line    int
}

// ------------------------------------------------------------------ vocabulary

// widget describes one of the closed ~25 forms.
type widget struct {
	// container reports whether children are allowed.
	container bool
	// stackScope reports whether this element establishes RowScope/ColumnScope,
	// inside which :weight is legal. Modifier.weight() is a RowScope MEMBER in
	// Compose, not a free extension — emitting it elsewhere does not compile.
	stackScope bool
	// listScope reports whether children require ^{:key ...}.
	listScope bool
}

var vocabulary = map[string]widget{
	"vstack":     {container: true, stackScope: true},
	"hstack":     {container: true, stackScope: true},
	"zstack":     {container: true},
	"screen":     {container: true},
	"list":       {container: true, listScope: true},
	"scroll":     {container: true},
	"text":       {},
	"button":     {container: true},
	"image":      {},
	"icon":       {},
	"text-field": {},
	"toggle":     {},
	"spacer":     {},
	"divider":    {},
}

// scope-only modifiers, keyed by the scope they require.
var scopedModifiers = map[string]string{"weight": "stack"}

// icons maps DSL icon keywords to each platform's own name. The DSL must not
// leak SF Symbol strings (they do not exist on Android) nor Material names
// (they do not exist on iOS) — a shared keyword is the only honest form.
var icons = map[string]struct{ ios, android string }{
	"check-circle-fill": {"checkmark.circle.fill", "Icons.Filled.CheckCircle"},
	"circle":            {"circle", "Icons.Outlined.Circle"},
	"plus":              {"plus", "Icons.Filled.Add"},
	"trash":             {"trash", "Icons.Filled.Delete"},
}

// viewsByName lets a component call expand into the target's DECLARED props.
// `[task-row t]` must become TaskRow(done: t.done, id: t.id, title: t.title),
// not an untyped pass-through — the boundary is statically typed on both sides.
var viewsByName map[string]*View
var nativesByName map[string]*Native

func indexViews(p *Program) {
	viewsByName = map[string]*View{}
	for _, v := range p.Views {
		viewsByName[v.Name] = v
	}
	nativesByName = map[string]*Native{}
	for _, n := range p.Natives {
		nativesByName[n.Name] = n
	}
}

type diag struct {
	Line int
	Msg  string
}

func (d diag) Error() string { return fmt.Sprintf("line %d: %s", d.Line, d.Msg) }
