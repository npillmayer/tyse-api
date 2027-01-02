# Named lengths for extension calls

**Design proposal.** Extend the [content call model](EXT-CALL-DESIGN.md)
with one additional kind of input for block formatters. A definition can declare
**named, nonnegative absolute lengths**. Each occurrence supplies its own
values, which stay fixed across measurements, composition and retries.
The interfaces and spellings below are proposed. CSS integration remains
open.

## When does a formatter need a length?

Consider a label and its description. A formatter measures both blocks
and decides whether the description fits beside the label. The distance
between them matters twice. It reduces the width available to the
description and determines where the description starts. A formatter
that stacks the blocks may use the same distance vertically.

The [Go showcase](../internal/integration/labelled_example_test.go)
already demonstrates the effect with two otherwise identical entries.

| Width offered | Gap of 12 px | Gap of 20 px |
| --- | --- | --- |
| 330 px | Side by side | Stacked |
| 360 px | Side by side | Side by side |
| 330 px again | Side by side | Stacked |

The [integer `data-gap` reader](../internal/integration/showcase_declarations_test.go)
and both formatters that use it remain private to the tests.

- If every entry uses the same distance, keep a constant in the
  formatter, as the [Starlark glossary](../../tyse-starlark/testdata/glossary.star)
  does with `mm(3)`.
- If an author supplies a label, heading or explanation, keep it in HTML.
  A shortcode can generate the structure. A content slot preserves styling
  and carries the whole prepared block through layout.
- If the formatter needs a different distance for each entry, give it a
  length. A third “spacer” child would change the arity, require placement
  as content and give the formatter no direct measurement of the requested
  distance before choosing an arrangement.

The proposed contract stops here. It adds no general scalar vocabulary,
string arguments, script expressions in HTML or new producer inputs.

## One definition, two occurrences

In the proposed Starlark interface, the formatter declares two blocks
and a gap that defaults to 12 px.

```python
inputs = (blocks.one("label"), blocks.one("description"))
length_params = (params.length("gap", default=px(12)),)
```

Assume the job has already selected this formatter as `entry`. Hugo or an
HTML author could supply these two calls.

```html
<div data-tyse="entry">
  <p><strong>Requires</strong></p>
  <p>A supported operating system.</p>
</div>
<div data-tyse="entry" data-tyse-len-gap="20px">
  <p><strong>Requires</strong></p>
  <p>A supported operating system.</p>
</div>
```

| Callback expression | First occurrence | Second occurrence |
| --- | --- | --- |
| `r.args.label` | `r.items[0]` | `r.items[0]` |
| `r.args.description` | `r.items[1]` | `r.items[1]` |
| `r.params.gap` | `px(12)` from the default | `px(20)` from the host |

Both `intrinsic(r)` and `compose_box(r)` see these bindings. For example,
a shared planning function could calculate the start and available width
of the second column as follows.

```python
def columns(r):
    left = r.intrinsic(r.args.label).max_content
    advance = compose.extent(left, r.params.gap, px(0))
    right = compose.remaining(r.width, advance, px(0))
    return left, right
```

The formatter still checks that both blocks fit and uses the same gap
in `compose.hspace` when constructing a row. It can choose a different
policy for a stack. These snippets illustrate the interface. The table
of measured outcomes above uses the Go fixture's text, fonts and policy.

## Declaration rules

The two declarations answer independent questions.

| Declaration | What the definition specifies | What the host supplies |
| --- | --- | --- |
| `inputs` | Ordered content roles and cardinalities | Participating direct blocks in source order |
| `length_params` | Unique names, each required or defaulted | At most one distance per name, in any order |

The [content signature](../signature/signature.go) keeps its existing
rules. Lengths consume zero slots. They cannot satisfy a missing content
role or make a childless authored arrangement valid. Optional and repeated
roles, `Slots.Count`, `Slots.Range` and `Slots.Matches` stay unchanged.

The optional `length_params` export is a frozen tuple of declarations.
Omission and `()` both mean no length parameters. Reserving this export
means a script already using `length_params` for an unrelated global
would have to rename it.

- `params.length("indent")` requires an explicit value on every call.
- `params.length("gap", default=mm(3))` supplies a fallback for an absent
  argument. The default must evaluate to a valid Starlark `Length`.
  Reject bare numbers, strings, `None` and out-of-range values even if
  every occurrence supplies an override.
- Use the role spelling `[a-z][a-z0-9_]*`. Reject duplicate length names.
  The bridge also rejects Starlark keywords. Role and parameter names are
  independent because `r.args` and `r.params` qualify every lookup.
- There are no positional, repeated or nullable lengths. Every successful
  call has exactly one value for each declaration.

Check the declarations together with the callback exports when selecting
the definition, even for an unused script. A malformed declaration is a
definition error. It needs no document, source element or layout trial.

## Binding an occurrence

### TySE's HTML convention

For a declared name `n`, use the unqualified attribute `data-tyse-len-<n>`
on the element carrying `data-tyse`. Preserve underscores in the name.
Use the parser's decoded value and normalized HTML attribute name. Read
only that element. Ancestors, child blocks and neighbouring occurrences
supply no defaults.

The dedicated prefix separates formatter inputs from publication metadata
such as `data-tyse-source` and `data-tyse-role`. A general `data-tyse-<name>`
convention would overlap those names. Neither `data-gap` nor `data-tyse-gap`
is an alias. Unrelated attributes keep their existing meaning.

An empty extension selection leaves the markup inert in TySE. A length
attribute alone never selects a host or enables code. For a participating
marker, resolve and check the enabled definition first. Reserve the entire
`data-tyse-len-` prefix on that host. Reject undeclared names, including
on a definition accepting no lengths. This catches misspellings even when
a default would otherwise mask the mistake. Designs sharing marked HTML
must agree on the supplied names.

### From supplied arguments to bound values

1. TySE collects the prefixed attributes in source order. Validate each
   suffix and parse each value using the literal grammar below. Preserve
   name, order and presence. An empty value is an error. A lookup returning
   the empty string for both absence and presence would lose this distinction.
2. The shared binder checks the ordered arguments against the declaration.
   Report the first unknown or repeated name in supplied order. Never let a
   map overwrite a duplicate that survived HTML parsing.
3. Visit the declarations in order. Keep explicit values, including zero.
   Fill omissions from defaults and report the first missing required name.
   The result is a complete, immutable set of named lengths.
4. Capture that set in the formatter factory for this occurrence.
   [Declaration](../extensions/declarations.go) can now bind the ordinary
   content signature to the actual child count. Later,
   [binding](../extensions/binding.go) constructs the formatter with its
   checked slots after preparation and production.

For example, with the default above, an absent attribute gives `12px`,
`"0"` disables the gap and `""` fails. A value larger than the current
width can be a valid distance. Deciding whether to stack, defer or report
a layout failure belongs to the formatter at the actual offer.

### Failures and diagnostics

Use TySE's [resolver](../../tyse/internal/extensions/markers.go) and the
existing [attribute error path](../extensions/errors.go). The shared
binder identifies the offending parameter by name. TySE supplies the
full attribute spelling, including the expected spelling for an omitted
required value. Preserve the underlying cause.

For a known marker, report an occurrence error as `extensions.CallError`
with `Op = "declare"`, the definition name, host source, attribute and
`Slot = -1`. Preserve the service's precedence within a host. Lookup
errors come first, then invalid nesting, then attribute errors, then
content arity. No partial batch escapes, and no preparation, producer or
formatter callback runs for a failed declaration batch.

A script reading an undeclared `r.params` field fails at callback time.
A failure involving a particular prepared child retains the existing
slot diagnostic. Lengths never receive synthetic slot numbers.

## Literal grammar and unit conversion

The HTML input is a small, closed notation for an absolute distance.
After trimming outer ASCII whitespace, the entire value must match
`literal`.

```text
literal = "0" | decimal unit
decimal = digits [ "." digits ]
digits  = one or more ASCII digits
unit    = "px" | "mm" | "cm" | "pt" | "in"
```

Examples include `0`, `0px`, `12px`, `2.5mm`, `1cm`, `6pt` and `0.5in`.
Require lowercase units and a leading digit. Reject signs, bare nonzero
numbers, internal whitespace, exponents, percentages, relative units
and functions. In particular, `12`, `-0px`, `.5in`, `3 mm`, `1em` and
`calc(1in / 2)` are invalid. The unitless exception is exactly `0`.

Use CSS pixels as the common unit. The Starlark spelling for a point is
`bp`, with 72 points per inch.

| Literal unit | CSS pixels per unit | Equivalent Starlark constructor |
| --- | ---: | --- |
| `px` | 1 | `px(x)` |
| `mm` | 480 / 127 | `mm(x)` |
| `cm` | 4800 / 127 | `cm(x)` |
| `pt` | 4 / 3 | `bp(x)` |
| `in` | 96 | `inch(x)` |

**Keep the bound value in binary64 CSS pixels.** This matches the
[existing Starlark length](../../tyse-starlark/internal/dimen/length.go)
and gives an authored `3mm` the same value as a default of `mm(3)`.

1. Round the decimal magnitude and the exact scale factor independently
   to binary64, multiply once and round the product to binary64. Use
   nearest, ties to even. A typed default or Go value already expressed
   in CSS pixels skips this conversion. Use the same factors for native
   and script constructors.
2. Require finite values in `[0, MaxFloat32]`. Reject a positive literal
   that underflows during parsing and a positive distance that would round
   to zero in binary32. Canonicalize signed numeric zero to positive zero.
   Apply the same range checks to defaults and supplied values. Signed
   Starlark lengths remain available for intermediate arithmetic.
3. Keep the binary64 value through binding and callback lookup. Narrow to
   binary32 once where a native layout operation consumes a length. Use
   the existing [geometry helpers](../../tyse-starlark/internal/formatter/geometry.go)
   for outward rounding of extents and inward rounding of remaining
   widths. Reuse the rounded advance when calculating the remaining width.

Do not round through a document unit, an integer pixel count or a printed
decimal on the way to layout. For example, `3mm` reaches native geometry
as approximately `11.33858299` px. An intermediate quantization can move
the fit boundary by one representable step. Test equality of the bound
value for the same magnitude and unit across entry paths. Different
arithmetic expressions need only obey the existing geometry rules.

## Go boundary and lifetimes

Keep [`extensions.FormatterFactory`](../extensions/declarations.go)
unchanged. The proposed bridge interface separates the reusable definition
from the factory that already has all its length arguments.

```go
// A checked definition can serve many occurrences.
type BlockFormatterPlan interface {
    Signature() signature.Spec
    Lengths() length.Spec
    BindLengths(...length.Argument) (extensions.FormatterFactory, error)
}
```

A small `tyse-api/length` package would provide a validated pixel value,
the absolute literal reader, typed named arguments, an immutable `Spec`
and its `Bind` operation. The result supports lookup by name. An argument
pairs a name with a typed length. No caller passes raw HTML to the bridge.
A Go author can construct values directly and capture the result of
`Spec.Bind` in an ordinary factory. An application can use its own source
convention.

The bridge would expose `Module.BlockFormatterPlan()`. Its `BindLengths`
delegates to the shared spec and captures the result alongside the frozen
module and content signature. The two entries above share a plan through
selection and acquire separate factories during host resolution.

| Step | First entry | Second entry |
| --- | --- | --- |
| Select the script once | Shared plan | Same plan |
| Resolve the host | Bind no overrides, capture 12 px | Bind the supplied gap, capture 20 px |
| Declare the content | Bind slots 0 and 1 | Bind slots 0 and 1 independently |
| Call `factory.NewFormatter(slots)` | Pair those slots with 12 px | Pair those slots with 20 px |

TySE can use the plan for all block scripts. Keep
`Module.BlockFormatter()` as a convenience for modules with no length
declarations. For a nonempty declaration it should return an error directing
the caller to the explicit binding path, even if every parameter has a
default. Calling `BindLengths()` with no arguments explicitly requests those
defaults and fails if any length is required.

| Lifetime | What can be shared |
| --- | --- |
| Job and checked definition | Frozen module, callback exports, signatures and checked defaults. Aliases of the same captured file can share the plan. |
| Occurrence | Immutable bound values and, after content binding, the slot mapping. Never write overrides into the shared plan. A parameterless factory may still be shared. |
| Callback | Fresh request, content handles, services and read-only views. Expose `r.params` alongside `r.args` and `r.items` only for a nonempty length declaration. |
| Detached value | A retrieved `Length` is immutable and carries no document or execution capability. It can outlive the request. |

Recompute the arrangement for each offer. The two
[native requests](../compose/hooks.go) can supply different widths.
Reuse the bound lengths and slot mapping across retries. A retained
`r.params` view must reject access after its callback ends. Both request
types must include `params` in attribute lookup and enumeration whenever
the script declares lengths. Scripts without declarations keep their
current request surface. The [two-block compatibility entry point](../../tyse-starlark/formatter.go)
keeps its existing `r.params.gap` contract.

## Module responsibilities

| Owner | Responsibility |
| --- | --- |
| `tyse-api` | Own the length domain, conversions, declarations, binding and named failures. Retain the existing content signature, declaration service, slot diagnostics and native formatter requests. |
| [`tyse-starlark`](../../tyse-starlark/blocks.go) | Check the optional export, translate typed defaults, bind through the shared spec and expose the scoped parameter view in both callbacks. Keep the existing step limits and length arithmetic. |
| [`tyse/internal/extensions`](../../tyse/internal/extensions/starlark.go) | Cache checked plans per captured file. Interpret attributes on each host, retain source information and return the bound factory through the existing definition resolver. Apply the same convention to participating Go definitions. |
| [`hugo-adapter`](../../hugo-adapter/doc/STARLARK-DESIGNS.md) | Admit and preserve the narrow attribute form on eligible marked elements. Keep design selection, capture and executable approval independent of occurrence values. |
| `pagelayout`, `css-box-layout` and rendering | Continue consuming the formatter's native measurements and placements. No new parameter transport is required. |

The Hugo route needs a deliberate profile change. Today's
[assembly validator](../../hugo-adapter/internal/assembly/validate.go)
reserves `data-tyse-…` for generated metadata. Coordinate that check
with the [preparation profile](../../hugo-adapter/internal/preparation/profile.go)
and relocated-project verification. Admit only valid suffixes on the same
marked `div`, `section`, `article` and `blockquote` elements inside authored
members. Preserve duplicate checks and all exclusions for generated
wrappers and publication metadata. The adapter checks location and
spelling. TySE and the selected definition check the value and name.

No design JSON, command-line option or additional approval channel is
needed. Editing a host value changes publication content. Editing a
script default changes the captured script and therefore the design
revision subject to approval.

## Acceptance proofs

1. **Independent binding.** Exercise required and defaulted lengths,
   explicit zero, reordered arguments and multiple names with optional
   and repeated content. Compare slot ranges and item identity with a
   content-only call. Reject invalid declarations before processing HTML.
2. **Equivalent measurements.** Compare literals, native values and script
   defaults. Check `96px`, `25.4mm`, `2.54cm`, `72pt` and `1in` at 96 px,
   `6pt` at 8 px, and the fractional `3mm` case on either side of a fit
   boundary. Cover positive underflow, overflow and the rejected grammar.
3. **Isolated calls.** Reproduce the 330, 360, 330 px sequence with a
   default and an override, using equivalent material and policy in Go
   and Starlark. Check actual positions and intrinsic widths. Repeat with
   aliases sharing a plan. Verify fresh handles and expired request views.
4. **Actionable errors.** Exercise missing, empty, malformed, repeated and
   unknown arguments. Check source, attribute, cause, absence of a slot,
   precedence against nesting and arity, and failure of the whole batch.
   Retain the existing callback slot tests.
5. **Application boundaries.** Preserve parameterless and two-block
   scripts, inert selection and unrelated attributes. Carry an override
   through Hugo preparation and relocation. Reject misplaced attributes
   and confirm that changing markup cannot select or authorize a script.

## Open question about CSS

Could a formatter obtain the distance it needs from a style already
resolved for the host? A future design should start with a concrete
property, its resolution context and the point at which the value is
available to both callbacks. This proposal leaves the choice of property,
relative units, style access and precedence between CSS and authored
arguments undecided.
