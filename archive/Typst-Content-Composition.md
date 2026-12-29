**Composition is arguably the central operation of Typst's content model.** Nearly all document-producing functions accept content values, return content values, or both.

However, there is an interesting asymmetry: Typst provides extensive mechanisms for **constructing and composing content**, but relatively few mechanisms for deconstructing and modifying existing content.

## **1. Fundamental composition operators**

At the language level, content supports concatenation and repetition.

```
#let a = [Some *important* text.]
#let b = [Some _additional_ text.]

#let c = a + [ ] + b
#let d = a * 3

#c
```

The concatenation preserves the structure and formatting of both operands. It does not convert them into strings.

| Operation               | Meaning                              |
| ----------------------- | ------------------------------------ |
| `[]`                    | Empty content                        |
| `[some markup]`         | Construct content                    |
| `a + b`                 | Concatenate content                  |
| `a * n`                 | Repeat content                       |
| `items.join()`          | Compose an array of content values   |
| `items.join(separator)` | Compose with interspersed separators |

Strings and `none` can also be supplied where content is expected.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://typst.app\&sz=32)

Typst Documentation



Conceptually, content with concatenation forms a **monoid**: an associative composition operation with an empty content value as its identity.

This is already quite an attractive basis for a document-processing API.

## **2. Implicit composition**

One particularly elegant feature of Typst is that expressions within code blocks automatically compose their results.

```
#let chapter(title, body) = {
  heading(level: 1, title)
  body
  line(length: 100%)
}
```

There is no explicit concatenation or accumulation here.

The three expressions produce content values, and Typst combines them into a single content value returned by the function.

Loops work similarly:

```
#let chapters(titles) = {
  for title in titles {
    heading(level: 1, title)
    [Introduction to #title.]
    parbreak()
  }
}
```

This implicit composition is part of the evaluation semantics of the language itself.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://typst.app\&sz=32)

Typst Documentation



It makes Typst particularly well suited to generating document structures.

## **3. Structural composition functions**

Beyond simple concatenation, Typst provides a large vocabulary of native content constructors.

| Function    | Composition semantics                         |
| ----------- | --------------------------------------------- |
| `par()`     | Paragraph                                     |
| `block()`   | Block-level container                         |
| `box()`     | Inline-level container                        |
| `stack()`   | Sequential horizontal or vertical arrangement |
| `grid()`    | Two-dimensional arrangement                   |
| `table()`   | Semantically structured tabular content       |
| `columns()` | Flow through multiple columns                 |
| `align()`   | Alignment within available space              |
| `place()`   | Positioning relative to a container           |
| `pad()`     | Surround content with additional space        |
| `figure()`  | Figure with caption and reference semantics   |
| `page()`    | Page-level container                          |
| `repeat()`  | Repeat material to fill available space       |

All these functions produce abstract content rather than immediately returning physically laid-out material.

### **Sequential composition**

```
#let a = rect(width: 20mm, height: 15mm)
#let b = rect(width: 30mm, height: 25mm)
#let c = rect(width: 15mm, height: 10mm)

#stack(dir: ltr, spacing: 5mm, a, b, c)

#stack(dir: ttb, spacing: 5mm, a, b, c)
```

Horizontal stack

Vertical stack

These operations are somewhat reminiscent of TeX's horizontal and vertical lists, although they operate at a higher level of abstraction.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://typst.app\&sz=32)

Typst Documentation



### **Spatial composition**

```
#let two-panel(left, right) = grid(
  columns: (2fr, 1fr),
  gutter: 5mm,
  left,
  right,
)

#two-panel(
  [Main article content],
  [Supplementary information],
)
```

Grid with independently supplied content and a 2:1 column ratio.

The script describes spatial relationships, while the actual dimensions and positions are resolved during layout.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://typst.app\&sz=32)

Typst Documentation



## **4. Composition through higher-order functions**

Since content is a first-class value, ordinary functional programming patterns work naturally.

```
#let decorate(body) = block(
  inset: 5mm,
  stroke: 0.5pt,
  body,
)

#let paragraphs = (
  [First paragraph.],
  [Second paragraph.],
  [Third paragraph.],
)

#paragraphs.map(decorate).join(v(5mm))
```

One can also write higher-order layout functions:

```
#let compose(items, decorator, layout-fn) = {
  let decorated = items.map(decorator)
  layout-fn(..decorated)
}
```

This is quite powerful. The three aspects of the operation are independently configurable:

- The source content.
- The transformation of each content item.
- The spatial arrangement of the resulting items.

There is nothing special about such a function from the perspective of the language. It is ordinary functional composition.

## **5. The actual methods of the&#x20;**`content`**&#x20;type**

Interestingly, the native `content` type itself has only **five documented methods**.

| Method                    | Return type          | Purpose                                          |
| ------------------------- | -------------------- | ------------------------------------------------ |
| `func()`                  | `function`           | Identify the element constructor                 |
| `has(field)`              | `bool`               | Test whether a field exists                      |
| `at(field, default: ...)` | `any`                | Access a field by name                           |
| `fields()`                | `dictionary`         | Inspect an element's fields                      |
| `location()`              | `location` or `none` | Retrieve available document location information |

Additionally, fields may be accessed using dot notation.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://typst.app\&sz=32)

Typst Documentation



For example:

```
#let node = heading(level: 2)[Architecture]

#node.func() == heading   // true
#node.level              // 2
#node.body               // [Architecture]
#node.has("body")        // true
#node.fields()
```

The `func()` method is particularly interesting. It returns the actual element-construction function, not merely a string identifying the type.

Conceptually:

In object-oriented terms, the content value is a heterogeneous, inspectable element with a constructor identity.

## **6. Can content be decomposed?**

To some extent, yes.

Concatenated content may be represented as a sequence element containing a `children` array.

```
#let fragment = [Hello *world*!]

#repr(fragment)
```

Its logical structure is approximately:

A script can extract the immediate children of a sequence:

```
#let sequence = [].func()

#let children-of(node) = {
  if node.func() == sequence {
    node.children
  } else {
    (node,)
  }
}
```

The result is an array, so it can be filtered, reordered, sliced or transformed and subsequently recomposed using `.join()`.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://forum.typst.app\&sz=32)

Typst Forum



Note that this only handles sequence elements. Other types of elements may have a `body` field or entirely different content-bearing fields.

## **7. A significant limitation: no uniform tree API**

Typst does not provide a general-purpose content tree manipulation API comparable to the DOM.

There are no universal content methods such as these:

```
content.children()
content.parent()
content.descendants()
content.walk(visitor)
content.replace(old, new)
content.with_children(children)
content.split(position)
```

Nor is there a universal mechanism to reconstruct an arbitrary element from its `fields()` dictionary. Different element constructors may require different positional arguments, and some style information is not represented by explicit field values.

This makes generic recursive content transformations surprisingly awkward, a limitation that has also been discussed by Typst users.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://forum.typst.app\&sz=32)

Typst Forum



**Typst is primarily designed for construction and declarative transformation of content, not arbitrary tree surgery.**

## **8. Show rules as an alternative to tree manipulation**

Rather than walking a content tree and modifying every matching node, Typst encourages scoped transformations through show rules.

For instance, suppose we want to transform all emphasized content into small capitals within a fragment.

```
#let transform(body) = {
  show emph: it => smallcaps(it.body)
  body
}
```

The native realization process applies the transformation wherever appropriate within the supplied content.

This is more declarative than writing a recursive tree walker. It also avoids forcing the user script to understand the internal representation of every element.&#x20;

[image](https://www.google.com/s2/favicons?domain=https://typst.app\&sz=32)

Typst Documentation



## **9. Content composition versus layout composition**

I think this is the most important distinction for our discussion of TySE.

### **Abstract content composition**

Typst's public composition operations act predominantly **above the physical layout layer**.

| Operation                                | Supported in user scripts |
| ---------------------------------------- | ------------------------- |
| Concatenate semantic content             | Yes                       |
| Nest content in containers               | Yes                       |
| Describe spatial relationships           | Yes                       |
| Transform semantic elements              | Yes                       |
| Decompose content sequences              | Yes, with limitations     |
| Compose already typeset paragraphs       | No general API            |
| Concatenate physical layout fragments    | No general API            |
| Split content at a typeset line boundary | No general API            |
| Compose positioned glyph runs            | No general API            |

From the perspective of your Khipu abstraction, Typst's `content` operates considerably further upstream than a Khipu. It is not a sequence of typographic items ready for line breaking, but a representation of document material that may still require extensive realization.

## **10. Architectural takeaway**

I would identify three distinct algebras of composition in a typesetting system:

| Layer       | Composable entities             | Typical operations                   |
| ----------- | ------------------------------- | ------------------------------------ |
| Semantic    | Content, document elements      | Concatenate, wrap, transform         |
| Typographic | Knots, Khipus, lines            | Break, concatenate, adjust glue, box |
| Geometric   | Boxes, layout fragments, frames | Stack, translate, align, overlay     |

Typst offers a rich public interface at the **first layer**, and allows scripts to describe many aspects of the third layer indirectly. It largely encapsulates the second layer.

This classification is my own architectural interpretation, not Typst's official terminology. The code examples above are illustrative and have not been independently compiled.

For TySE, it raises an interesting design question: whether to expose one universal `Content` abstraction to user scripts, as Typst does, or to expose several distinct composable types representing different stages of the typesetting pipeline.

I would be inclined to investigate the latter.

### **References**

- [Typst Content API](https://typst.app/docs/reference/foundations/content/?utm_source=chatgpt.com)
- [Scripting reference](https://typst.app/docs/reference/scripting/?utm_source=chatgpt.com)
- [Layout functions](https://typst.app/docs/reference/layout/?utm_source=chatgpt.com)
- [Styling and transformation rules](https://typst.app/docs/reference/styling/?utm_source=chatgpt.com)
- [Discussion: How can I manipulate content values?](https://forum.typst.app/t/how-can-i-manipulate-content-values/1099?utm_source=chatgpt.com)
