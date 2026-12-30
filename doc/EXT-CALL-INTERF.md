# General-Purpose Integration of Extensions

## Status Quo

There is an important restriction in the existing structure:

	newFormatter func(gap float32) compose.ContainerFormatter

This is not a general formatter factory.
It is a formatter factory specifically designed for extensions requiring a single gap parameter.
Similarly, the current argument structures:

	titledParagraphs
	twoBlocks

describe the needs of the examples we have implemented so far.
They do not yet constitute a general extension declaration system.

Extensions may be implemented in Go or in Starlark. Go-extensions will be 
part of TySE default shipping. External extension authors will need
Starlark to extend TySE. 

## Questions

> The most fundamental kinds of extensions seem to be Producers and Formatters. Is there a different kind we could imagine? I would envision a registry which allows extension authors (Go or Starlark) to make their extension known to TySE. The registry allows extensions of certain kinds, i.e. Producers and Formatters for now, possibly Output-Modifiers later (tweaking the PDF-output), and more. But extension kinds have to be known in advance; every extension sorts into a kind. Every extension kind has a base type, which the typesetting engine knows how to apply. The mechniasm for that lives in module `tyse-api`. Go extensions can be developed directly on top of the respective base types/contracts. Starlark-extension need one indirection step. Extension authors need to be able to select a Go adapter base type, which handles the translation (argument and result passsing) between Go and Starlark.

> The restrictive set of argument-structures will not make sense for out general case. An extension will be called by authors, and they provide the arguments. What types of arguments would have to be supported? How could general-purpose argument lists look like? Are there any other argument types except boxes and content?

---

## Answers

I agree with your model. In fact, I think we are now approaching the architectural core of the extension platform.

I would formulate one fundamental principle:

> **The set of extension kinds is closed and controlled by TySE. The set of extensions belonging to each kind is open and extensible by extension authors.**

Introducing a new extension should not require modifying the typesetting engine. Introducing a new *kind* of extension, however, will generally require deliberate support from the engine.

That distinction gives us considerable extensibility without sacrificing control over the typesetting process.

# 1. What kinds of extensions could we envision?

The most useful way of identifying extension kinds is probably to look at the different stages of the typesetting process and ask where an external implementation could meaningfully participate.

```text
              Document source
                     ‚îÇ
              Source transformation
                     ‚îÇ
              Document structure
                     ‚îÇ
              Content production
                     ‚îÇ
              Prepared content
                     ‚îÇ
              Measurement
                     ‚îÇ
              Composition
                     ‚îÇ
              Fragmentation
                     ‚îÇ
              Page selection
                     ‚îÇ
              Decoration / Painting
                     ‚îÇ
              Output generation
                     ‚îÇ
              Output modification
                     ‚îÇ
              Finished publication
```

Not every stage necessarily needs an extension mechanism. Nevertheless, several distinct extension kinds suggest themselves.

## 1.1. Producer

**Purpose:** Generate or transform typesettable content.

```text
Content + Parameters ‚Üí Content
```

Examples:

- Generate a heading.
- Produce a table of contents.
- Generate an index entry.
- Produce a bibliography.
- Insert explanatory material.
- Generate structured content from supplied data.
- Construct a numbered theorem or exercise.

Native base contract:

```go
compose.ContentProducer
```

This already exists.

## 1.2. Formatter

**Purpose:** Arrange existing content within a geometric constraint.

```text
Content + Parameters + Width ‚Üí Box
```

Examples:

- Side-by-side arrangements.
- Labelled blocks.
- Multi-column arrangements.
- Marginal notes.
- Figures with captions.
- Specialised mathematical arrangements.
- Responsive layouts.

Native base contracts:

```go
compose.ContainerFormatter
compose.IntrinsicFormatter
```

These already exist as well.

I would continue to consider intrinsic measurement an optional capability of a formatter rather than an extension kind in its own right.

## 1.3. Fragmenter

**Purpose:** Determine how material can be divided into independently placeable fragments.

Interestingly, this is **already present in `tyse-api`**, although we have not yet made it an application-level extension kind.

See [`tyse-api/compose/fragmentation.go`](/Users/npi/prg/go/tyse-api/compose/fragmentation.go).

The existing contract is:

```go
compose.Fragmenter
```

Conceptually:

```text
Material + Available space + Continuation
                     ‚îÇ
                     ‚ñº
            Fragment alternatives
```

Examples might include:

- Splitting a table across pages.
- Repeating table headings.
- Breaking a long technical listing.
- Splitting a specialised multi-part arrangement.
- Preserving particular relationships between fragments.

This is fundamentally different from a formatter. A formatter produces a complete arrangement for a particular trial. A fragmenter participates in determining where and how that arrangement can be broken.

The native engine would still decide which alternative to select.

I would consider this a natural third extension kind, although exposing it to Starlark would require considerable care.

## 1.4. Decorator

**Purpose:** Add graphical or presentational material to an existing arrangement without changing its layout.

```text
Finished geometry + Parameters ‚Üí Drawing operations
```

Examples:

- Decorative frames.
- Background patterns.
- Crop and registration marks.
- Special rules and separators.
- Watermarks.
- Decorative page furniture.
- Graphical annotations.

I would distinguish this from a formatter because the decorator should not normally change the dimensions or pagination of the underlying material.

If a decoration requires additional space, that space must be accounted for earlier, during layout.

The decorator operates on geometry which has already been established.

This would be a new extension contract.

## 1.5. Output modifier

As you suggest, an extension could operate at the output boundary.

```text
Output document + Parameters ‚Üí Modified output document
```

Possible applications:

- PDF metadata.
- Bookmarks and document outlines.
- Additional annotations.
- Embedded attachments.
- Output-specific viewer preferences.
- Print-production information.
- PDF conformance adjustments.

I would distinguish between two possible levels here:

1. **Output-model modification** ‚Äî operating on a structured representation of the output document before final serialisation.
2. **File post-processing** ‚Äî operating on an already serialised PDF file.

I would generally prefer the former. It allows the output backend to retain responsibility for consistency, object references, resource management and final serialisation.

File post-processing might eventually be useful as a separate, more privileged extension kind.

An output modifier is also likely to be associated with an entire job or publication, rather than a particular HTML element.

That has consequences for our registry design.

## 1.6. Document analyser or collector

There is another kind I think might become particularly interesting for TySE.

**Purpose:** Observe document content or typesetting results and collect information without modifying them.

Examples:

- Collect index terms.
- Record cross-reference targets.
- Build a list of figures.
- Collect citations.
- Record the final locations of particular document elements.
- Produce a layout or accessibility report.
- Collect typographic statistics.

Conceptually:

```text
Document or selected layout ‚Üí Collected information
```

The collected information might subsequently be consumed by a producer or an output modifier.

For example:

```text
Index-term collector
         ‚îÇ
         ‚ñº
     Index data
         ‚îÇ
         ‚ñº
   Index producer
         ‚îÇ
         ‚ñº
    Index content
```

There is an important complication here: in a speculative typesetting engine, an observer must distinguish between **attempted layouts and selected layouts**.

We must not collect an index entry five times merely because a paragraph was tried on five different pages.

For that reason, a collector would need a carefully defined observation phase and a controlled mechanism for committing results.

I would regard this as a very useful future capability, especially for technical and academic publishing.

## 1.7. Summary of potential kinds

| Kind | Principal input | Principal result | Native contract |
|---|---|---|---|
| Producer | Content | Content | Exists |
| Formatter | Content, constraints | Finished box | Exists |
| Fragmenter | Material, constraints, continuation | Fragment alternatives | Exists |
| Decorator | Finished geometry | Drawing operations | Future |
| Output modifier | Output document | Output modifications | Future |
| Collector | Document or selected results | Collected data | Future |

I would not implement all of these now. But I would avoid a registry architecture that assumes all extensions are invoked on HTML blocks and return content or boxes.

---

# 2. A registry of extension kinds and implementations

Your proposed registry makes a lot of sense to me.

I would distinguish between two registries conceptually, although they need not be implemented as separate physical data structures.

## The registry of extension kinds

This describes what the typesetting system understands.

```text
Extension kinds
‚îÇ
‚îú‚îÄ‚îÄ Producer
‚îÇ   ‚îú‚îÄ‚îÄ Native contract
‚îÇ   ‚îú‚îÄ‚îÄ Invocation phase
‚îÇ   ‚îú‚îÄ‚îÄ Available services
‚îÇ   ‚îî‚îÄ‚îÄ Result validation
‚îÇ
‚îú‚îÄ‚îÄ Formatter
‚îÇ   ‚îú‚îÄ‚îÄ Native contract
‚îÇ   ‚îú‚îÄ‚îÄ Invocation phase
‚îÇ   ‚îú‚îÄ‚îÄ Available services
‚îÇ   ‚îî‚îÄ‚îÄ Result validation
‚îÇ
‚îî‚îÄ‚îÄ Fragmenter
    ‚îú‚îÄ‚îÄ Native contract
    ‚îú‚îÄ‚îÄ Invocation phase
    ‚îú‚îÄ‚îÄ Available services
    ‚îî‚îÄ‚îÄ Result validation
```

These types and contracts belong primarily in `tyse-api`, with the engine and host supplying the actual invocation machinery.

An extension author cannot introduce an entirely new extension kind simply by registering an arbitrary callback. The system must know how and when to invoke it and how to interpret its result.

## The registry of available extensions

This contains the actual implementations known to a host.

For example, hypothetically:

| Name | Kind | Implementation | Argument specification |
|---|---|---|---|
| `warning` | Producer | Go | Title, content sequence |
| `theorem` | Producer | Starlark | Number, title, body |
| `comparison` | Formatter | Starlark | Two blocks, gap |
| `gallery` | Formatter | Go | Multiple items, columns, spacing |
| `sidebar` | Formatter | Starlark | Body, width, alignment |
| `table-break` | Fragmenter | Go | Prepared table, break policy |

The registry should expose definitions, not active extension instances.

Active instances belong to a particular job or occurrence.

## Extension implementation adapters

Your suggestion that Starlark authors should select an appropriate Go adapter is also sound. I would, however, offer one refinement.

The designation should probably refer to a **stable adapter contract**, not literally to a Go type name.

For example, a hypothetical extension declaration could contain:

```python
kind = "formatter"
adapter = "block-formatter"
```

rather than:

```python
adapter = "github.com/.../SomeGoFormatterAdapter"
```

The host resolves the adapter identifier to an implementation supplied by `tyse-starlark`.

This allows us to evolve the internal Go type hierarchy without changing the extension language.

```text
                    Formatter contract
                   tyse-api/compose
                           ‚îÇ
             ‚îå‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚î¥‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îê
             ‚îÇ                           ‚îÇ
       Native Go formatter       Go adapter implementation
                                         ‚îÇ
                                    Starlark module
```

In Go terminology, I would favour interfaces and adapter factories over inheritance-like base types, but conceptually we are describing the same architecture.

There may ultimately be more than one adapter for a particular extension kind. However, an important objective should be to avoid needing a new Go adapter merely because an extension has a different number or combination of arguments.

That brings us to the central question.

---

# 3. What kinds of arguments should extensions support?

I would start by distinguishing **document arguments**, **configuration parameters** and **execution context**.

These are often conflated, but they have quite different properties.

Consider a hypothetical figure extension.

```html
<figure data-tyse="illustration"
        data-gap="4mm"
        data-caption-position="below"
        data-numbered="true">
    <img src="diagram.svg">
    <figcaption>An example diagram</figcaption>
</figure>
```

There are several quite different inputs here:

- The image.
- The caption.
- A physical dimension.
- An enumeration.
- A Boolean.
- The width available to the formatter.
- The styles inherited by the host.
- The source location of the extension occurrence.

Only some of these are explicitly supplied by the document author.

I would divide them into three categories:

```text
Extension invocation
‚îÇ
‚îú‚îÄ‚îÄ Content arguments
‚îÇ   ‚îî‚îÄ‚îÄ Authored or otherwise prepared material
‚îÇ
‚îú‚îÄ‚îÄ Value arguments
‚îÇ   ‚îî‚îÄ‚îÄ Explicitly supplied parameters
‚îÇ
‚îî‚îÄ‚îÄ Execution context
    ‚îî‚îÄ‚îÄ Information and capabilities provided by TySE
```

This division could form the basis of a general argument model.

# 4. Content arguments

Content is probably the most characteristic argument type of a typesetting extension platform.

However, not all content is necessarily equivalent from the perspective of an extension author.

## 4.1. Block content

A single prepared block of authored material.

Examples:

- A paragraph.
- A figure.
- A section.
- A table.
- An arbitrary container containing multiple paragraphs.

Conceptually:

```python
body = r.args.body
```

The formatter can then ask:

```python
bounds = r.intrinsic(body)
box = r.layout_at(body, r.width)
```

This is essentially what we already support.

## 4.2. A sequence of blocks

A variable-length sequence of prepared content inputs.

Examples:

- The entries of a list.
- The items of a gallery.
- The panels of a comparison.
- A sequence of mathematical cases.
- A sequence of definition-list entries.

Conceptually:

```python
for item in r.args.items:
    bounds = r.intrinsic(item)
```

The extension should be able to iterate over the supplied content without traversing arbitrary document internals.

Cardinality becomes part of the argument specification:

```text
Exactly one
Zero or one
Exactly two
One or more
Zero or more
Between N and M
```

We should not need a distinct Go adapter for each cardinality.

## 4.3. Inline content

This is a category that I suspect will become important relatively quickly.

A title is not necessarily a plain string.

An author might write:

```html
<figcaption>
    The effect of <em>temperature</em> on H<sub>2</sub>O.
</figcaption>
```

Converting that into a string would discard significant typographic information.

It might be useful to distinguish:

```text
String
```

from:

```text
InlineContent
```

where the latter preserves:

- Text runs.
- Emphasis.
- Language.
- Font and style changes.
- Superscripts and subscripts.
- References.
- Other supported inline objects.

Whether this should become a distinct native type or a constrained view of prepared content deserves investigation. It is not currently a separate general-purpose Starlark argument type.

But I would certainly reserve a place for this concept in our design.

## 4.4. Structured content arguments

Consider a definition list.

Each entry consists of a term and its explanation. An extension author might quite naturally want to write:

```python
for entry in r.args.entries:
    term = entry.term
    explanation = entry.explanation
```

This suggests something like:

```text
entries: Sequence[
    Record[
        term: Content,
        explanation: Content
    ]
]
```

Similarly, a figure collection might consist of:

```text
figures: Sequence[
    Record[
        image: Content,
        caption: Optional[Content]
    ]
]
```

I would consider structured argument groups much more useful than merely supporting an arbitrary flat argument list.

However, they should preserve the native identities of all participating content and respect the engine's rules concerning preparation, ownership and consumption.

Grouping handles into records must not create new authority to duplicate, omit or rearrange authored material in ways the native contract does not permit.

---

# 5. Are boxes really an argument type?

This is a particularly interesting question.

I would make a fairly strong distinction here:

> **Content is normally an argument to a formatter. A box is normally the result of laying out that argument.**

For example:

```python
description = r.args.description
```

At this point, `description` represents content.

```python
box = r.layout_at(description, mm(60))
```

Now `box` represents one completed typesetting result.

The distinction matters because a box is already committed to particular geometry.

```text
                  Content
                     ‚îÇ
        ‚îå‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îº‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îê
        ‚ñº            ‚ñº            ‚ñº
   Layout(40mm) Layout(60mm) Layout(80mm)
        ‚îÇ            ‚îÇ            ‚îÇ
        ‚ñº            ‚ñº            ‚ñº
      Box A        Box B        Box C
```

If an extension receives a finished box instead of content, it generally cannot reflow its text.

There are nevertheless legitimate uses of box arguments:

- A previously constructed immutable graphical object.
- A mathematical symbol with established geometry.
- An indivisible precomposed component.
- A finished object supplied by another native operation.
- Geometry supplied to a decorator.
- A component supplied to a fragmentation operation.

But we should be careful about exposing boxes as general document-level arguments.

In many cases, an immutable box can already be presented to a formatter as native `Content` through the existing `compose.NewBoxContent` facility.

That means the formatter can operate uniformly on both reflowable and fixed material.

**I would initially treat `Content` as the principal document argument type and `Box` as a first-class computational and result type.** I would introduce box-valued invocation arguments only when an extension contract genuinely requires them.

---

# 6. Value arguments ‚Äî a much broader category

Apart from content, we certainly need ordinary values.

Indeed, the existing `gap` and `title` parameters already demonstrate this need.

I would envision the following initial vocabulary.

| Type | Example | Typical application |
|---|---|---|
| Boolean | `true` | Numbering, visibility, balancing |
| Integer | `3` | Column count, repetition count |
| Number | `0.65` | Ratio, scale factor |
| String | `"Warning"` | Plain textual parameters |
| Length | `mm(5)` | Gap, padding, track width |
| Enumeration | `"left"` | Alignment, arrangement policy |
| Percentage | `25%` | Relative allocation |
| Colour | `#204080` | Borders, backgrounds, decorations |
| Identifier | `"chapter-4"` | References and named resources |
| Optional value | `None` | Omitted parameter |

Some of these deserve individual consideration.

## 6.1. Physical dimensions and relative dimensions

We already have an excellent basis for physical dimensions:

```python
mm(10)
cm(2)
inch(1)
bp(12)
px(20)
```

However, eventually extension authors may also want to specify:

```text
2em
1.5rem
30%
auto
```

These are not equivalent to absolute lengths.

A percentage must be resolved against something. An `em` depends on a font size. An `auto` value represents an instruction rather than a number.

I would resist prematurely collapsing them into a single floating-point value.

One possible future type system would distinguish:

```text
Length
Percentage
RelativeLength
LengthOrPercentage
Auto
```

The actual resolution would occur when the necessary context is available.

This is particularly important for responsive typesetting, where a percentage might have to be resolved differently on successive layout trials.

## 6.2. Enumerations

An extension might define:

```text
alignment: left | centre | right
```

or:

```text
caption-position: above | below | beside
```

A string could technically represent these values, but an enumeration gives the host an opportunity to reject invalid declarations before invoking the extension.

For example:

```html
<div data-alignment="diagonal">
```

could produce a useful document diagnostic:

```text
Invalid value "diagonal" for parameter "alignment".
Expected one of: left, centre, right.
```

We should not require every extension author to implement basic parameter validation in their formatter callbacks.

## 6.3. Colours, styles and resources

Eventually, extensions will need access to richer typesetting values:

- Colours.
- Font selections.
- Text styles.
- Border specifications.
- Images.
- Named resources.
- Possibly mathematical or graphical objects.

I would distinguish resource **references** from resource **access**.

For example, an argument representing an image should not necessarily be a filesystem path that Starlark is free to open.

It could instead be a checked resource handle supplied by the host.

```python
image = r.args.image
```

The application remains responsible for locating, validating, loading and retaining the underlying resource.

## 6.4. Compound values

Another important category is ordinary structured data.

For example:

```python
r.params.ratios
```

might contain:

```python
(1, 2, 1)
```

A track definition might look like:

```python
(
    {"width": mm(30)},
    {"weight": 2},
    {"weight": 1},
)
```

A hypothetical bibliography producer might receive a sequence of structured records.

I would therefore consider supporting immutable collections:

```text
List[T]
Record{...}
Map[String, T]
```

Not all of these necessarily need to be directly representable in HTML attributes. They might also originate from job configuration, extension defaults or trusted external data supplied by the host.

---

# 7. Execution context is not an argument list

There is a third category that I would explicitly exclude from author-supplied argument declarations.

For a formatter, this includes things like:

- Available width.
- Resolved host geometry.
- Measurement services.
- Layout services.
- Resource capabilities.
- Cancellation and execution budgets.
- Source location.
- Possibly selected style information.

An extension author should not have to declare that they require a width argument in order to implement a formatter.

The formatter contract itself guarantees that information.

That distinction is already visible in our Starlark design:

```python
r.items
r.params.gap
r.width
r.intrinsic(...)
r.layout_at(...)
```

The first two represent occurrence-specific inputs. The remaining three represent the invocation context and its capabilities.

I think this is a good feature of our current design that we should retain.

# 8. What would a general-purpose argument specification look like?

I would distinguish the **argument specification** from the **actual argument values** supplied at a particular invocation.

Much like a function signature and a function call in a conventional programming language.

The following is conceptual syntax, not a proposal for a final Starlark API.

## Example A ‚Äî Two-block formatter

```python
extension(
    name = "comparison",
    kind = "formatter",

    content = [
        block("left"),
        block("right"),
    ],

    parameters = [
        length("gap", default = mm(4)),
        number("ratio", default = 0.5),
        enum("alignment",
             values = ["top", "centre", "bottom"],
             default = "top"),
    ],
)
```

The implementation might then read:

```python
def compose_box(r):
    left = r.args.left
    right = r.args.right

    gap = r.params.gap
    ratio = r.params.ratio

    available = r.width - gap

    a = r.layout_at(left, available * ratio)
    b = r.layout_at(right, available * (1 - ratio))

    return compose.hbox(a, compose.hspace(gap), b)
```

This example illustrates argument access only; production code would also need to handle positive track widths and packing precision.

## Example B ‚Äî Gallery

```python
extension(
    name = "gallery",
    kind = "formatter",

    content = [
        blocks("pictures", min = 1),
    ],

    parameters = [
        integer("columns", min = 1, default = 3),
        length("gutter", default = mm(3)),
        length("row_gap", default = mm(5)),
        boolean("equal_height", default = False),
    ],
)
```

An extension author could access the supplied elements through:

```python
for picture in r.args.pictures:
    ...
```

The Go adapter would not need to understand galleries.

## Example C ‚Äî Theorem

```python
extension(
    name = "theorem",
    kind = "producer",

    content = [
        inline("title", optional = True),
        blocks("body", min = 1),
    ],

    parameters = [
        string("category", default = "Theorem"),
        boolean("numbered", default = True),
        identifier("reference", optional = True),
    ],
)
```

This type of extension illustrates why a distinction between inline content, block content and strings can be meaningful.

## Example D ‚Äî Output modifier

```python
extension(
    name = "publication-info",
    kind = "output-modifier",

    parameters = [
        string("title"),
        string("author"),
        string("subject", optional = True),
        strings("keywords", optional = True),
    ],
)
```

This extension might have no document content arguments whatsoever.

It could be invoked once for the entire publication, using parameters supplied by the job configuration.

That is one reason the registry should not assume that an extension is synonymous with an HTML element containing child nodes.

---

# 9. How might we represent this in Go?

I would not start with a completely untyped argument interface such as:

```go
func Execute(args ...any) (any, error)
```

Although flexible, it would discard most of the advantages of our existing native contracts.

Similarly, I would avoid using `starlark.Value` as the common argument representation. That would make the application and native API unnecessarily dependent on the scripting language.

Instead, I would consider a language-independent declaration model.

For illustration:

```go
type ExtensionSpec struct {
    Name       string
    Kind       ExtensionKind
    Content    []ContentSpec
    Parameters []ParameterSpec
}
```

A content argument specification might resemble:

```go
type ContentSpec struct {
    Name        string
    Kind        ContentKind
    Cardinality Cardinality
}
```

And a parameter declaration:

```go
type ParameterSpec struct {
    Name        string
    Type        ValueType
    Required    bool
    Default     Value
    Constraints Constraints
}
```

These are descriptions of accepted arguments, not executable services.

Following validation and binding, the host could construct an immutable representation of an occurrence's arguments:

```go
type Arguments struct {
    // Private storage of validated content slots
    // and typed parameter values.
}
```

The public interface might offer checked accessors:

```go
args.Content("left")
args.Contents("pictures")
args.Length("gap")
args.Integer("columns")
args.Bool("numbered")
```

A Go extension could use those directly.

A Starlark adapter could expose the corresponding values as:

```python
r.args.left
r.args.pictures
r.params.gap
r.params.columns
r.params.numbered
```

Both would originate from the same validated occurrence.

The existing `tyse-api` producer request currently carries a `map[string]string` of parameters, whereas formatter parameters such as `gap` are bound into the formatter instance. We should consider how to generalise those mechanisms consistently rather than introduce incompatible parameter systems for every extension kind.

# 10. Positional or named arguments?

I would support both concepts internally but favour **named arguments as the author-facing abstraction**.

For example:

```python
label, description = r.items
```

is convenient for a two-block formatter.

But:

```python
label = r.args.label
description = r.args.description
```

expresses the intended roles more clearly.

The distinction becomes particularly valuable for more complex extensions:

```python
r.args.title
r.args.body
r.args.caption
r.args.illustrations
r.args.notes
```

A possible model is that named arguments are a view over a canonical ordered collection of content handles.

```text
Canonical content slots
‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ

0   Content A
1   Content B
2   Content C
3   Content D

Named view
‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ

title          ‚Üí slot 0
body           ‚Üí slots 1, 2
caption        ‚Üí slot 3
```

This would allow us to preserve the existing native execution model, in which required inputs and their identities remain explicit and ordered.

The Starlark adapter need not construct new native content merely to support named arguments.

It would expose the existing admitted handles through an additional, immutable view.

We could therefore retain:

```python
r.items
```

for positional and generic processing, while adding a named view such as:

```python
r.args
```

for extensions that declare semantic roles.

There is one issue we would have to resolve carefully: multiple optional or variable-length content arguments are not necessarily unambiguously assignable by position.

For instance:

```text
optional title
zero or more body blocks
optional caption
```

cannot always be resolved from an undifferentiated sequence of `div` elements.

We would need explicit argument roles in the document, deterministic structural rules, or both.

That is an argument-binding question, not a formatter execution question.

# 11. Where should the argument infrastructure live?

I would tentatively divide responsibilities as follows.

| Responsibility | Module |
|---|---|
| Extension execution contracts | `tyse-api` |
| Content handles and finished boxes | `tyse-api` |
| Language-independent extension specifications | Potentially `tyse-api` |
| Validated argument values | Potentially `tyse-api` |
| Native invocation services | `tyse-api` and underlying engines |
| Registry of implementations available to a job | `tyse` |
| HTML argument extraction | `tyse` |
| Trusted configuration and resource selection | `tyse` |
| Conversion of native arguments to Starlark values | `tyse-starlark` |
| Translation of Starlark results to native results | `tyse-starlark` |
| Starlark-specific adapter factories | `tyse-starlark` |
| Extension-specific typesetting policy | Extension implementation |

The key distinction is between a language-independent extension specification and a particular document syntax.

`tyse-api` might reasonably know that an extension expects two blocks and a nonnegative length.

It should not necessarily know that those blocks are represented by two HTML `div` elements and that the length appears in an attribute named `data-gap`.

Another application embedding `tyse-api` might obtain precisely the same arguments from XML, Markdown, a graphical editor or programmatically constructed content.

# 12. What I would implement first

Although the general model is quite rich, I would start with a deliberately small but extensible argument vocabulary.

### Content arguments

| Type | Initial support |
|---|---|
| Single block | Yes |
| Optional block | Yes |
| Sequence of blocks | Yes |
| Named content slots | Yes |
| Inline material | Later |
| Structured repeated groups | Later |
| Direct box arguments | Where justified by a contract |

### Value arguments

| Type | Initial support |
|---|---|
| Boolean | Yes |
| Integer | Yes |
| Number | Yes |
| String | Yes |
| Absolute length | Yes |
| Enumeration | Yes |
| Optional values and defaults | Yes |
| Relative dimensions | Later |
| Colours and styles | Later |
| Resource references | Later |
| Compound records and mappings | Later |

### Execution kinds

| Kind | Initial support |
|---|---|
| Producer | Native contract already available; scripted adapter to follow |
| Formatter | Native and scripted |
| Fragmenter | Existing native contract; application exposure later |
| Decorator | Future |
| Collector | Future |
| Output modifier | Future |

I would develop the extension registration and specification machinery independently of whether every proposed adapter and argument type is available immediately.

---

# 13. My principal architectural recommendation

I think there are four independent dimensions to an extension platform, and we should resist the temptation to combine them into one classification.

| Dimension | Question | Example |
|---|---|---|
| **Kind** | What role does the extension play? | Formatter |
| **Signature** | What arguments does it accept? | Two blocks, gap, alignment |
| **Implementation** | How is its behaviour implemented? | Starlark |
| **Binding** | How does an author invoke it? | HTML marker and attributes |

In addition, the implementation may require a particular adapter to satisfy its native execution contract.

The registry brings these dimensions together.

```text
                 Extension registration
                           ‚îÇ
         ‚îå‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚î¨‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚î¥‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚î¨‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îê
         ‚îÇ         ‚îÇ               ‚îÇ          ‚îÇ
        Kind    Signature    Implementation  Binding
         ‚îÇ         ‚îÇ               ‚îÇ          ‚îÇ
     Formatter  Blocks + gap    Starlark     HTML
         ‚îÇ                         ‚îÇ
         ‚îÇ                      Adapter
         ‚îÇ                         ‚îÇ
         ‚îî‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚î¨‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îÄ‚îò
                      ‚îÇ
             Native execution
```

This would let two extensions share the same kind and implementation adapter while accepting entirely different argument lists.

And that, I believe, is the property we should be aiming for:

**A Go adapter should be specialised for the execution semantics of an extension kind, not for the argument signature of an individual extension.**

If we achieve that, we can eventually replace the narrowly defined `TwoBlockFormatter()` integration with a general formatter adapter without having to implement `ThreeBlockFormatter()`, `FourBlockFormatter()`, `GalleryFormatter()`, `FigureFormatter()` and so forth.

The extension author declares the signature. The registry validates it. The document binding supplies the arguments. The adapter translates them. The native engine enforces the execution contract.

