# How to write a TySE extension in Go or Starlark

Suppose a field guide has a short index at the end of each section. In
a wide frame you want the heading on the left and the entries on the
right. In a narrow frame you want the heading above the entries. Can
the longest entry fit in half the frame without wrapping? The answer
depends on the words, the chosen font and the width available **on this
layout attempt**.

We'll build that formatter twice, in Go and in Starlark, and run both
against the same HTML. Then we'll write a Go producer that adds a notice
inside an entry. You'll see where the application chooses an extension,
what the engine passes to it, and how to find the offending element when
a call fails.

| If you want to… | Start here |
| --- | --- |
| Run the examples locally | [Set up the exercise](#2-set-up-the-exercise) |
| Design a new call | [Choose a kind](#1-choose-a-kind) and [name the inputs](#3-name-the-inputs) |
| Write a formatter | [Go](#5-write-the-go-formatter) or [Starlark](#6-write-the-starlark-formatter) |
| Control page breaks or add a heading | [Go producers](#7-write-a-go-producer) |
| Connect an application | [Load and bind](#4-connect-the-host-application), then [paginate](#8-use-the-extension-in-a-typesetter) |
| Diagnose a failed call | [Find the failure](#9-find-the-failure) |

**Where this runs.** The examples are small Go clients of the public
API. The [TySE command](../../tyse/README.md#content-extensions) accepts
trusted formatters through `--starlark NAME=FILE` and currently ships no
Go extensions. The application must select the implementation. Adding
`data-tyse` to HTML or placing a `.star` file beside it won't activate
these examples on its own. See the [design](EXT-CALL-DESIGN.md) and
[implementation plan](EXT-CALL-PLAN.md) for the decisions and tests.

## 1. Choose a kind

Start with ordinary HTML and supported CSS. Give the author control over
wording, element order, emphasis, language and styling. A preprocessor
can generate that markup. Use an extension for a decision that needs
prepared content, measured geometry or control over which blocks may
break apart.

A **kind** determines when the engine calls you, what operations you
can use and what result it accepts. For an existing HTML block, the
[extension service](../extensions/README.md) offers two choices.

| Decision | Kind and language | When it runs | Result and page breaks |
| --- | --- | --- | --- |
| Should the heading sit beside the entries at this width? | **Formatter** in Go or Starlark | Each time the engine asks for widths or tries a layout | Width bounds for measurement, one complete box for composition. The whole arrangement moves together. |
| May the first paragraph break away from the heading? | **Producer** in Go | Once per occurrence in a successful document binding, before layout trials | An ordered sequence of prepared paragraphs. A *keep* protects a group against breaks. Other legal breaks remain available in a standalone sequence. |

A **signature** describes the content accepted by one formatter. Changing
from a pair of blocks to a heading and a list only changes the signature
and the policy that uses it. A new execution kind would need a new engine
contract. The current Starlark bridge implements the formatter contract.

The [native interfaces](../compose/hooks.go) give these decisions names.
`compose.ContentProducer` implements `Produce`. A formatter implements
`compose.ContainerFormatter` with `Compose` and can also implement
`compose.IntrinsicFormatter` with `Intrinsic`. The Starlark adapter
implements both formatter interfaces for you.

A **prepared block** (`compose.Content`) still has its source and styles
and can be laid out at different widths. A **box** (`compose.Box`) is
finished geometry at one width. A formatter asks the engine to lay out
each block, then packs the resulting boxes. The engine handles fonts,
shaping and line breaks. If you already have finished geometry, see
[fixed blocks](../compose/block.go). For callbacks outside an authored
document, see [native execution](EXECUTION.md). The exercises here all
arrange or group **authored** blocks.

## 2. Set up the exercise

Use Go 1.27.4 or newer. Start in the `tyse-api` module root and keep
the same shell for the commands below. The local `replace` directives
in [go.mod](../go.mod) expect sibling engine checkouts. For Starlark
you also need [tyse-starlark](../../tyse-starlark/go.mod) beside
`tyse-api`. Go uses the main module's replacements, so the script
commands use `go -C ../tyse-starlark`. No TySE binary or font files
are needed for the exercise.

First check the existing Go examples.

```sh
export GOWORK=off
go version
go test -mod=readonly -count=1 -v ./signature ./extensions \
    -run '^Example(Spec_Bind|Observations_Declare)$'
```

Look for `PASS` for both examples. To create an editable working copy
of **the exercise**, run the following command. It
copies the code blocks marked `// File` or `# File` into a new temporary
directory. Blocks with the same filename go together in reading order.
The command does all the copying. If you prefer to type the examples
yourself, follow the file labels and keep `index.star` beside `script_test.go`.

```sh
lab=$(mktemp -d "${TMPDIR:-/tmp}/tyse-index.XXXXXXXX")
awk -v dir="$lab" '
    /^(\/\/|#) File [a-z_]+\.(go|star)$/ { out = dir "/" $3; next }
    /^```/ { out = ""; next }
    out != "" { print > out }
' doc/EXT-CALL-HOWTO.md
echo "$lab"
```

Run the Go exercise now. The `_test.go` files form a small application
that Go compiles directly from the named files. You can edit them under
`$lab` and rerun the tests without changing a checkout.

```sh
go test -mod=readonly -count=1 -v "$lab/host_test.go" "$lab/lines_test.go" \
    "$lab/trials_test.go" "$lab/pages_test.go" "$lab/index_test.go" "$lab/notice_test.go"
```

Expect `TestGoIndex` and `TestNotice` to pass. For both languages together
run the following as well. Look for `TestScriptIndex`.

```sh
go -C ../tyse-starlark test -mod=readonly -count=1 -v "$lab"/*.go
```

### What the tests lay out

```html
<section><p>Trees</p><p>Oak</p></section>
<section><p>Herbs</p><p>Mint</p><p>Rosemary</p></section>
```

Our application treats each `section` as an index. The first participating
block is the heading. The rest are entries. The [test backend](#the-line-backend)
gives each ASCII letter 10 CSS pixels and each single-word paragraph a
height of 20 px. An **offer** is the width the engine asks us to use
on this attempt. We use **two equal columns** when the widest natural
width is positive and fits in half the offer. Otherwise we stack. Entries
always run down a single column. There is no gutter in this first policy.

```text
200 px offer                  100 px offer           80 px offer

Trees     Oak                 Trees Oak              Trees
                                                     Oak

Herbs     Mint                Herbs                  Herbs
          Rosemary            Mint                   Mint
                              Rosemary               Rosemary
```

“Trees” measures 50 px, so its section can use a row at 100 px.
“Rosemary” measures 80 px, so its section needs at least 160 px for a
row. Watch the second section gain one line between 160 and 159 px.

| Offer in px | Trees height | Herbs height | Document min and max widths |
| ---: | ---: | ---: | ---: |
| 200 | 20 | 40 | 160 |
| 160 | 20 | 40 | 160 |
| 159 | 20 | 60 | 100 |
| 100 | 20 | 60 | 100 |
| 80 | 40 | 60 | 80 |
| 200 again | 20 | 40 | 160 |

The tests check the positions, allocated widths and heights, then measure
the document at the same offer. At 200 px the box must fill 200 px even
though the widest row only needs 160 px. The final trial repeats the
first on the same live binding. [The test code](#the-shared-assertions)
is at the end so you can focus on the extension first.

## 3. Name the inputs

The application selects a **definition** for a source element, the
**host**. Each such use is an **occurrence**. Our two sections use one
definition called `index`. A **slot** is a zero-based position among
a host's participating direct blocks. A **role** names a contiguous
range of slots. **The author supplies blocks by position. The formatter
accesses them by name.**

| Occurrence | Role | Go range in the current request | Starlark view |
| --- | --- | --- | --- |
| Trees | `heading` | `r.Items[0]` | `r.args.heading` |
| Trees | `entries` | `r.Items[1:2]` | `r.args.entries` contains one handle |
| Herbs | `heading` | `r.Items[0]` | `r.args.heading` |
| Herbs | `entries` | `r.Items[1:3]` | `r.args.entries` contains two handles |

A signature never searches for a particular tag or class. Swapping the
heading and first entry preserves the count but changes their meanings.
If the heading must be an `h2`, enforce that in the application's
resolver. Put inline emphasis such as `<em>` **inside** a paragraph to
preserve it in the prepared block.

### Choose the cardinalities

| Go | Starlark | How many blocks | Named argument in Starlark |
| --- | --- | --- | --- |
| `signature.One("body")` | `blocks.one("body")` | Exactly one | One opaque content handle |
| `signature.Optional("note")` | `blocks.optional("note")` | Zero or one | `None` or one handle |
| `signature.OneOrMore("entries")` | `blocks.one_or_more("entries")` | The rest, at least one | A nonempty tuple, even for one entry |
| `signature.ZeroOrMore("extras")` | `blocks.zero_or_more("extras")` | The rest, possibly none | A tuple, possibly `()` |

1. Declare at least one role. Names are unique and match
   `[a-z][a-z0-9_]*`. Avoid Starlark keywords such as `for`. The bridge
   checks that each name works after `r.args.`.
2. Start with any number of required single roles. Only the **last**
   role may be optional or repeated. An optional heading followed by a
   variable list would leave the first paragraph ambiguous. Make the
   heading required or choose separate signatures for the two structures.
3. The service counts direct elements left in the main flow. Suppressed elements
   and elements routed elsewhere are excluded. An authored empty `<p></p>`
   **does** take a slot and needs layout. For a body and optional note,
   hiding the note with `display:none` leaves it absent. Emptying its
   text leaves it present. See the [note script](../../tyse-starlark/testdata/note.star).
4. Supply at least one participating block for every authored formatter
   host. A standalone `Spec.Bind(0)` can succeed for a sole `Optional`
   or `ZeroOrMore`, but the document service rejects an empty arrangement.

### Understand the two Bind calls

[`signature.New`](../signature/signature.go) validates and copies the
declarations once. To experiment without any HTML, follow the
[signature example](../signature/example_test.go). For Herbs the service
effectively does the following.

```go
spec, err := signature.New(signature.One("heading"), signature.OneOrMore("entries"))
if err != nil {
    return err
}
slots, err := spec.Bind(3)
if err != nil {
    return err
}
start, end, ok := slots.Range("entries") // 1, 3, true
fmt.Println(start, end, ok)
```

`spec.Bind(count)` uses only a **count**. The resulting `Slots` records
positions for one occurrence. `slots.Count()` is the total, and the end
of each range is exclusive. An absent optional has `start == end` and
`ok == true`. An unknown name has `ok == false`. With only a heading,
our signature returns `*signature.ArityError` for `entries` at slot 1.

`calls.Bind(ctx, p, s, backend)` uses a **prepared document**. It checks
that each position really contains the whole block recorded at that
position in the original document. Counting alone could miss anonymous
text between paragraphs, a swapped input or an input from another load.

The signature carries only content. A title remains a styled paragraph.
The engine supplies width and services on every request. Keep policy
constants in your code. A Go application may parse an attribute such
as `data-inset` into a factory field, as in the
[book client](../internal/integration/testdata/book/book.go). There is
no general system for passing HTML values or CSS properties as arguments.

## 4. Connect the host application

Both languages use the same path. The code below belongs to the
application. When you write a formatter, you supply the factory that
the application selects in step 2.

An **interior** tells the engine how to lay out the contents of a host
while keeping the host in the document. The **fitter** tries to place
that document in a given space. The **paginator** uses the fitter to
choose what goes into each frame on each page.

1. **Observe while loading.** This example selects main-flow `section`
   elements and reserves `aside` for the producer exercise. Append each
   `SourceRef` in visit order. Return `false` from `ResolveBox` so the
   loader keeps the ordinary block and its children. If you already
   have a resolver, forward the call to it. Set `seen.Document` from
   this exact load. Identical HTML loaded twice has two source IDs.
2. **Resolve before preparation.** `seen.Declare` calls the application's
   resolver for each host. Return an `extensions.Definition` with a
   nonblank name and exactly one of `Formatter` and `Producer`. The
   service checks main-flow membership, ancestry, ordering and nesting
   and binds each formatter's signature. Only `Signature` runs here.
3. **Prepare once.** Include `calls.Prefixes()...` even if today's
   definitions generate no text. The snapshot `p` describes the prepared
   document. The matching live session `s` owns access to the prepared
   resources. Our small `lines` backend prepares and fits paragraphs.
4. **Bind the batch.** The service extracts all the arguments before
   running any producer. It runs producers, substitutes permitted
   child sequences, checks all the host interiors and only then calls
   `NewFormatter` for each occurrence. A failed declaration or binding
   yields no partial batch.
5. **Install both results.** `b.Interiors` tells the document fitter
   which blocks have a new interior. `b.Containers()` dispatches calls
   to the right formatter during each fit or measurement. The executor
   is nil for a producer-only job. The host keeps its CSS edges and
   position in the main flow.
6. **Close after the last trial.** Go runs `t.Cleanup` functions in
   reverse order, so the bindings close before the session, even on a
   test failure. A real application must check cleanup before publishing.

```go
// File host_test.go
package index_test

import (
    "strings"
    "testing"

    "github.com/npillmayer/css-box-layout/layout"
    "github.com/npillmayer/pagelayout/content"
    "github.com/npillmayer/tyse-api/extensions"
)

func check(t *testing.T, err error) {
    t.Helper()
    if err != nil {
        t.Fatal(err)
    }
}

type document struct {
    prepared *content.PreparedSnapshot
    session  *content.PreparationSession
    bindings extensions.Bindings
    fitter   *content.Fitter
}

func load(t *testing.T, body string) (*content.Document, extensions.Observations) {
    t.Helper()
    var seen extensions.Observations
    doc, err := content.Load(strings.NewReader("<body>"+body+"</body>"), content.LoadOptions{
        SourceName: "index.html",
        ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
            if src.Classification == content.SourceResidual &&
                (src.Name == "section" || src.Name == "aside") {
                seen.Hosts = append(seen.Hosts, src.Source)
            }
            return layout.Box{}, false, nil
        },
    })
    check(t, err)
    seen.Document = doc.SourceID()
    return doc, seen
}

func openDocument(t *testing.T, body string,
    resolve func(content.SourceInfo) (extensions.Definition, error)) document {
    t.Helper()
    ctx := t.Context()
    doc, seen := load(t, body)
    calls, err := seen.Declare(ctx, doc, resolve)
    check(t, err)
    if calls.Empty() {
        t.Fatal("expected at least one host")
    }

    backend := lines{}
    p, s, err := content.PrepareWithPrefixes(doc, backend, calls.Prefixes()...)
    check(t, calls.PreparationError(err))
    t.Cleanup(func() { check(t, s.Close()) })
    b, err := calls.Bind(ctx, p, s, backend)
    check(t, err)
    t.Cleanup(func() { check(t, b.Close()) })

    f, err := content.NewFitterWithInteriors(p, s, doc.Residual().Root, b.Interiors...)
    check(t, err)
    return document{p, s, b, f}
}

func (d document) fit(t *testing.T, width float32) []content.SelectedBox {
    t.Helper()
    fits, err := content.Fit(t.Context(), d.prepared, d.session, d.fitter, content.FitRequest{
        Width: width, Complete: true, Containers: d.bindings.Containers(),
    }, lines{})
    check(t, d.bindings.TrialError(err))
    if len(fits) != 1 || !fits[0].Complete() {
        t.Fatal("expected one complete layout")
    }
    return fits[0].Fragment().SelectedRoot().Children()
}
```

The `Complete: true` request asks for a full layout without a height cut.
It lets us inspect one arrangement without choosing page templates.
It does **not** establish that the result will fit a finite frame. The
[page integration](#8-use-the-extension-in-a-typesetter) adds that step.
The test requires a host. An application with `calls.Empty()` can use
ordinary pagination with no interiors or executor.

### What the service can bind

Use a static normal-flow block below the main root. Ordinary block
wrappers above a host are fine. Inside the host, start with direct
paragraphs. A formatter can also accept supported subtrees of ordinary
authored blocks. A sequence producer takes paragraph blocks. Direct
visible text between blocks, mixed inline and block siblings, inline
atomic objects, visible list markers and nested arrangements can prevent
binding. A forced break inside an indivisible arrangement fails pagination
setup. See the native checks for [arrangements](../../pagelayout/content/arrangement.go)
and [sequences](../../pagelayout/content/interior.go).

Internally, the service makes one [container](../compose/hooks.go)
per formatter occurrence. It uses `container.BindInterior(host)` and
registers the callback with the same **capability**, an identity specific
to that container. This is how two occurrences called `index` can receive
different inputs and how a failure can point to the second one. You
don't need to extract the children or register an execution yourself.

## 5. Write the Go formatter

### 5.1 Declare the signature and build one formatter per host

The [`extensions.FormatterFactory` interface](../extensions/declarations.go)
has two methods. `Signature` returns the reusable specification.
`NewFormatter` receives the ranges already bound for this occurrence.
Keep the positions. Each invocation supplies its own `r.Items`.

Start `index_test.go` with the following code.

```go
// File index_test.go
package index_test

import (
    "testing"

    "github.com/npillmayer/css-box-layout/layout"
    "github.com/npillmayer/tyse-api/compose"
    "github.com/npillmayer/tyse-api/extensions"
    "github.com/npillmayer/tyse-api/signature"
)

type indexFactory struct{ spec signature.Spec }

func newIndex() (extensions.FormatterFactory, error) {
    spec, err := signature.New(signature.One("heading"), signature.OneOrMore("entries"))
    if err != nil {
        return nil, err
    }
    return indexFactory{spec}, nil
}

func (f indexFactory) Signature() signature.Spec { return f.spec }

func (f indexFactory) NewFormatter(slots signature.Slots) compose.ContainerFormatter {
    if !slots.Matches(f.spec) {
        return nil
    }
    heading, _, _ := slots.Range("heading")
    start, end, _ := slots.Range("entries")
    return index{heading, start, end}
}

type index struct{ heading, start, end int }
```

The factory checks `slots.Matches(f.spec)` so direct callers must supply
the same **ordered names and cardinalities**. Equal ranges alone could
hide a required role replaced by an optional one. After the match both
lookups are known to succeed. Here `end` is also `slots.Count()` because
`entries` consumes the rest. An incompatible mapping makes this Go
factory return nil, which the service rejects during binding.

### 5.2 Measure the content

**Minimum content width** is the width needed with available breaks.
**Maximum content width** is the natural width without soft wrapping.
These are requirements, in CSS pixels. A single unbreakable word has
equal bounds. A sentence commonly has two different bounds.

For a stack take the largest minimum and the largest maximum separately.
Two equal columns each have to be wide enough for their widest child,
so double both bounds when using a row. The row test uses the maximum
because our policy tries to avoid wrapping. We can make that decision
again in `Compose` because layout services include measurement.

Append this block to `index_test.go`.

```go
// File index_test.go
func (f index) plan(items []compose.Content, s compose.MeasurementServices,
    width float32) (layout.IntrinsicWidths, bool, error) {
    var w layout.IntrinsicWidths
    if len(items) != f.end {
        return w, false, compose.ErrInvalidContent
    }
    for _, item := range items {
        child, err := s.Intrinsic(item, compose.IntrinsicRequest{Width: width})
        if err != nil {
            return layout.IntrinsicWidths{}, false, err
        }
        w.MinContent = max(w.MinContent, child.MinContent)
        w.MaxContent = max(w.MaxContent, child.MaxContent)
    }
    row := w.MaxContent > 0 && w.MaxContent <= width/2
    if row {
        w.MinContent *= 2
        w.MaxContent *= 2
    }
    return w, row, nil
}

func (f index) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
    w, _, err := f.plan(r.Items, r.Services, r.Width)
    return w, err
}
```

`Intrinsic` gets a containing width, possibly zero. It can only measure.
Return finite widths with `0 <= MinContent <= MaxContent`. Go permits
a composition-only formatter, for example a `compose.FormatterFunc`.
If the caller asks that formatter to measure, the request fails with
`layout.ErrUnsupportedCapability`. Implement both methods when the
layout path needs both.

### 5.3 Compose at the offered width

`Compose` receives the host's resolved **content width** after CSS
edges. That width may differ from the one used for measurement. Either
callback can run first, repeatedly, or at different widths. Share the
calculation in `plan` and recompute it on each call.

Lay out the heading and each entry at the chosen width. Pack the
entries vertically. Put their column beside or below the heading.
If a native child has a different allocation, `at` puts the intact
child at the origin of a box the width of its track. This preserves
overflow for the fitter to inspect.

Finish `index_test.go` with the composition method and its test.

```go
// File index_test.go
func (f index) Compose(r compose.ComposeRequest) (compose.Box, error) {
    _, row, err := f.plan(r.Items, r.Services, r.ContentWidth)
    if err != nil {
        return compose.Box{}, err
    }
    track := r.ContentWidth
    if row {
        track /= 2
    }
    at := func(item compose.Content) (compose.Box, error) {
        child, err := r.Services.Layout(item, compose.LayoutRequest{Width: track})
        if err != nil {
            return compose.Box{}, err
        }
        info, _ := child.Info()
        if info.Width == track {
            return child, nil
        }
        return compose.Compose(compose.CompositionSpec{
            Width: track, Height: info.Height,
            Children: []compose.Placement{{Box: child}},
        })
    }

    heading, err := at(r.Items[f.heading])
    if err != nil {
        return compose.Box{}, err
    }
    var entries []compose.Box
    for _, item := range r.Items[f.start:f.end] {
        box, err := at(item)
        if err != nil {
            return compose.Box{}, err
        }
        entries = append(entries, box)
    }
    list, err := compose.VBox(entries...)
    if err != nil {
        return compose.Box{}, err
    }
    if row {
        return compose.HBox(heading, list)
    }
    return compose.VBox(heading, list)
}

func TestGoIndex(t *testing.T) {
    factory, err := newIndex()
    check(t, err)
    checkIndex(t, factory)
}
```

The test passes the factory to [`checkIndex`](#the-shared-assertions),
which supplies `extensions.Definition{Name: "index", Formatter: factory}`
in the resolver. Rerun just this implementation after editing.

```sh
go test -mod=readonly -count=1 -v "$lab/host_test.go" "$lab/lines_test.go" \
    "$lab/trials_test.go" "$lab/pages_test.go" "$lab/index_test.go"
```

**What must survive composition?** For each required item, include exactly
one intact box issued for that item by this trial's `Services.Layout`.
You may try several layouts and discard the ones you don't choose.
An empty paragraph still needs its own result. Omitting it, duplicating
an item or replacing it with a same-sized spacer fails validation.
The outer box must equal `r.ContentWidth` exactly. Use [`HBox` and
`VBox`](../compose/box.go) for simple packing, `HSpace` and `VSpace`
for spacers, or `compose.Compose` for explicit positions.

## 6. Write the Starlark formatter

### 6.1 Declare the roles and both callbacks

Use the same heading and entries contract in `index.star`. The bridge
supplies `blocks`, `compose` and length constructors. The required
exports are a nonempty `inputs` tuple and two functions, `intrinsic(r)`
and `compose_box(r)`. The helper `plan` belongs entirely to this script.

```python
# File index.star
inputs = (blocks.one("heading"), blocks.one_or_more("entries"))

def plan(r):
    bounds = [r.intrinsic(item) for item in r.items]
    lo = max([w.min_content for w in bounds])
    hi = max([w.max_content for w in bounds])
    if hi > px(0) and hi <= r.width / 2:
        return compose.widths(2 * lo, 2 * hi), True
    return compose.widths(lo, hi), False

def intrinsic(r):
    widths, _ = plan(r)
    return widths

def compose_box(r):
    _, row = plan(r)
    track = r.width / 2 if row else r.width
    heading = r.layout_at(r.args.heading, track)
    entries = [r.layout_at(item, track) for item in r.args.entries]
    column = compose.vbox(*entries)
    if row:
        return compose.hbox(heading, column)
    return compose.vbox(heading, column)
```

Read `r.items` as the ordered tuple. Use `r.args` for a read-only view
of **the same handles** by role. Here `r.args.heading == r.items[0]`
and `r.args.entries == r.items[1:]`. The script can pass a handle to
a service but cannot read its text or construct one. `*entries` unpacks
the list of finished boxes into positional arguments for `vbox`.

During `intrinsic` the containing width can be zero and `layout_at`
is unavailable. During `compose_box` the resolved content width is
positive. Return one box exactly that wide, including one intact
layout for each input. A misspelled role such as `r.args.entry` raises
an error. Only a declared, absent optional role gives you `None`.

| Need | Go | Starlark |
| --- | --- | --- |
| Measure in either callback | `r.Services.Intrinsic(item, request)` | `r.intrinsic(item)` at `r.width` |
| Report intrinsic bounds | `layout.IntrinsicWidths` | `compose.widths(lo, hi)` |
| Find the current offer | `r.Width` during measurement, `r.ContentWidth` during composition | `r.width` in both calls, with the corresponding meaning |
| Lay out during composition | `r.Services.Layout(item, request)` | `r.layout_at(item, width)` reserves the assigned positive width even if the child overflows |
| Pack complete boxes | `compose.HBox`, `compose.VBox` | `compose.hbox`, `compose.vbox` |

For just one repeated role write `inputs = (blocks.one_or_more("entries"),)`.
The trailing comma makes a tuple. For an optional role branch on
`r.args.note != None` before laying it out. You can try the
[entries](../../tyse-starlark/testdata/entries.star) and
[optional note](../../tyse-starlark/testdata/note.star) scripts without
writing another adapter.

### 6.2 Evaluate trusted source and supply the factory

The embedding Go application chooses the bytes. This test uses
`go:embed` so the script travels with the test. The filename passed to
`Eval` labels diagnostics. `Eval` does no file discovery and `load()`
is disabled.

```go
// File script_test.go
package index_test

import (
    _ "embed"
    "testing"

    tysestar "github.com/npillmayer/tyse-starlark"
)

//go:embed index.star
var source []byte

func TestScriptIndex(t *testing.T) {
    rt := tysestar.NewRuntime(tysestar.Config{MaxSteps: 100_000})
    mod, err := rt.Eval(t.Context(), "index.star", source)
    check(t, err)
    factory, err := mod.BlockFormatter()
    check(t, err)
    checkIndex(t, factory)
}
```

1. Set a **positive** `Config.MaxSteps` before `Eval`. The runtime
   default is unlimited and `BlockFormatter()` rejects a module evaluated
   that way. The example uses 100,000 interpreter steps per operation.
   The limit bounds interpreter work. It does not bound memory, compilation
   time or synchronous Go work. Use trusted code.
2. `Eval` freezes the module globals. `BlockFormatter()` checks `inputs`
   and checks that both exports are callable. Wrong function arguments
   or result types can still fail when called.
3. Reuse the returned `extensions.FormatterFactory` in the same resolver
   as the Go version. The service binds each occurrence separately.
   The bridge opens a fresh scope and interpreter thread per call, with the caller's
   context and a fresh step budget. A direct call using incompatible
   slots fails with `compose.ErrInvalidContent` in either callback before
   the script runs.

Run the script alone with the shared host and assertions.

```sh
go -C ../tyse-starlark test -mod=readonly -count=1 -v "$lab/host_test.go" \
    "$lab/lines_test.go" "$lab/trials_test.go" "$lab/pages_test.go" "$lab/script_test.go"
```

**Try a change.** In `index.star`, change `hi <= r.width / 2` to
`hi < r.width / 2` and rerun. At 160 px the second section will stack
and measure 60 px high where the test expects 40. Restore `<=` and
rerun. This checks an exact boundary that a wide and narrow sample
alone could miss.

### 6.3 Work with lengths and gutters

Use `px(8)`, `mm(3)`, `cm(1)`, `inch(1)` or `bp(12)` for a length.
`inch(1) == px(96)`. Add lengths to lengths, multiply or divide by a
number, and use attributes such as `r.width.px` to read a number.
`compose.hspace(gutter)` creates a spacer box. A bare length cannot
appear between boxes in `hbox`.

Ordinary script lengths use `float64`. Layout uses `float32` CSS pixels.
If the first column has natural width `left` and the gutter is 3 mm,
use the same rounded origin as `hbox` when planning the second column.

```python
gutter = mm(3)
advance = compose.extent(left, gutter, px(0))
right = compose.remaining(r.width, advance, px(0))
```

`extent` rounds outwards and `remaining` rounds inwards, clamping at zero.
Check that `right` is positive and fits the second block's minimum
before choosing the row. Use `advance` for the row's intrinsic bounds
as well. The [glossary script](../../tyse-starlark/testdata/glossary.star)
implements this policy with a further one-third limit on the first
column. Its [rounding test](../../tyse-starlark/glossary_test.go) catches
a 64.00001 px row offered only 64 px.

**Existing two-block scripts.** [`Module.TwoBlockFormatter()`](../../tyse-starlark/formatter.go)
returns `func(gap float32) compose.ContainerFormatter`. It takes two
ordered items, needs no `inputs` declaration and exposes `r.params.gap`
as a length. The named `BlockFormatter()` returns the service factory,
exposes `r.args` and has no `r.params`. For a new named formatter with
a constant gap, put the length in the script.

## 7. Write a Go producer

Now suppose the editor wants a generated “Note” heading before a rare
species. It must stay with the first paragraph. That is a rule about
legal breaks. We can decide it before any width is offered.

```html
<section>
  <p>Trees</p>
  <p>Oak</p>
  <aside><p>Rare</p></aside>
</section>
```

There are **two occurrences**. The `index` formatter sees three slots,
Trees, Oak and the whole aside. The `notice` producer sees one authored
input, Rare. Its generated prefix comes through a separate service.
The resulting entry contains Note and Rare in that order.

### 7.1 Group the original paragraphs

An authored producer receives `compose.ProduceRequest`. It uses
`r.Inputs` in source order. The service doesn't bind a formatter
signature for a producer. Validate any required count in your resolver
or callback. The lower-level `ProduceRequest.Parameters` map is separate
from named roles and the document service supplies nil.

Ask for the extra methods available during authored production with
a Go interface assertion. `Prefix` retrieves the already prepared
heading. `Keep` protects a group. `Sequence` joins groups and paragraphs
while preserving their keeps.

```go
// File notice_test.go
package index_test

import (
    "fmt"
    "testing"

    "github.com/npillmayer/pagelayout/content"
    "github.com/npillmayer/tyse-api/compose"
    "github.com/npillmayer/tyse-api/extensions"
)

func notice(r compose.ProduceRequest) (compose.Content, error) {
    s, ok := r.Services.(interface {
        Prefix() (compose.Content, error)
        Keep(...compose.Content) (compose.Content, error)
        Sequence(...compose.Content) (compose.Content, error)
    })
    if !ok || len(r.Inputs) == 0 {
        return compose.Content{}, fmt.Errorf("notice needs sequence services and a paragraph")
    }
    prefix, err := s.Prefix()
    if err != nil {
        return compose.Content{}, err
    }
    pair, err := s.Keep(prefix, r.Inputs[0])
    if err != nil {
        return compose.Content{}, err
    }
    parts := append([]compose.Content{pair}, r.Inputs[1:]...)
    return s.Sequence(parts...)
}
```

Return one group containing every issued input exactly once, in its
original order, even when there is just one paragraph. If you request a
prefix, it must come first and share a keep with at least the first
authored paragraph. Don't call `Prefix` without a declaration. Preparing
new text or invoking another producer inside this callback is unsupported.

For a chapter with an authored title, omit the prefix, require at least
two inputs and keep `r.Inputs[0]` with `r.Inputs[1]`. Start the remaining
slice at 2. See [`keepOpening`](../internal/integration/testdata/book/book.go)
for a three-paragraph example.

### 7.2 Declare the prefix and allow a direct child

Append the test to `notice_test.go`. `openDocument` already observes
`section` and `aside`. The resolver now makes a different choice for
each. `src.TextStyle` gives the generated paragraph the host's resolved
text style. `Origin.Name` identifies the generated content. If the
wording came from an HTML attribute, set `PrefixAttribute` to its name
for preparation diagnostics.

```go
// File notice_test.go
func TestNotice(t *testing.T) {
    factory, err := newIndex()
    check(t, err)
    const html = `<section><p>Trees</p><p>Oak</p><aside><p>Rare</p></aside></section>`
    calls := 0
    d := openDocument(t, html, func(src content.SourceInfo) (extensions.Definition, error) {
        if src.Name == "section" {
            return extensions.Definition{Name: "index", Formatter: factory, DirectChild: "notice"}, nil
        }
        heading := content.TextRequest{
            Text: "Note", Style: src.TextStyle, Origin: content.GeneratedOrigin{Name: "notice.title"},
        }
        return extensions.Definition{
            Name: "notice", Prefix: &heading,
            Producer: compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
                calls++
                return notice(r)
            }),
        }, nil
    })
    for _, trial := range []struct{ width, height float32 }{{160, 60}, {80, 80}} {
        panel := d.fit(t, trial.width)[0].Interior()
        info, ok := panel.Info()
        parts := panel.Children()
        if !ok || info.Height != trial.height || len(parts) != 2 || len(parts[1].Box.Children()) != 2 {
            t.Fatalf("unexpected index at %g, got %+v", trial.width, info)
        }
    }
    if calls != 1 || len(d.bindings.Interiors) != 1 {
        t.Fatalf("got %d producer calls and %d document interiors", calls, len(d.bindings.Interiors))
    }
}
```

Run the producer exercise.

```sh
go test -mod=readonly -count=1 -v -run '^TestNotice$' "$lab/host_test.go" \
    "$lab/lines_test.go" "$lab/trials_test.go" "$lab/pages_test.go" \
    "$lab/index_test.go" "$lab/notice_test.go"
```

The service runs `notice` once and puts its checked sequence back
in the aside's original position. Oak and the aside remain **two**
entries. At 160 px the three lines Oak, Note and Rare determine the
60 px height. At 80 px Trees needs another line, for 80 px in total.
There is just one document interior, owned by the section.

### 7.3 Decide who owns the break

- **Standalone producer.** Select the aside by itself and return the
  same producer definition. The service uses `ProduceInterior`. The
  heading and first paragraph stay together, and later paragraphs
  can continue in another frame.
- **Producer inside a formatter.** Observe both hosts. Set the parent's
  `DirectChild` to the allowed producer's name and resolve that child
  as a producer. The service uses `ProduceSequenceChild`. The complete
  arrangement remains indivisible, even where the standalone sequence
  could break. Either Go or Starlark can format the parent.
- **Other nesting.** Leaving `DirectChild` empty forbids nested calls.
  A wrapper between the two hosts, a nested formatter, or a producer
  containing another extension is invalid. The declaration checks this
  before preparation. Ordinary unmarked paragraphs need no permission.

The [authored roles test](../../tyse-starlark/authored_test.go) uses a
Starlark parent and checks the actual generated text. The
[standalone page example](../internal/integration/admonition_delivery_test.go)
shows the heading staying with its paragraph across frames.

## 8. Use the extension in a typesetter

### Choose the definitions for a job

In an independent Go application, move the formatter or producer out
of the test file into your own package. Keep the tests with the package.
Pass a Go factory or an evaluated module's factory to the resolver.
For several policies, map your own marker values to the factories you
allow. The [mixed document](../../tyse-starlark/mixed_test.go) selects
three scripts and a native Go formatter in a single preparation. The
[book client](../internal/integration/testdata/book/book.go) shows how
to use only public packages from a separate module.

For a complete Go example, [run the three showcases](../internal/integration/README.md#run-the-go-showcases).
The [resolver](../internal/integration/showcase_declarations_test.go) reads
each host's gap into a copy of the appropriate factory. Both signatures
have two required roles, so after `slots.Matches` the callbacks can read
positions 0 and 1 directly. Only `columns(left, right)` allows an
`admonition` in either slot. `labelled(label, description)` takes ordinary
blocks. The [document client](../internal/integration/showcase_document_test.go)
uses the same `Declare`, `Prefixes` and `Bind` calls for all three.

For work **inside TySE**, distinguish its private
[definition list](../../tyse/internal/extensions/definitions.go) from
the public [`extensions.Definition`](../extensions/declarations.go).
A private definition supplies a Go function that reads `SourceInfo`
and returns a factory or a producer with an optional prefix, plus an
attribute name and error. The [marker adapter](../../tyse/internal/extensions/markers.go)
turns the selected result into a public definition.

1. For a test job, follow the private
   [`steps` formatter and `stamp` producer](../../tyse/internal/testcontent/probe.go)
   and the [test definition list](../../tyse/internal/extensions/definitions_test.go).
   Use a unique exact name, select it for the job and select any allowed
   child producer independently.
2. With a nonempty selection TySE observes `data-tyse` markers, such as
   `<section data-tyse="index">`. An unknown or disabled name fails.
   An empty selection skips observation. Marker names and attributes
   are application policy. The public API has no built-in marker.
3. TySE maintainers choose what goes into `compiledDefinitions()`.
   A test definition stays in the test job. The Starlark example uses
   a separate embedding application throughout.

### From the fitter to pages

A paginating application plans the loaded document with `pagelayout.Plan`
and loads a page template catalog. TySE plans before `seen.Declare`.
Use the same document for planning, declaration and preparation.
With a real typography backend,
`content.PrepareWithPrefixes` takes the configured preparer and
`cfg.Fitter` is `prep.FittingAdapter()` from
[`pagelayout/preparation/typography`](../../pagelayout/preparation/typography).
In the exercise `lines` implements both interfaces.

Here is a whole-document version of the binding step. Supply a config
with `Plan`, `Catalog` and `Fitter` set. The helper owns preparation,
binding and selection and returns frozen sequences only after cleanup.
It chooses to stop on an incomplete run. See
[TySE's renderer](../../tyse/internal/typeset/pagination.go) for the
application code.

```go
// File pages_test.go
package index_test

import (
    "context"
    "errors"
    "fmt"
    "strings"
    "testing"

    "github.com/npillmayer/pagelayout"
    "github.com/npillmayer/pagelayout/content"
    "github.com/npillmayer/pagelayout/template"
    "github.com/npillmayer/tyse-api/extensions"
)

func selectPages(ctx context.Context, cfg pagelayout.PaginationConfig,
    calls extensions.Declarations, prep content.Preparer) (spans []*pagelayout.Sequence, err error) {
    doc := cfg.Plan.Document()
    cfg.Prepared, cfg.Session, err = content.PrepareWithPrefixes(doc, prep, calls.Prefixes()...)
    if err != nil {
        return nil, calls.PreparationError(err)
    }
    var b extensions.Bindings
    defer func() {
        err = errors.Join(err, b.Close())
        err = errors.Join(err, cfg.Session.Close())
        if err != nil {
            spans = nil
        }
    }()
    b, err = calls.Bind(ctx, cfg.Prepared, cfg.Session, cfg.Fitter)
    if err != nil {
        return nil, err
    }
    cfg.Interiors, cfg.Containers = b.Interiors, b.Containers()
    run, err := pagelayout.NewPagination(cfg)
    if err != nil {
        return nil, calls.SetupError(doc, err)
    }
    result, err := run.Paginate(ctx, run.InitialState())
    if err != nil {
        return nil, b.TrialError(err)
    }
    if !result.Complete() {
        return nil, fmt.Errorf("incomplete span %d, outcome %v",
            result.State().Info().Span, result.LastSearch().Outcome())
    }
    for _, span := range result.Spans() {
        spans = append(spans, span.Selected())
    }
    return spans, nil
}
```

`Paginate` selects pages a span at a time. A span is a stretch of the
document separated from the next by a forced break. A failed page
attempt has no candidate. A later failed span can still leave earlier
selected spans in `result.Spans()`. To support retries, inspect
`result.State()` **before closing** the live bindings and session.
The [later-span test](../../tyse-starlark/authored_test.go) retries
page 2 with a wider template without repeating page 1.

Pagination itself delivers nothing. For whole-document output, wait
for no error, `result.Complete()` and successful closure of both
resources. Then call `span.Shipout(ctx, consume)` on each returned
sequence in order and check its error. Keep borrowed fonts and other
painting resources available through [delivery](../../pagelayout/README.md#paginate-and-deliver-a-document).

### Fit the index onto two pages

Append this check to `pages_test.go`. At 100 px the two sections need
20 and 60 px. The frame is 65 px high. The first page has room for
part of Herbs, but the formatter makes it indivisible. Expect two
pages, with all of Herbs moving to the second. Inspect each page
after `selectPages` closes the live resources.

```go
// File pages_test.go
func checkPages(t *testing.T, factory extensions.FormatterFactory) {
    ctx := t.Context()
    doc, seen := load(t, sample)
    plan, err := pagelayout.Plan(doc)
    check(t, err)
    calls, err := seen.Declare(ctx, doc, func(content.SourceInfo) (extensions.Definition, error) {
        return extensions.Definition{Name: "index", Formatter: factory}, nil
    })
    check(t, err)
    const frames = `<style>
        .page {width:200px; height:80px}
        .frame {position:fixed; flow-from:main; left:0; top:0; width:100px; height:65px}
    </style><body><template id="index" data-type="page">
        <div class="page"><div class="frame"></div></div>
    </template></body>`
    catalog, err := template.Load(strings.NewReader(frames), template.LoadOptions{})
    check(t, err)
    cfg := pagelayout.PaginationConfig{Plan: plan, Catalog: catalog, Fitter: lines{}}
    spans, err := selectPages(ctx, cfg, calls, lines{})
    check(t, err)
    var heights []float32
    for _, span := range spans {
        _, err := span.Shipout(ctx, func(page *pagelayout.Page) error {
            frame := page.Frames()[0]
            sections := frame.Fragments()[0].SelectedRoot().Children()
            if len(sections) != 1 {
                return fmt.Errorf("page %d has %d sections", page.Number(), len(sections))
            }
            info, _ := sections[0].Interior().Info()
            heights = append(heights, info.Height)
            return nil
        })
        check(t, err)
    }
    if len(heights) != 2 || heights[0] != 20 || heights[1] != 60 {
        t.Fatalf("delivered section heights %v, want [20 60]", heights)
    }
}
```

The [combined command](#2-set-up-the-exercise) runs this check twice.
Look for `TestGoIndex/pages` and `TestScriptIndex/pages`.

## 9. Find the failure

Start with the operation and source location. `*extensions.CallError`
carries `Op`, `Name`, `Source`, `Attribute`, `Slot` and the underlying
error. Slot numbering starts at zero. A slot of -1 means no particular
input was identified. Inspect wrapped errors using `errors.As` and
`errors.Is`. The formatted message alone may omit useful information.

```go
var at *extensions.CallError
if errors.As(err, &at) {
    fmt.Printf("%s %s in %s at %s, attribute %q, slot %d\n",
        at.Op, at.Name, at.Source.Name, at.Source.Path, at.Attribute, at.Slot)
}
var arity *signature.ArityError
if errors.As(err, &arity) && arity.Role != "" {
    fmt.Printf("missing %s at slot %d\n", arity.Role, arity.Slot)
}
```

For an unknown marker the resolver can return a definition containing
`Name` and `Attribute` alongside the lookup error. For a known definition
with a bad attribute, return `&extensions.AttributeError{Attribute: key,
Err: cause}` alongside the definition. This lets the service report a
nesting error first. The [error helpers](../extensions/errors.go) map
later errors to the correct occurrence and preserve the original cause.

For a trial failure, use `errors.As(b.TrialError(err), &at)`. Suppose
native layout fails for Rosemary in the Herbs section. Rosemary is
`r.args.entries[1]`. Its position in the whole section is `Slot == 2`
because the heading occupies slot 0. If the script passes a zero width
to `layout_at`, the bridge rejects it before looking up the child.
In that case `Slot` stays at -1.

| Where it failed | What to check first |
| --- | --- |
| `signature.New`, `Eval` or `BlockFormatter` | Check spelling, duplicate names, final cardinality, tuple commas, step budget and callable exports. Missing exports match `tysestar.ErrLookup`. |
| `declare` | Check the selected name, document identity, source order, permitted nesting and participating element count. A surplus `ArityError` has an empty role and the first extra slot. |
| `prepare` | Use `calls.PreparationError(err)`. Check the prefix text, origin, style and font mapping. |
| `extract` | Check for direct text, an inline child or different prefix requests. The whole batch must pass extraction before the first producer runs. |
| `produce` or `bind` | Verify the group's order and keep, supported child shapes and a non-nil callback from every factory. A failed bind returns no usable bindings. |
| `validate` | Pass setup errors through `calls.SetupError(doc, err)`. Move forced breaks outside the indivisible host or change the grouping. |
| Measurement or composition | Use `b.TrialError(err)`. Check width, allowed services, exact item coverage and the script traceback. Use `errors.As` with `*starlark.EvalError` from `go.starlark.net/starlark` to read `Backtrace()`. |
| No complete document | Inspect `result.LastSearch().Outcome()`. A valid box can be too tall or have overflowing descendants. Try another frame or a breakable sequence. |

For a script, `errors.Is(err, tysestar.ErrStepLimit)` identifies an
exhausted interpreter budget. A zero width passed to `layout_at` matches
`compose.ErrInvalidRequest`. Returning a box of the wrong width matches
`compose.ErrInvalidExtensionOutput`. The [failure tests](../../tyse-starlark/authored_test.go)
show how to recover both the Go cause and the script traceback.

### Try two failures yourself

In `trials_test.go`, change only the second section and rerun either
formatter. Restore the original input between attempts.

1. Use `<section><p>Herbs</p></section>`. Expect `declare` at
   `section[2]`, missing `entries` at slot 1. No preparation is needed.
2. Use `<section><p>Herbs</p>Mint<p>Rosemary</p></section>`. There are
   two direct elements, enough to bind the signature. The direct text
   produces an anonymous item. Expect `extract` at slot 1. Put Mint
   back inside its own paragraph to fix it.

### Keep the right state across retries

| Lifetime | Keep | Release or recompute |
| --- | --- | --- |
| Definition | Immutable signature, constants, frozen script and factory | Keep document and trial state out of shared definitions. |
| Occurrence | The checked ranges and that host's formatter | Use the current request's items. A different host gets its own ranges. |
| Invocation | Width, handles and services while the call is active | Use them synchronously. A saved method or Starlark handle expires on return, including failure. |
| Document | The matching snapshot, session, bindings and retry state | Serialize trials and closure. Close bindings first, session second. |
| Output | Frozen selected sequences and borrowed paint resources | Keep rendering resources valid through shipout. |

Inside a callback use only the request's services and exact inputs.
An authored formatter cannot dispatch another formatter or lay out a
grandchild separately. The service already handled any child producer.
The parent fitter already holds the session. Opening a second service
over it can cause `content.ErrSessionBusy`. A saved native service can
report `compose.ErrExpiredInvocation`. In long Go loops call
`r.Services.Check()` and propagate errors. Native work limits and
cancellation still apply alongside interpreter limits. A failed service
call aborts that invocation even if the callback ignores the error.

Retrying a trial on a live binding reuses its prepared inputs and
producers' results. A fresh `calls.Bind` starts production again,
including producers that succeeded before a later failure. Avoid
external effects in callbacks. The engine cannot undo them. See
[execution and rollback](EXECUTION.md#work-cancellation-and-rollback).

## 10. Check a new extension before handing it over

- Bind the smallest valid input, a longer occurrence and a malformed
  later occurrence. Include suppressed children, empty paragraphs and
  any optional or repeated roles. Check the source and slot on failure.
- Compose before measuring. Try a wide offer, both sides of each
  cutoff, equality and a return to the original width. Assert child
  positions, content order, exact width and the absence of partial
  output. Include real styled text, fractional spacers and overflow.
- For producers, check the keep at a real page boundary and the number
  of calls across retries. For formatters, check an insufficient
  frame and a wider retry. Check failures after an earlier page was
  selected and verify that the application withholds delivery.

Run the service, signature and script declaration checks without fonts.

```sh
go test -mod=readonly -count=1 ./signature ./extensions
go -C ../tyse-starlark test -mod=readonly -count=1 -v . \
    -run '^TestBlockFormatter(Declarations|Exports|Budget|Roles|ForeignMapping)$|^ExampleModule_BlockFormatter$'
```

With the [Gentium Plus fixtures](../internal/integration/README.md#font-fixtures),
run the independent client and the styled page tests. Check for `PASS`
on each intended test. A missing fixture can result in `SKIP`.

```sh
go test -mod=readonly -count=1 -v ./internal/integration \
    -run '^Test(IndependentClient|ProductionDependencies)$'
go -C ../tyse-starlark test -mod=readonly -count=1 -v . \
    -run '^Test(BlockFormatter|Authored|Glossary)'
```

The [glossary tests](../../tyse-starlark/glossary_test.go) compare
glyph positions as well as geometry against native layout. The
[book client](../internal/integration/README.md#run-the-independent-go-client)
exercises a real Go formatter and producer with public imports. For
broader verification see the [test commands](EXT-CALL-PLAN.md#verification).

## Exercise support code

### The shared assertions

Both language tests supply a factory to this function. The same
resolver, document, set of trials and expected positions exercise
each implementation. The formatter is free to change internally
as long as it preserves this example's two top-level parts, the
heading and the entries column.

```go
// File trials_test.go
package index_test

import (
    "testing"

    "github.com/npillmayer/pagelayout/content"
    "github.com/npillmayer/tyse-api/extensions"
)

const sample = `<section><p>Trees</p><p>Oak</p></section>
<section><p>Herbs</p><p>Mint</p><p>Rosemary</p></section>`

func checkIndex(t *testing.T, factory extensions.FormatterFactory) {
    t.Helper()
    d := openDocument(t, sample, func(content.SourceInfo) (extensions.Definition, error) {
        return extensions.Definition{Name: "index", Formatter: factory}, nil
    })
    for _, want := range []struct {
        width, trees, herbs, intrinsic float32
    }{
        {200, 20, 40, 160},
        {160, 20, 40, 160},
        {159, 20, 60, 100},
        {100, 20, 60, 100},
        {80, 40, 60, 80},
        {200, 20, 40, 160},
    } {
        sections := d.fit(t, want.width)
        if len(sections) != 2 {
            t.Fatalf("got %d sections", len(sections))
        }
        for i, height := range []float32{want.trees, want.herbs} {
            panel := sections[i].Interior()
            info, ok := panel.Info()
            if !ok || info.Width != want.width || info.Height != height {
                t.Fatalf("section %d got %+v, want %g x %g", i+1, info, want.width, height)
            }
            x, y := want.width/2, float32(0)
            if height == float32(i+2)*20 { // Heading occupies its own line.
                x, y = 0, 20
            }
            parts := panel.Children()
            if len(parts) != 2 || parts[1].X != x || parts[1].Y != y {
                t.Fatalf("section %d expected entries at (%g,%g)", i+1, x, y)
            }
        }
        w, err := d.fitter.MeasureIntrinsic(t.Context(), d.prepared, d.session,
            content.IntrinsicRequest{Width: want.width, Containers: d.bindings.Containers()}, lines{})
        check(t, d.bindings.TrialError(err))
        if w.MinContent != want.intrinsic || w.MaxContent != want.intrinsic {
            t.Fatalf("at %g got %+v, want both bounds %g", want.width, w, want.intrinsic)
        }
        t.Logf("width %g, heights %g and %g, bounds %g..%g",
            want.width, want.trees, want.herbs, w.MinContent, w.MaxContent)
    }
    t.Run("pages", func(t *testing.T) { checkPages(t, factory) })
}
```

### The line backend

This small backend is only for the exercise's single-word ASCII
paragraphs and complete layout requests. Each paragraph takes one
20 px line and every byte contributes 10 px. There is no shaping,
wrapping or painting here. Production applications supply the
[typography backend](../../pagelayout/README.md#prepare-the-inputs).
The bridge's [executable example](../../tyse-starlark/example_blocks_test.go)
uses the same simple technique.

```go
// File lines_test.go
package index_test

import (
    "context"

    "github.com/npillmayer/css-box-layout/layout"
    "github.com/npillmayer/pagelayout/content"
)

type lines struct{}
type word string

func (*word) Release() error            { return nil }
func (w word) Clone() layout.FitPayload { return w }
func (w word) LineCount() uint64        { return 1 }
func (w word) width() float32           { return 10 * float32(len(w)) }

func (lines) Preflight([]content.GroupInput) error { return nil }

func (lines) PrepareGroup(g content.GroupInput) (content.GroupPreparation, error) {
    w := word(g.Text)
    return content.GroupPreparation{Group: g.Group, Owner: g.Owner, Handle: &w}, nil
}

func (lines) MeasureGroup(_ context.Context, h content.GroupHandle,
    _ content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
    width := h.(*word).width()
    return layout.IntrinsicWidths{MinContent: width, MaxContent: width}, nil
}

func (lines) FitGroup(_ context.Context, h content.GroupHandle, _ content.GroupFitRequest,
    yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
    w := *h.(*word)
    if !yield(layout.ParagraphAlternative{
        End: layout.ParagraphPosition{Offset: uint64(len(w))}, Complete: true,
        Extent: layout.InlineExtent{W: w.width(), H: 20}, Output: w,
    }) {
        return layout.FitStopped, nil
    }
    return layout.FitExhausted, nil
}
```
