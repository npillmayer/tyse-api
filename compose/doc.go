// Package compose measures and fits content, assembles finished boxes and
// lets Go callbacks supply content or arrange it at a given width.
// All dimensions are in CSS pixels.
//
// # Fit one input
//
// [Content] holds the material available for a trial. For a fixed box,
// use [NewBoxContent] and an [Execution] created with an empty
// [ExecutionConfig]. For text, choose the service that owns the preparation.
//
//   - For a document, [NewLayoutService] borrows a matching snapshot,
//     session and fitting backend. Pass a covered block to [NewContent].
//   - For supplied text, [NewTextService] prepares paragraphs on demand.
//     [LayoutService.PrepareText] takes a string and a resolved style.
//     [LayoutService.PrepareGroup] preserves a whole paragraph's mixed
//     styles, paint and source ranges.
//
// Call [Execution.Fill] or [LayoutService.Fill] with the available width,
// height and [MostProgress]. A successful [Selection] can still mean
// nothing fit. Check [Selection.Progress] before placing [Selection.Box].
// Keep [Selection.Rest] for the next trial, possibly at another width.
// If nothing fit, Rest is the original input. A completed input leaves
// a valid remainder whose [Content.Empty] method returns true.
//
// [LayoutService.Intrinsic] reports width bounds. [LayoutService.Layout]
// and [Execution.Layout] complete the input even when the result overflows.
// Use [HBox], [VBox] or [Compose] to place finished boxes intact.
//
// # Choose who supplies the regions
//
// If the caller supplies rectangles, try the same input in each one and
// keep the selected result. For a queue of custom blocks, pass entries from
// [Content.FlowBlock] to package [github.com/npillmayer/tyse-api/flow].
// [NewContainerContent] lets a formatter respond to the width of each trial.
// [NewTableContent] declares cuts in an already laid out table.
//
// For document pagination, bind the content to the HTML block in its
// original reading order. The paginator chooses frames and page breaks.
// For an empty static block, use one of the resolvers in [content.LoadOptions].
//
//   - ResolveBox supplies a fixed box.
//   - ResolveContainer uses [Container.DocumentBlock] for generated
//     paragraphs that reflow together at each width.
//   - ResolveStructure uses [Paragraphs], [KeepTogether] and
//     [content.NewStructure]. The document session prepares the text.
//     It can span frames wherever the groups allow a break.
//
// # Arrange existing document content
//
// Follow [Content.Items] and [Item.Content] from the residual root to the
// whole host, even below ordinary blocks such as main and article. Extract
// all direct block arguments in order from that same host handle.
//
// For a sequence in reading order, [Execution.ProduceInterior] lets a
// producer group the supplied blocks and keep paragraphs together. Prepare
// a heading with [content.PrepareWithPrefixes] before calling the producer.
// Retrieve it with Prefix and keep it with at least the first paragraph.
// Install the resulting binding in pagelayout.PaginationConfig.Interiors.
// The producer execution and layout service may close before page search.
// Keep the document session open for fitting.
//
// For an indivisible spatial arrangement, pass the children to [NewContainer]
// and call [Container.BindInterior] on the host used for extraction. If a
// direct child has a prepared heading, use [Execution.ProduceSequenceChild]
// and place its whole result in the original slot. Set the heading's
// [content.ParagraphPrefix.Parent] to the panel's source for this case.
// Leave Parent zero for a standalone heading. Bind only the enclosing panel
// in Interiors. Bound subtrees may share ancestors but must be disjoint.
//
// Supply the matching [Execution] in pagelayout.PaginationConfig.Containers
// through the last formatter trial. For direct fitting or measurement,
// pass it in [content.FitRequest.Containers] or [content.IntrinsicRequest.Containers].
// Register services for generated text. The document fitter lends access to
// authored children through the callback's services. Leave services using
// the active document session out of [ExecutionConfig.Services].
//
// # Ownership and lifetime
//
// [NewExecution] binds producers, formatters and fragmenters. Use callback
// services synchronously and only during the call. Serialize all access
// to an execution and its shared services and backends, including Close.
//
// [Execution.Close] releases bindings. Close borrowed services separately.
// A document service leaves its session to the host. A text service closes
// the sessions it created. Keep the originating service open to resume
// prepared remainders. A finished [Box] remains usable after closure while
// the caller keeps borrowed rendering resources valid.
package compose
