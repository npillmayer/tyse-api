// Package compose lets clients measure, arrange and fill prepared material.
// A [Content] value represents a whole input, its exact remainder or a sequence
// of prepared blocks. A [Selection] pairs a finished [Box] with the unconsumed
// [Content].
//
// # Choose the input
//
// For a prepared document, use [NewLayoutService] with the matching snapshot,
// session and fitting backend. Pass a covered block to [NewContent]. Inspect
// [Content.Items] and call [Item.Content] to extract a block or paragraph from
// the available material without advancing its parent.
//
// [Execution.ProduceInterior] and [Execution.ProduceSequenceChild] offer
// a producer three scoped operations.
// Prefix retrieves a heading declared for this host before the producer
// runs. Supply its text and resolved style to content.PrepareWithPrefixes.
// Sequence groups blocks and preserves any keeps. Keep requires all lines
// of its paragraphs to fit together. Include a prepared heading first and
// keep it with at least the first authored paragraph.
//
// A document host can sit below ordinary blocks such as main and article.
// Follow [Content.Items] and [Item.Content] from the residual root and keep
// the whole host. Extract its arguments once from that same handle.
// Leave content.ParagraphPrefix.Parent zero for a standalone warning.
// Set it to the panel's source for a warning in a direct panel slot.
//
// For a sequence in document flow, install the binding from
// [Execution.ProduceInterior] in pagelayout.PaginationConfig.Interiors.
// The producer execution and layout service can close before search.
// Keep the document session open for fitting.
//
// For a direct child of an arrangement host, [Execution.ProduceSequenceChild]
// returns a reusable [Content] value. Extract the child and its paragraphs
// with [Item.Content]. After production, close the execution and use the
// document service to measure, lay out or fill the child independently.
//
// For an indivisible arrangement, pass the host's whole block items to
// [NewContainer]. A child with a prepared heading requires the whole
// result of [Execution.ProduceSequenceChild] in its original slot.
// Call [Container.BindInterior] on the host used for extraction.
// Install the result in pagelayout.PaginationConfig.Interiors and supply
// the matching [Execution] in Containers through the last page trial.
// Document bindings may share ordinary ancestors. Each owns a disjoint
// subtree, so install only the panel for a warning in one of its slots.
// Use the callback's [LayoutServices] for the original children. Leave
// the active document session out of [ExecutionConfig.Services].
//
// For supplied paragraphs use [NewTextService]. [LayoutService.PrepareText]
// takes literal UTF-8 and a resolved style. [LayoutService.PrepareGroup] accepts
// a complete paragraph, preserving mixed styles, paint and source ranges.
//
// # Measure and place
//
// [LayoutService.Intrinsic] reports width bounds. [LayoutService.Layout]
// completes the input and can retain overflow. [LayoutService.Fill] selects
// a physically fitting prefix. Dimensions are CSS pixels. Check
// [Selection.Progress] before placing the box. Resume [Selection.Rest] with
// the same service, optionally at another width.
//
// Use [Compose], [HBox] and [VBox] to place finished boxes intact.
//
// # Place content in a document
//
// Bind an empty static block in the main flow through pagelayout/content.LoadOptions.
// ResolveBox supplies a fixed result. ResolveContainer accepts a declaration
// from [Container.DocumentBlock] for generated paragraphs that wrap to each
// trial width. The paginator keeps either interior together.
//
// For responsive hosts, register the generated text service in [ExecutionConfig].
// Leave out services borrowing the active document session. Pass the execution
// in pagelayout.PaginationConfig.Containers or in each content.FitRequest and
// content.IntrinsicRequest for direct trials on the document fitter.
//
// Use [Paragraphs] and [KeepTogether] to declare groups of unprepared
// paragraphs for pagelayout/content.NewStructure. Return the declaration
// from content.LoadOptions.ResolveStructure. The document session prepares
// these paragraphs alongside HTML text. They can span frames, subject to
// their keeps, without a separate execution or text service.
//
// # Fill caller-supplied regions
//
// For caller-supplied regions, [NewExecution] binds producers, formatters
// and fragmenters for one run. [NewBoxContent],
// [NewContainerContent] and [NewTableContent] admit custom flow entries.
// [Content.FlowBlock] exports an entry for github.com/npillmayer/tyse-api/flow.
//
// # Lifetime
//
// Serialize all use of services and shared backends, including Close. Copies
// share a lifecycle. A document service borrows its session. A text service
// owns the sessions it creates. Close an [Execution] separately from its
// borrowed services. Finished boxes remain usable after closure while the
// caller keeps borrowed rendering resources valid.
package compose
