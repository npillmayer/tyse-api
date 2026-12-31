# Showcase inputs

[Run the Go tests](../../README.md#run-the-go-showcases) from the module
root. [TestShowcaseInputs](../../showcase_inputs_test.go) loads the
[guide template](pages.html), applies [content CSS](content.css) to
each document and runs the [showcase client](../../showcase_document_test.go)
through declaration, preparation, binding and pagination. After closing
the bindings and session it checks pages, glyph counts and formatter
placements. Ordinary flow can paint the same number of glyphs as a
formatter while placing them at different coordinates.

| Document | What to look for |
| --- | --- |
| [Ordinary](ordinary.html) | The unmarked starting point |
| [Admonition](admonition.html) | Heading text on a section |
| [Columns](columns.html) | Two children with a gap |
| [Combined](combined.html) | A warning directly inside a panel |
| [Article](article.html) | Standalone and nested calls under ordinary wrappers |
| [Labelled](labelled.html) | Two labels of different widths |

The [layout tests](../../README.md#run-the-go-showcases) use controlled
inputs and read the fonts directly. The [example mapping](fonts.yaml)
shows how the regular and bold files can be named for a manual comparison.
Font binaries are external. TySE renders these documents as ordinary HTML.
