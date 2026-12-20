I am thinking of introducing a small set of **composition operations on logical content**, analogous to the composition operations we already have for finished boxes.

We currently have operations such as:

```go
compose.HBox(a, b, c)
compose.VBox(a, b, c)
compose.Compose(placements)
```

These take finished boxes and produce a new finished box.

I would like to explore corresponding operations such as:

```go
compose.Sequence(a, b, c)
compose.Keep(a, b, c)
```

These would take `Content` values and produce a new `Content` value. No physical layout would take place during composition.

Let me illustrate what I mean.

## 1. The admonition as a composition of content

Suppose our document contains the following HTML.

```html
<section data-tyse="admonition"
         class="warning"
         data-title="Warning">

    <p>Save a copy of the original catalogue.</p>

    <p>Verify that the backup can be opened.</p>

    <p>Store the backup on a separate device.</p>

</section>
```

After preparation, the extension receives the three authored paragraphs as individual `Content` values.

```text
P1 : Content
P2 : Content
P3 : Content
```

The extension uses a text preparation service to generate a heading.

```text
H  : Content       "Warning"
```

We now have four independent pieces of prepared material. None has been assigned a final width or height.

The extension would compose them logically.

```go
opening := compose.Keep(H, P1)

warning := compose.Sequence(opening, P2, P3)
```

I am omitting error handling here to emphasize the idea. Both operations are hypothetical.

The result would have the following structure.

```text
warning : Content
│
└── Sequence
    │
    ├── Keep
    │   ├── H  : Content
    │   └── P1 : Content
    │
    ├── P2 : Content
    │
    └── P3 : Content
```

The extension returns `warning` to the typesetting engine.

The engine now knows everything it needs to know about the desired organization of the warning, while retaining responsibility for its physical layout.

## 2. What would the extension implementation look like?

We already have an excellent starting point in [compose/hooks.go](/Users/npi/prg/go/tyse-api/compose/hooks.go).

```go
type ProduceRequest struct {
    Context    context.Context
    Inputs     []Content
    Parameters map[string]string
    Services   PreparationServices
}
```

And we already have a `ContentProducer` interface.

```go
type ContentProducer interface {
    Produce(ProduceRequest) (Content, error)
}
```

This is quite close to what we need!

An admonition extension might eventually look something like the following, assuming we extend the preparation services with the proposed composition operations.

```go
func (a Admonition) Produce(
    r compose.ProduceRequest,
) (compose.Content, error) {

    if len(r.Inputs) == 0 {
        return compose.Content{}, errors.New(
            "admonition requires body content",
        )
    }

    // Prepare the generated heading.
    heading, err := r.Services.PrepareText(compose.TextRequest{
        Text:   r.Parameters["title"],
        Style:  a.HeadingStyle,
        Origin: compose.GeneratedOrigin{Name: "admonition-heading"},
    })
    if err != nil {
        return compose.Content{}, err
    }

    // Keep the heading with the first paragraph.
    opening, err := r.Services.Keep(heading, r.Inputs[0])
    if err != nil {
        return compose.Content{}, err
    }

    // Append the remaining paragraphs.
    children := append(
        []compose.Content{opening},
        r.Inputs[1:]...,
    )

    return r.Services.Sequence(children...)
}
```

Notice what the extension author does **not** have to deal with.

- Frame dimensions.
- Line breaking.
- Paragraph heights.
- Page breaks.
- Continuation checkpoints.
- Drawing operations.
- PDF generation.

The extension expresses a typesetting intention through composition.

I have deliberately placed the hypothetical `Keep` and `Sequence` operations on the supplied services in this example. This would give us an opportunity to validate that all participating content values belong to the invocation and that the resulting composition is admissible.

Whether they should ultimately be service methods or package-level constructors deserves further consideration.

## 3. What happens during pagination?

Suppose the current frame has 50 px of remaining height.

At the current width, the heading and first paragraph require the following space.

```text
H       24 px
P1      48 px
       ──────
        72 px
```

The opening cannot fit. Because the extension declared a keep, the fitter cannot offer a break between H and P1 or within either paragraph.

The entire opening is deferred.

In the next frame, there might be sufficient space for H, P1 and part of P2.

```text
Frame 1                  Frame 2                 Frame 3

┌──────────────────┐    ┌──────────────────┐    ┌──────────────────┐
│ Previous text    │    │ ┌──────────────┐ │    │ │ P2 continued │ │
│ Previous text    │    │ │ Warning      │ │    │ │              │ │
│ Previous text    │    │ │              │ │    │ │ P3           │ │
│                  │    │ │ P1           │ │    │ └──────────────┘ │
│                  │    │ │              │ │    │                  │
│                  │    │ │ P2 begins    │ │    │ Following text   │
└──────────────────┘    └──────────────────┘    └──────────────────┘
```

After selecting the fragment in frame 2, the logical remainder would look like this.

```text
warning.Rest : Content
│
└── Sequence
    ├── P2.Rest : Content
    └── P3      : Content
```

Here `Rest` is conceptual shorthand for the existing `Selection.Rest()` mechanism.

The exact continuation inside P2 would survive. If frame 3 has a different width, the remaining material could reflow accordingly.

The heading would neither be generated again nor repeated.

This is precisely the behavior we have already established for structured generated paragraphs. We would generalize it to compositions of existing prepared content.

## 4. How would this differ from a `VBox`?

I think this distinction is particularly important.

| | `Sequence` | `VBox` |
|---|---|---|
| Input | Prepared `Content` | Finished `Box` |
| Output | `Content` | `Box` |
| Width determined | During subsequent layout | Already determined |
| Height determined | During subsequent layout | Already determined |
| Paragraph line breaks | Deferred | Established |
| Reflow at another width | Possible | No |
| Fragmentation | According to content structure | According to declared geometric cuts |
| Can be nested | Yes | Yes |

We could express the relationship conceptually as follows.

```text
     Content A    Content B    Content C
          │            │            │
          └────────────┼────────────┘
                       │
                   Sequence
                       │
                       ▼
                    Content
                       │
                 Layout / Fill
                       │
                       ▼
                      Box
```

Whereas our existing geometric composition works like this.

```text
     Content A    Content B    Content C
          │            │            │
        Layout       Layout       Layout
          │            │            │
          ▼            ▼            ▼
        Box A        Box B        Box C
          │            │            │
          └────────────┼────────────┘
                       │
                     VBox
                       │
                       ▼
                      Box
```

Both are valuable operations. The extension author chooses when to commit to geometry.

## 5. What would a composed `Content` actually contain?

Our existing [Content implementation](/Users/npi/prg/go/tyse-api/compose/content.go) already accommodates several kinds of material and even contains a provision for logical children.

```go
type Content struct {
    data *contentData
}
```

Among the existing private fields of `contentData` we find:

```go
block    content.Block
logical  []Content
prepared content.PreparedSnapshot
root     content.Box
```

We could investigate extending this representation to accommodate a further kind of content.

Conceptually:

```text
Content
│
├── Native prepared content
│   ├── Document subtree
│   └── Paragraph
│
├── Custom content
│   ├── Fixed box
│   ├── Responsive container
│   └── Table
│
└── Logical composition       ← new
    ├── Sequence of Content values
    └── Break constraints
```

The logical composition would retain references to its constituent material. It could also contain information about permitted or prohibited breaks.

For our example, a flat internal representation might even be sufficient.

```text
Children:  [ H, P1, P2, P3 ]

Keeps:     [ 0..2 )
```

This is very similar to the representation already used by `content.Structure` and `layout.ParagraphKeep`.

The public API could allow nested compositions while the engine normalizes suitable combinations into a simpler internal representation.

## 6. Where is the architectural difficulty?

The construction of a composition is relatively straightforward. Integrating it into ordinary document pagination is the challenging part.

I see three issues in particular.

### A. Preparation ownership

The authored paragraphs belong to the document preparation. The generated heading might belong to a separate text preparation service.

Currently, an ordinary prepared `Content` is associated with a particular preparation identity and session.

A composed value could span multiple preparations.

We would need to decide whether to support such compositions directly or arrange for the generated heading to participate in the document's own preparation. I would investigate the latter possibility first, provided we can preserve a convenient extension API.

### B. Integration with the structural fitter

Our current structural fitter operates on an immutable structural program derived from a normalized document tree.

A mere slice of `Content` values cannot currently participate in that program.

We would need an engine-supported representation of logical composition that allows the structural fitter to enumerate legal break alternatives and construct exact continuations.

I would strongly prefer reusing the existing fitting machinery here. Implementing a second pagination algorithm inside `tyse-api` would undermine much of our previous architectural work.

### C. Source ownership

When the extension returns its composition, the engine must establish that the authored paragraphs have been accounted for exactly once.

For our admonition:

```text
Input claims:       P1, P2, P3

Generated claims:   H

Output claims:      H, P1, P2, P3
```

The original paragraphs must retain their identities, CSS styling and source associations. The enclosing section must retain responsibility for its own CSS decoration.

The existing validation mechanisms for container formatter results provide a useful precedent.

## 7. Could we take this further?

Eventually, I could imagine a small vocabulary of logical composition operations.

| Hypothetical operation | Purpose |
|---|---|
| `Sequence(a, b, c)` | Arrange content consecutively in reading order |
| `Keep(a, b)` | Require the complete group to fit together |
| `KeepWithNext(a, b)` | Keep a heading with at least the opening portion of the following material |
| `SpaceBefore(c, distance)` | Introduce logical spacing before material |
| `PageBreak()` | Declare a forced break |
| `Container(formatter, children...)` | Defer a custom geometric arrangement until layout |

These are possibilities, not a proposed implementation list. I would start with `Sequence` and `Keep` alone.

There is an interesting connection with Typst here. Such an API would allow extensions to construct increasingly sophisticated typesetting structures through composition of existing elements, while the underlying engine retains control over physical realization.

## 8. My recommendation

I would now distinguish three fundamental operations available to extension authors.

```text
1. Content composition

   Content × Content → Content


2. Physical realization

   Content × Constraints → Box


3. Geometric composition

   Box × Box → Box
```

We already have substantial support for operations 2 and 3. Operation 1 is the one I would like to investigate next.

Our **admonition** would be the guiding example for logical content composition.

Our **columns formatter** would be the guiding example for physical realization and geometric composition.

And eventually, our most interesting integration test might be an admonition placed inside a column, demonstrating that these operations can be combined naturally and recursively.

What I particularly like about this direction is that `Content` remains the central abstraction we originally intended it to be. We would enrich its compositional capabilities while preserving the distinction between prepared material and finished geometry.
