# Typst: Language, Content Model, and Extensibility Architecture

**Technical reference — December 2026**  
**Scope:** Typst's programming model, its connection to the typesetting engine, and the architectural ideas relevant to extensible document processing systems.

## 1. Executive summary

Typst's programming language is not merely an extension language attached to a typesetting engine. It is an integral part of the document processing system. Markup, programming, styling, content transformation, mathematical notation, and layout-dependent computation share a common content model.

The central design decision is to represent structured document content as a first-class value. Functions can construct, inspect, combine, and transform content without committing it to physical positions on a page. A separate realization and layout process interprets these values, evaluates contextual computations, resolves document locations, and produces positioned frames.

Typst's extensibility is consequently less a matter of exposing unrestricted access to the internals of the engine than of providing carefully chosen abstractions through which user code participates in the document processing lifecycle.

The particularly relevant architectural concepts are:

- First-class structured content.
- Scoped styling and selector-based transformations.
- Realization as a bridge between semantic content and physical layout.
- Deferred evaluation in the appropriate document or layout context.
- Document introspection, including queries and resolved locations.
- Document-ordered state transitions rather than arbitrary interpreter-global mutations.
- Iterative layout with feedback from introspection.
- Native type bindings and capability declarations generated using Rust procedural macros.
- A separate, restricted WebAssembly plugin mechanism for external computation.

This document describes Typst on its own terms. A comparison with a possible Starlark-based architecture is deliberately deferred.

## 2. A unified document programming language

Typst integrates several responsibilities that conventional publishing systems often distribute across different technologies.

| Responsibility | Conventional approaches | Typst |
| --- | --- | --- |
| Document markup | HTML, XML, Markdown | Markup mode |
| Styling | CSS | Set rules |
| Content transformation | XSLT, DOM manipulation | Show rules |
| Programming | JavaScript, Lua, other scripting languages | Code mode |
| Mathematics | MathML, LaTeX | Math mode |
| Layout-dependent computation | Application-specific layout hooks | Contextual functions |
| External computational extensions | Native libraries, external programs | WebAssembly plugins |

Typst is in this respect closer to TeX than to HTML/CSS, but it uses a structured programming language and a distinct abstract content representation rather than relying primarily on macro expansion.

### 2.1 Three syntactic modes

Typst has three syntactic modes: markup, code, and mathematics. A document can switch between them naturally.

```typst
#set text(font: "Libertinus Serif", size: 11pt)

= Introduction

This is ordinary text with *emphasis*.

#let author = "Jane Austen"

The author is #author.

The area of a circle is $A = pi r^2$.
```

The `#` character introduces code from markup. A bracketed content block lets code construct markup again. Dollar signs delimit mathematical content.

For example, a reusable warning box can be implemented as follows:

```typst
#let warning(body) = block(
  fill: rgb("#fff3e0"),
  stroke: rgb("#e5a04b"),
  inset: 10pt,
  radius: 4pt,
)[
  *Warning:* #body
]

#warning[
  This operation cannot be reversed.
]
```

The argument is not simply a string. It is structured content, potentially containing further elements, formatting, equations, images, or contextual computations. The result is likewise a structured content value.

See the [syntax reference](https://typst.app/docs/reference/syntax/) and [scripting reference](https://typst.app/docs/reference/scripting/).

## 3. First-class content and native typographic types

Typst is dynamically typed. Alongside conventional programming types, it provides native types with domain-specific semantics.

| Conventional types | Typographic and document-oriented types |
| --- | --- |
| `int`, `float`, `decimal` | `length`, `ratio`, `relative` |
| `bool`, `str` | `angle`, `fraction` |
| `array`, `dictionary` | `alignment`, `color`, `stroke` |
| `function`, `module` | `content`, `selector`, `location` |
| `bytes`, `datetime` | `counter`, `state`, `label` |

### 3.1 Dimensional arithmetic

Lengths, ratios, and relative quantities are native values, not strings containing units.

```typst
#let page-width = 210mm
#let margin = 20mm
#let gutter = 5mm

#let text-width = page-width - 2 * margin
#let column-width = (text-width - gutter) / 2

#let spacing = 1.5em + 2pt
```

The last example represents a length with both an absolute and a font-relative component. It need not be resolved until the relevant font size is known.

This illustrates a general principle: native domain values can retain unresolved information until the appropriate context becomes available.

### 3.2 Content values

The most important native type is `content`.

```typst
#let title = heading(level: 1)[Introduction]

#title
```

Conceptually, the value contains an identifiable heading element and its fields:

```mermaid
flowchart TD
    C[Content value] --> H[Heading element]
    H --> L["level: 1"]
    H --> B["body: Introduction"]
```

The script can examine the element:

```typst
#title.func() == heading
#title.level
#title.body
#title.fields()
```

Content can be stored in variables, passed to functions, concatenated with other content, repeated, and constructed programmatically.

This resembles programmatic construction of an HTML document tree, but Typst primarily works with composable content values rather than a single globally mutable DOM.

A content value is not a layout box. It does not intrinsically possess a physical position, width, height, or page number. It describes what should eventually be realized and laid out.

See [Content](https://typst.app/docs/reference/foundations/content/) and [Length](https://typst.app/docs/reference/layout/length/).

## 4. Ordinary functions and element functions

Typst distinguishes ordinary user-defined functions from native element functions.

Ordinary functions perform calculations or construct content:

```typst
#let square(x) = x * x

#let important(body) = text(
  weight: "bold",
  fill: red,
  body,
)
```

Native element functions construct identifiable elements within the content model. Examples include `heading`, `par`, `figure`, `table`, `block`, and `page`.

Element functions participate in additional mechanisms:

- Their settable parameters can receive scoped style defaults.
- Their elements can be matched by selectors and transformed by show rules.
- Depending on their native capabilities, their instances can participate in counters, references, outlines, location tracking, and document introspection.

An ordinary function can construct a sophisticated composition of native elements, but it does not automatically introduce a new native element type with all of these capabilities.

## 5. Set rules: scoped, declarative customization

Set rules establish defaults for settable parameters of native element functions.

```typst
#set page(
  paper: "a4",
  margin: 22mm,
)

#set text(
  font: "Libertinus Serif",
  size: 11pt,
)

#set par(
  justify: true,
  leading: 0.65em,
)

#set heading(numbering: "1.1")
```

This corresponds roughly to the role of a stylesheet, except that the property vocabulary is directly connected to native element parameters and values can be computed using the programming language.

Set rules are scoped:

```typst
Ordinary body text.

#[
  #set text(size: 9pt)
  #set par(justify: false)

  Text with different formatting.
]

Ordinary body text again.
```

Architecturally, a set rule does not simply change mutable global defaults. The relevant styling information accompanies content and is interpreted within its effective scope. This is important when content is constructed in one place but inserted and realized elsewhere.

## 6. Show rules: selector-based programmable transformation

Show rules are one of Typst's primary extension mechanisms. They intercept selected content elements and customize their representation.

### 6.1 Selective styling

```typst
#show heading.where(level: 1): set text(
  size: 24pt,
  weight: "bold",
  fill: rgb("#18365b"),
)

#show heading.where(level: 2): set text(
  size: 16pt,
  fill: black,
)
```

This resembles CSS selectors and property declarations.

### 6.2 Transformational rules

A show rule can also invoke a function that receives a selected element and returns replacement content.

```typst
#show heading.where(level: 1): it => [
  #v(12pt)
  #text(size: 22pt, weight: "bold")[#it.body]
  #line(length: 100%, stroke: 0.8pt + gray)
  #v(6pt)
]

= Architecture
```

Here a heading's visual representation is replaced by a composition of vertical spacing, styled content, and a horizontal rule. This is closer to an XSLT transformation than to conventional CSS styling.

The example does not reproduce the default heading numbering or all the default presentation details. A production heading rule would need to account for those explicitly.

### 6.3 Whole-document transformations and templates

A show rule without a selector can pass the content in the remainder of its scope to a function. Many Typst document templates use this mechanism.

```typst
#let book(title: "", author: "", body) = {
  set page(paper: "a5")
  set text(size: 11pt)

  align(center)[
    #text(size: 28pt, weight: "bold")[#title]
    #v(10pt)
    #author
  ]

  pagebreak()
  outline()
  pagebreak()

  body
}

#show: book.with(
  title: "The Art of Typography",
  author: "John Smith",
)

= Introduction

The history of typography ...
```

The template receives the document body as structured content and embeds it in a larger structure. This is an inversion-of-control mechanism: the author supplies the document content, and the template controls its surrounding structure and presentation.

See [Styling](https://typst.app/docs/reference/styling/) and [Function](https://typst.app/docs/reference/foundations/function/).

## 7. Deferred contextual evaluation

Some values cannot be computed during ordinary source evaluation. A page number, for example, depends on the eventual physical placement of content.

Typst provides `context` expressions to defer such computations until the necessary context is available.

```typst
#let current-page = context counter(page).display()

This is page #current-page.

#pagebreak()

This is page #current-page.
```

The same content value can produce different page numbers when inserted at different locations.

Contextual computations may depend on:

| Context category | Examples |
| --- | --- |
| Style | Current font, font size, language |
| Location | Current page, position on the page |
| Counters | Heading, figure, equation, or page number |
| Document structure | Other headings, figures, labels, or metadata |
| Document state | Accumulated or location-dependent values |

A contextual expression yields opaque contextual content. Ordinary source evaluation cannot simply retrieve the eventual contextual value and use it as if it were already known. Contextual calculations can use their results within the contextual expression itself.

This boundary makes the dependency on layout explicit. It also permits the same deferred expression to be evaluated differently at different insertion sites.

```mermaid
flowchart LR
    A[Source evaluation] --> B[Deferred contextual content]
    B --> C[Placement at a document location]
    C --> D[Resolve context]
    D --> E[Evaluate expression]
    E --> F[Realize resulting content]
```

See [Context](https://typst.app/docs/reference/context/).

## 8. Extension functions during layout

Typst offers two particularly important functions for controlled interaction with the native layout engine: `layout()` and `measure()`.

### 8.1 Layout-dependent composition with `layout()`

`layout()` accepts a function that is provided with the dimensions of its outer layout container. The function returns content that the native engine then typesets.

```typst
#let responsive(body) = layout(size => {
  if size.width > 100mm {
    columns(2, body)
  } else {
    body
  }
})
```

The same abstract content can be represented in two columns in a wide container and one column in a narrow container.

```text
Wide container                    Narrow container
┌────────────────────────┐        ┌──────────────┐
│ ─────────  ─────────── │        │ ──────────── │
│ ─────────  ─────────── │        │ ──────────── │
│ ─────────  ─────────── │        │ ──────────── │
│ ────────   ─────────   │        │ ──────────── │
└────────────────────────┘        │ ──────────   │
                                  └──────────────┘
```

`layout()` is not a general pagination callback. It operates within a block container, and its dimensions describe the outer container, not necessarily the remaining unoccupied space on a page. Page breaks, page-relative placement, and related behavior are subject to the constraints of the surrounding layout context.

### 8.2 Measurement as a native service

`measure()` invokes the native typesetting machinery to determine the dimensions of content under specified constraints.

For instance, a user can implement a simple text-fitting strategy:

```typst
#let fit-text(body, target-height) = layout(size => {
  let font-size = 14pt

  while font-size > 8pt {
    let candidate = text(size: font-size, body)
    let measured = measure(candidate, width: size.width)

    if measured.height <= target-height {
      return candidate
    }

    font-size -= 0.25pt
  }

  text(size: 8pt, body)
})
```

This script constructs candidate content, delegates measurement to the native engine, and selects a representation according to the result.

The script does not implement shaping, line breaking, or font measurement. Nor does `measure()` return a general-purpose internal layout tree. It returns dimensions.

The example is illustrative and falls back to the minimum size without guaranteeing that the fallback fits. Real fitting policies would need to specify overflow behavior, applicable constraints, and any assumptions about monotonicity.

See [Layout](https://typst.app/docs/reference/layout/layout/) and [Measure](https://typst.app/docs/reference/layout/measure/).

## 9. Document introspection

Typst exposes a structured introspection interface that lets a document query information about itself.

| Facility | Purpose |
| --- | --- |
| `query()` | Find matching locatable elements |
| `here()` | Obtain the current location |
| `locate()` | Resolve an element's location |
| `counter()` | Access and update document counters |
| `state()` | Maintain document-dependent state |
| `metadata()` | Attach invisible, queryable information |

### 9.1 A custom table of contents

```typst
#context {
  for item in query(heading.where(level: 1)) {
    [
      #item.body
      #h(1fr)
      #item.location().page()
      #linebreak()
    ]
  }
}
```

The script queries headings and constructs a new presentation incorporating their resolved page locations. Queries operate on locatable elements, not indiscriminately on every internal box or glyph.

### 9.2 Running headers

A running header can be expressed in terms of the document's preceding headings rather than as an imperative callback that maintains a current chapter variable.

```typst
#set page(
  header: context {
    let chapters = query(
      heading.where(level: 1).before(here())
    )

    if chapters.len() > 0 {
      align(right, chapters.last().body)
    }
  },
)
```

The desired chapter-selection behavior on the first page of a chapter requires additional policy: a heading in the body of the current page may occur after the header's location. The example illustrates the query-based approach, not a fully specified running-header algorithm.

The underlying architectural insight is that an extension can express a relationship with document structure rather than manually managing a sequence of stateful callbacks.

See [Introspection](https://typst.app/docs/reference/introspection/), [Query](https://typst.app/docs/reference/introspection/query/), and [Location](https://typst.app/docs/reference/introspection/location/).

## 10. Document-ordered state

Typst does not allow ordinary functions to mutate captured outer variables as a general mechanism for persistent state. Instead, it offers a document-specific state abstraction.

```typst
#let chapter = state("chapter", "Preface")

#chapter.update("Introduction")

Current chapter: #context chapter.get()

#chapter.update("Architecture")

Current chapter: #context chapter.get()
```

The crucial difference from an ordinary mutable variable is that `update()` returns invisible content representing a state transition. The update takes effect at the location where that content is inserted into the document, rather than at the point where the expression was evaluated.

```typst
#let transition = chapter.update("Appendix")
```

Constructing `transition` alone does not update the document state. Inserting it as content does:

```typst
#transition
```

Updates may also be expressed as functions of the preceding state:

```typst
#let score = state("score", 0)

#score.update(old => old + 10)
#score.update(old => old * 2)
```

The following diagram illustrates the relationship between state transitions and their document locations.

```mermaid
flowchart TD
    A[Preface content] --> B["update(Introduction)"]
    B --> C[Chapter body]
    C --> D["update(Architecture)"]
    D --> E[Chapter body]
    A -.-> S1["State: Preface"]
    B -.-> S2["State: Introduction"]
    C -.-> S2
    D -.-> S3["State: Architecture"]
    E -.-> S3
```

This mechanism separates the order of language evaluation from document semantics. Content can be constructed early, composed, and inserted elsewhere without ordinary script execution order determining its state transitions.

This is particularly valuable in a typesetting architecture that supports deferred placement, speculative layout, backtracking, and iterative resolution of document dependencies. State is tied to document locations, making recomputation conceptually different from replaying imperative mutations against a shared global environment.

See [State](https://typst.app/docs/reference/introspection/state/) and [Counter](https://typst.app/docs/reference/introspection/counter/).

## 11. Compiler architecture: evaluation, realization, and layout

The official [compiler architecture document](https://github.com/typst/typst/blob/main/docs/dev/architecture.md) describes the pipeline in terms of parsing, evaluation, layout, and export. Realization occurs within the layout process rather than as an entirely independent, completed preprocessing pass.

The following diagram summarizes the paged-output path. It is a conceptual view, not an exact Rust call graph.

```mermaid
flowchart TD
    A["Typst source: markup, code, math"] --> B[Parsing]
    B --> C[Syntax tree]
    C --> D[Evaluation]
    D --> E[Abstract content and styles]
    E --> F
    subgraph L[Iterative layout phase]
      F["Realization: show rules, contextual evaluation"] --> G["Native layout: shaping, line breaking, pagination"]
      G --> H["Introspection: locations, counters, state"]
      H -->|Feedback until stable or iteration limit| F
    end
    G --> I[Positioned page frames]
    I --> J["Export: PDF, SVG, PNG"]
```

### 11.1 Realization

Realization bridges abstract semantic content and the representations needed by the native layout engine.

A heading, for example, initially exists as a semantic element. Applicable show rules are evaluated during realization, potentially producing a new composition of content. The resulting content must itself be realized as necessary.

Realization can proceed lazily and recursively. Layout and realization are interleaved rather than strictly sequential: preparing a container for layout does not necessarily mean fully realizing every descendant in advance.

Native layout functions receive available regions and construct frames that describe the occupied geometry and positioned content. This allows physical layout decisions to remain the responsibility of the engine, while user functions control semantic transformations and contextual construction at defined boundaries.

### 11.2 Iteration and fixed-point dependencies

Some document features create circular dependencies between generated content and its eventual placement.

A table of contents is a simple example:

1. The table of contents depends on the page numbers of headings.
2. The table of contents consumes space in the document.
3. Its size may therefore affect the page numbers it displays.

Typst resolves such dependencies by iterating layout with feedback from document introspection. It attempts to reach a stable result and bounds the number of attempts. Its documentation describes a warning when layout does not converge within five attempts.

This can be understood as a fixed-point computation over layout and the contextual information derived from it. It is not a guarantee of convergence for arbitrary user-defined dependencies.

Typst uses [Comemo](https://github.com/typst/comemo), a memoization framework, to support efficient incremental computation. Tracking dependencies and reusing previous computations help avoid unnecessary work during recompilation and repeated layout.

The language's restrictions on arbitrary side effects and its document-specific state mechanisms are closely aligned with this architecture. Hidden mutations would make memoization, dependency tracking, and repeatable layout substantially more difficult.

## 12. Binding native Rust types to the language

Typst's implementation uses Rust procedural macros to expose native functionality to its own language. This is especially relevant to the earlier discussion of automated bindings between a native application and a scripting environment.

The major crates relevant to this architecture include:

| Crate | Responsibility |
| --- | --- |
| `typst-syntax` | Parsing and syntax trees |
| `typst-eval` | Language evaluation |
| `typst-library` | Native types, elements, and standard library |
| `typst-macros` | Procedural macros and generated binding infrastructure |
| `typst-realize` | Content realization |
| `typst-layout` | Native layout engine |
| `typst-pdf` | PDF export |
| `typst-html` | HTML export |

### 12.1 Native element declarations

The native heading implementation provides a useful example. The following is a deliberately abbreviated illustration based on the Rust source, not a complete or independently compilable declaration.

```rust
#[elem(
    since = "forever",
    Locatable,
    Tagged,
    Synthesize,
    Count,
    ShowSet,
    LocalName,
    Refable,
    Outlinable
)]
pub struct HeadingElem {
    // Additional fields and annotations omitted.
    pub level: Smart<NonZeroUsize>,

    #[required]
    pub body: Content,
}
```

Source: [heading.rs](https://github.com/typst/typst/blob/main/crates/typst-library/src/model/heading.rs).

The `#[elem]` procedural macro generates much of the infrastructure required to expose the type as a native element function. It also integrates the element's fields with the language's value and styling mechanisms.

The declared capabilities, together with the corresponding Rust implementations, determine the element's participation in the document lifecycle.

| Capability | Responsibility |
| --- | --- |
| `Locatable` | Document location and introspection |
| `Synthesize` | Derivation of additional element information |
| `Count` | Counter participation |
| `ShowSet` | Default styling |
| `Refable` | Cross-referencing |
| `Outlinable` | Inclusion in outlines |

The script-facing API is consequently compact:

```typst
#heading(level: 1)[Introduction]
```

The significant architectural point is that native bindings do not merely expose fields and methods. They also express how the type participates in the processing protocol of the application.

This distinguishes mechanically generated interoperability from the semantic integration of a native type into a domain-specific processing system.

For implementation details, see the [typst-macros crate](https://github.com/typst/typst/tree/main/crates/typst-macros) and the [typst-library crate](https://github.com/typst/typst/tree/main/crates/typst-library).

## 13. Limits of user-defined elements and access to engine internals

Ordinary Typst functions can construct arbitrarily sophisticated combinations of native elements.

```typst
#let theorem(title, body) = block(
  stroke: 0.5pt,
  inset: 10pt,
)[
  *Theorem: #title*

  #body
]
```

However, `theorem` is not automatically a new native element type. An ordinary function does not acquire the element identity and capability declarations necessary to participate in all the same mechanisms as `heading`, `figure`, or `table`.

In particular, an ordinary function cannot generally be used as if it were a native element selector in a show rule:

```typst
// Not a valid general mechanism for user-defined element types:
// #show theorem: ...
```

Users can approximate some of the required behavior through labels, metadata, counters, state, and configurable wrapper functions. Genuine user-defined types integrated with set and show rules have been identified as a future direction in Typst's [roadmap](https://typst.app/roadmap/).

This yields a useful distinction between the forms of extensibility available through the public scripting API.

| Extension capability | Public Typst scripting interface |
| --- | --- |
| Compose existing elements | Yes |
| Transform existing elements | Yes |
| Define reusable high-level document abstractions | Yes |
| Define custom counters and document state | Yes |
| Select representation based on available space | Yes, within layout container constraints |
| Measure candidate content | Yes |
| Introduce genuine native element types | Not generally |
| Implement an arbitrary native layout protocol | No general public interface |
| Replace the paragraph line-breaking engine | No general public interface |
| Directly manipulate shaped glyph lists | No general public interface |
| Intercept the final ordered paint operations | No general public interface |

Typst is therefore highly extensible at the level of content, composition, styling, and contextual layout decisions. Its native typesetting algorithms remain substantially encapsulated.

The distinction matters when comparing different typesetting systems: an application may choose to expose extension points deeper in its own processing pipeline than Typst does, without adopting Typst's complete language or document model.

## 14. WebAssembly plugins

Typst supports a separate extension mechanism for operations that are inconvenient or computationally expensive to implement in its own language.

A compiled WebAssembly plugin can be loaded and imported:

```typst
#import plugin("algorithm.wasm"): compute
```

Plugin functions communicate with Typst using byte buffers. Arguments and results requiring structured representations must be encoded and decoded according to an agreed protocol, such as a serialized data representation.

```mermaid
flowchart TD
    A[Typst function] <--> B[Serialization and deserialization]
    B <-->|Byte buffers| C[WebAssembly runtime]
    C <--> D["Compiled plugin: Rust, C, or other WASM-compatible language"]
```

Plugins do not receive direct references to native Typst content, layout frames, font objects, or glyph lists. Their protocol is intentionally limited.

Plugin functions are expected to behave as pure functions with respect to their inputs and plugin state, so results can be cached and execution can be independent. A specialized transition facility permits controlled derivation of plugin state, for example to amortize initialization work.

This mechanism is suitable for numerical algorithms, data processing, diagram calculations, and other specialized computation. It is not a general hook for replacing or intervening in the native pagination or shaping engine.

See [Plugin](https://typst.app/docs/reference/foundations/plugin/).

## 15. Real-world examples of extensibility

Typst's ecosystem demonstrates how much can be achieved through composition, show rules, contextual functions, and native measurement services without exposing the entire internal typesetting engine.

| Package | Application | Architectural significance |
| --- | --- | --- |
| [CeTZ](https://typst.app/universe/package/cetz/) | General-purpose drawing and scientific diagrams | High-level geometric abstractions built from available drawing and content primitives |
| [Fletcher](https://typst.app/universe/package/fletcher/) | Node-and-edge diagrams and mathematical diagrams | Composition of reusable geometric and diagram-layout facilities, built on CeTZ |
| [Codly](https://typst.app/universe/package/codly/) | Code listings, line numbers, annotations, and formatting | Interception and customization of code blocks using Typst's language-level extension mechanisms |

These are examples of application-level extensibility, not evidence that arbitrary native layout algorithms can be replaced through Typst scripts.

## 16. Five levels of extensibility

The public facilities can be organized into five conceptual categories. These are an analytical classification, not official names for five separate Typst subsystems.

| Level | Mechanism | Role |
| --- | --- | --- |
| 1. Configuration | Set rules and element properties | Declarative customization of existing content |
| 2. Composition | Functions producing structured content | Reusable document abstractions and templates |
| 3. Transformation | Selectors and show rules | Interception and transformation of semantic elements |
| 4. Contextual computation | Layout, measurement, queries, counters, state | Controlled interaction with layout-dependent information |
| 5. External computation | WebAssembly plugins | Specialized algorithms over serialized data |

```mermaid
flowchart TD
    A["Configuration: set rules"]
    B["Composition: content functions"]
    C["Transformation: show rules"]
    D["Contextual computation: layout, measure, introspection"]
    W["External computation: WASM"]
    E[Abstract content and styles]
    F[Native realization and layout]
    G[Positioned frames and export]
    A --> E
    B --> E
    C --> F
    D <--> F
    W <--> B
    E --> F
    F --> G
```

The layers are not necessarily executed in this numerical order. For example, a show rule can call an ordinary content-producing function, which in turn constructs contextual content or invokes a plugin. The diagram expresses responsibilities and dependencies, not strict temporal ordering.

The native engine retains control over the principal algorithms for shaping, line breaking, region layout, pagination, and rendering.

## 17. Architectural findings relevant to another typesetting system

The most transferable concepts are independent of Typst's concrete syntax. They arise from the domain model, processing stages, and contracts between native code and user-defined computation.

### 17.1 First-class content

Represent structured document fragments as values that can be constructed, inspected, passed to functions, and composed independently of their physical placement.

**Rationale:** Content construction should not prematurely commit to geometric layout. Reusable templates and transformations can operate on semantic structures.

### 17.2 Realization

Distinguish semantic content from the structures required by physical layout. Permit transformations and contextual construction at explicitly defined points in the transition between them.

**Rationale:** A semantic element is not necessarily identical to its visual representation. An intermediate realization mechanism permits flexible customization while preserving the responsibilities of the native layout algorithms.

### 17.3 Transformational rules

Provide a mechanism to select semantic elements and apply scoped transformations that return new structured content.

**Rationale:** Style overrides alone cannot express arbitrary changes in content structure. Transformation rules complement declarative styling without requiring unconstrained access to engine internals.

### 17.4 Deferred evaluation

Represent computations that cannot yet be performed as deferred objects, evaluated only when the necessary style, location, or layout context is available.

**Rationale:** Many typographic values depend on information that is not available during initial document evaluation. Explicit deferral prevents premature resolution and makes contextual dependencies visible.

### 17.5 Document introspection

Expose a deliberately designed query interface for semantic elements, document locations, counters, and other resolved document information.

**Rationale:** Relationships such as running headers and cross-references can often be expressed more robustly through document queries than through persistent imperative callbacks.

### 17.6 Document-ordered state and iterative computation

Associate state transitions with document content or locations, rather than relying solely on mutations performed in interpreter execution order. Recognize and manage dependencies that require repeated layout.

**Rationale:** Speculative layout, backtracking, deferred placement, and repeated evaluation need well-defined state lifetimes. Document-ordered transitions and bounded fixed-point computation provide a coherent model for these cases.

### 17.7 Native capability declarations

Use native binding declarations that express both the script-facing API and the type's participation in the processing lifecycle.

**Rationale:** Mechanical field and method exposure is necessary but insufficient for semantic integration. Explicit capabilities can describe whether a native element is locatable, countable, referenceable, or subject to specific processing rules.

### 17.8 Deliberate extension boundaries

Expose enough functionality to support meaningful customization, but distinguish between semantic composition, layout-dependent decisions, and changes to native engine algorithms.

**Rationale:** Encapsulating computationally intensive or invariant-sensitive internals can simplify performance optimization, reproducibility, caching, and correctness. Conversely, deeper extension points may be justified where a system explicitly aims to make such operations programmable.

### 17.9 Deferred comparison

These findings do not constitute a proposal to replace an existing HTML/CSS-based architecture with Typst. Nor do they require building a new programming language. The next stage is to examine which of these concepts can be implemented with Starlark and a native Go domain model, and which depend on choices specific to Typst.

The relevant comparison will be architectural rather than primarily syntactic: content representation, scope, evaluation timing, contextual information, state, capabilities, binding infrastructure, and the placement of extension boundaries in the existing pipeline.

## 18. References and further reading

### Language and public API

- [Typst syntax](https://typst.app/docs/reference/syntax/)
- [Scripting](https://typst.app/docs/reference/scripting/)
- [Content](https://typst.app/docs/reference/foundations/content/)
- [Function](https://typst.app/docs/reference/foundations/function/)
- [Length](https://typst.app/docs/reference/layout/length/)
- [Styling](https://typst.app/docs/reference/styling/)
- [Context](https://typst.app/docs/reference/context/)
- [Layout](https://typst.app/docs/reference/layout/layout/)
- [Measure](https://typst.app/docs/reference/layout/measure/)
- [Introspection](https://typst.app/docs/reference/introspection/)
- [Query](https://typst.app/docs/reference/introspection/query/)
- [Location](https://typst.app/docs/reference/introspection/location/)
- [State](https://typst.app/docs/reference/introspection/state/)
- [Counter](https://typst.app/docs/reference/introspection/counter/)
- [Plugin](https://typst.app/docs/reference/foundations/plugin/)
- [Roadmap](https://typst.app/roadmap/)

### Native implementation

- [Typst source repository](https://github.com/typst/typst)
- [Compiler architecture](https://github.com/typst/typst/blob/main/docs/dev/architecture.md)
- [Native heading element](https://github.com/typst/typst/blob/main/crates/typst-library/src/model/heading.rs)
- [Procedural macros](https://github.com/typst/typst/tree/main/crates/typst-macros)
- [Native library](https://github.com/typst/typst/tree/main/crates/typst-library)
- [Comemo](https://github.com/typst/comemo)

### Extension packages

- [Typst Universe](https://typst.app/universe/)
- [CeTZ](https://typst.app/universe/package/cetz/)
- [Fletcher](https://typst.app/universe/package/fletcher/)
- [Codly](https://typst.app/universe/package/codly/)

---

**Scope and verification note:** This is a standalone consolidation of the preceding research and discussion, not a fresh audit of a pinned Typst release. The examples illustrate the mechanisms and have not been independently compiled or executed for this document. Internal Rust declarations are abbreviated; crate structure and public API behavior may evolve. The diagrams are explanatory abstractions supplied as Mermaid source or plain text so that this reference is self-contained and does not require separate image assets.
