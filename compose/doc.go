// Package compose lets clients measure, arrange and fill prepared material.
// A [Content] value represents a whole input or its exact remainder. A [Selection]
// pairs a finished [Box] with the unconsumed [Content].
//
// # Choose the input
//
// For a prepared document, use [NewLayoutService] with the matching snapshot,
// session and fitting backend. Pass a covered block to [NewContent]. Inspect
// [Content.Items] and call [Item.Content] to extract a block or paragraph from
// the available material without advancing its parent.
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
// Use [Compose], [HBox] and [VBox] to assemble finished boxes. To place an
// indivisible result between HTML paragraphs, return it from ResolveBox on
// pagelayout/content.LoadOptions for an empty static block in the main flow.
// The document paginator places the wrapper and its finished interior.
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
