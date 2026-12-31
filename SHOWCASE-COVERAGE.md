# Coverage for the three showcases

The [migration plan](SHOWCASE-PLAN.md#3-preserve-application-integration)
ran the originals and their successors together in stage 3. Stage 4
removed the three implementations from TySE.
The first column in each table gives the suffix of each baseline
`TestExtension…` name. Names beginning with `TestProbe` belong to TySE.
Other named successors belong to `tyse-api/internal/integration` unless
a row identifies a retained TySE test.

The [test callbacks](../tyse/internal/testcontent/probe.go) have two jobs.
`stamp` keeps a generated prefix and **all** its inputs together. `steps`
lays out whole children one below the other at successive fixed indents.
The private [job helpers](../tyse/internal/typeset/probe_export_test.go)
supply these callbacks to the same selection, capture, pagination and
publication code as the official command. No showcase algorithm runs
inside either callback. The callbacks read `data-stamp` and `data-step`
themselves. The [extension service](extensions/README.md) checks source identity and binding lifetime.

## Extension handling in TySE

These 39 tests cover selection, source handling, binding and the old
layout policies. The [stage 5 migration](doc/EXT-CALL-PLAN.md#stage-5-results)
moved [arguments](extensions/arguments_test.go), [production](extensions/production_test.go)
and [binding](extensions/binding_test.go) tests to `tyse-api/extensions`.
TySE retains [definition checks](../tyse/internal/extensions/definitions_test.go)
and [marker tests](../tyse/internal/extensions/markers_test.go).

| Original tests | Assertions and successors |
| --- | --- |
| `Selection`, `LabelledSelection` | `TestProbeDefinitions`, `TestProbeSelection`, `TestProbePDF` and `TestProbeSingle` cover empty, single, multiple, reordered, unused, duplicate and invalid names. The selection tests check fresh copies, exact spelling, the first error and job isolation. `TestProbeSelectionPermutations` checks order using private names. |
| `Definitions`, `DefinitionDispatch` | `TestProbeDefinitions` checks malformed definitions before selection and checks ordered choices and two different child permissions for the same formatter. `TestFormatterDispatch` checks constructor order, measurement, whole items, layout and closure. `TestProbeIsolationConcurrent` exercises separate jobs. The retired constructor mappings have no remaining callers. |
| `MarkerSelection`, `Markers`, `MarkersLoadScope` | TySE retains checks for the ordinary resolver, repaired attributes, observation failure and a clean next load. `TestExtensionMarkers` and `TestDeclareSlots` exclude hidden and routed siblings. `TestProbeSingle`, `TestProbeFailure` and `TestProbeRenderCapturedProject` cover inert, disabled and unknown markers, source order and independent observations. The sample attribute vocabulary belongs to `TestShowcaseAttributes` and `TestShowcaseDeclarations`. |
| `WrappedScopes`, `WrappedNesting`, `LabelledMarkers`, `Prefixes` | `TestProducedSlots` and `TestProbeDefinitions` check ancestry, repeated hosts, direct permissions and generated text. `TestProbeFailure` locates a bad stamp or offset. `TestShowcaseDeclarations`, `TestAdmonitionPrefixTitle`, `TestAdmonitionPreparedPrefix`, `TestColumnsGap`, `TestColumnsWarningPrefix` and `TestLabelledDeclaration` own element, nesting, whitespace, decoding, inheritance, weight, numeric syntax and arity rules. |
| `Arguments`, `ArgumentsByDefinition`, `ArgumentsParagraphs`, `ArgumentsMixedWarning` | `TestProducedSlots` checks normalized slots, both children, host and prefix identity. `TestProbeDefinitions` distinguishes two definitions with the same callback. `TestAuthoredArguments`, `TestAuthoredMixedContent`, `TestAuthoredExcludedChildren` and `TestAdmonitionParagraphs` retain the styled, empty, hidden and mixed paragraph cases. |
| `ArgumentsRejectPartialBatch`, `ArgumentsIdentity`, `WrappedExtraction`, `WrappedLateFailure` | `TestArgumentIdentity` and `TestWrappedExtraction` check foreign preparations, corrupt batches, cancellation, wrapper indexing and ambiguity. `TestExtractBeforeProduction` catches split ancestry and visible text before any producer runs. |
| `Admonition`, `AdmonitionFailure`, `AdmonitionFill`, `AdmonitionPages` | `TestAdmonitionSequence`, `TestAdmonitionSequenceSecondFailure`, `TestAdmonitionParagraphs`, `TestAdmonitionPageControls`, `TestAdmonitionDelivery` and `TestColumnsWarningStandalone` check the heading, first-paragraph keep, exact fit, suffixes and page cuts. `TestProducerRetry` checks cancellation, typed callback failure, expiry and retry. |
| `Bindings`, `BindingsProducerDispatch`, `BindingsSiblings`, `BindingsWithoutPanels` | `TestFormatterDispatch` distinguishes two producers and verifies measurement and repeated layout without new production. `TestNoFormatter` and `TestTrialError` check the absence of a formatter for ordinary and producer-only documents, reversed registration, the second failure, retry and foreign capabilities. |
| `BindingsFailure`, `BindingsWholeChild`, `BindingsCoverage` | `TestLateBindingFailure`, `TestWholeSlots`, `TestInvalidFormatter` and `TestTrialError` cover late errors, raw child substitution, canceled opening, missing or duplicate callbacks, missing or repeated coverage and successful recovery. `TestColumnsWarningSlots` and `TestColumnsWarningFailures` check the raw, swapped and partial warning handles. |
| `Columns`, `ColumnsOverflow`, `ColumnsArithmetic` | `TestColumnsEqual`, `TestColumnsEqualWidths`, `TestColumnsEqualIntrinsicRounding`, `TestColumnsEqualInputs`, `TestColumnsEqualChildErrors` and `TestColumnsFit` retain exact track and gap arithmetic, bounds, overflow, packing errors and child failures. |
| `LabelledBindings`, `LabelledDispatch`, `LabelledErrors`, `LabelledRetry` | `TestArgumentIdentity`, `TestProbeDefinitions`, `TestFormatterDispatch`, `TestTrialError` and `TestProbeFailure` cover TySE's prepared inputs, capability routing, trial errors, source and retry. `TestLabelledArticle`, `TestLabelledIsolation` and `TestLabelledRetry` retain the 460 to 448 px measurement distinction, equal text in independent occurrences, rejected row, pending host and selected stack. |
| `LabelledPolicy`, `LabelledFormatter` | `TestLabelledPolicy`, `TestLabelledFormatter`, `TestLabelledFormatterInputs`, `TestLabelledFormatterChildErrors` and `TestLabelledFit` check both threshold boundaries, rounding, row and stack geometry, wrapping, overflow, gaps and invalid requests. |

## Renderer and publication in TySE

The 33 renderer tests divide at the point where a selected page is
ready to paint. The API checks the actual layouts and frozen glyphs.
TySE checks the resulting PDF against ordinary HTML, pinned font
programs and independently calculated coordinates. See the
[PDF tests](../tyse/internal/typeset/probe_pdf_test.go),
[failure tests](../tyse/internal/typeset/probe_failure_test.go) and
[isolation tests](../tyse/internal/typeset/probe_isolation_test.go).

| Original tests | Assertions and successors |
| --- | --- |
| `RenderCapturedProject`, `RenderProjectLocation`, `ProjectSnapshot`, `WrappedCapture` | The [four corresponding probe tests](../tyse/internal/typeset/extension_capture_test.go) reuse each assertion about captured selections, moved or removed files, opaque metadata, templates, repeat output, generation, repair and the second marker's location. The captured job also survives clearing the caller's definition list. |
| `RenderCleanup`, `FailureCleanup`, `IsolationFrozen` | The [three corresponding probe tests](../tyse/internal/typeset/pagination_test.go) reuse setup, cancellation and fitter failures, five releases, joined errors, no partial sequences and two frozen shipouts. `TestFormatterDispatch` rejects layout after formatter close while the session is live. |
| `Render`, `RenderSingle`, `PDFControls`, `PDF`, `PDFRejections` | `TestProbePDF`, `TestProbeSingle`, `TestProbeFailure` and `TestProbeRecovery` check both input modes, unused names, complete files and rejected trials. The 400 px trial leaves no glyphs or paint in the 260 px result. `TestAdmonitionPageControls` retains 219, 120/99 and 48/113/58 glyphs at heights 480, 170 and 110 px. `TestColumnsDocumentDelivery` and `TestColumnsWarningDelivery` retain track widths, surrounding text, positions and whole-row retry. |
| `Project`, `WrappedPublication`, `WrappedRecovery` | `TestProbeSingle` checks template CSS, content color, mapped bold and single-face fallback. `TestProbeWrappedPublication` checks reversed content styles, continuous and forced pages, inherited ink, every glyph and each border against authored HTML. `TestProbeFailure` and `TestProbeRecovery` cover a disabled second host, cancellation, preservation and successful replacement. `TestWrappedArticleLayout` and `TestColumnsWarningSearchMixed` cover the standalone and enclosed warnings. |
| `WrappedControls`, `WrappedContinuation`, `WrappedRender`, `WrappedRejections` | Keep the ordinary transparent and decorated article comparisons. `TestWrappedAdmonitionContinuation` compares the generated heading to an authored one, checks the 179/143/20 glyph split, exact resumed lines at both widths and the opening deferred past 152 px. `TestWrappedArticleLayout` checks the real enclosed tracks. `TestProbeWrappedPublication`, `TestProbePDF` and `TestProbeFailure` cover final PDF paint and located failures. |
| `LabelledControls`, `LabelledPDF`, `LabelledPublication`, `LabelledCLI` | `TestLabelledControls`, `TestLabelledExample`, `TestLabelledFormatter` and `TestLabelledRetry` check exact lines, the weight-only switch at 220 px, tall layout and 552 × 93 to 372 × 136 retry. `TestProbeSingle`, `TestProbeWrappedPublication` and `TestProbePDF` verify face selection, cascade order, glyph IDs, baselines, insets, page counts, CLI summaries and file bytes. |
| `Names`, `RenderSelection` | `TestProbeSelection` checks cancellation and basic options before selection, selection before I/O, ordinary missing-file errors, exact request index and separation of the official and private lists. Keep the official list assertion with its actual contents. |
| `Failure`, `LabelledFailure`, `RenderErrors` | `TestProbeSelection` and `TestProbeFailure` cover options, declaration, generated glyphs, extraction, binding, forced stops, formatter errors, short frames, incomplete later spans, cancellation and late paint. Check cause, source, generation, zero result and both destination states at the renderer, publisher and CLI boundaries. |
| `FailureAliases`, `FailureRename` | [The same publication checks](../tyse/internal/typeset/extension_publication_test.go) run with the probes for direct paths, hard links and symlinks to templates, manual inputs and every inventoried file, plus a failed rename and private-file cleanup. |
| `Isolation`, `IsolationConcurrent`, `IsolationLabelledConcurrent` | `TestProbeRecovery` rewrites the same paths and compares retry with a fresh job. `TestProbeIsolationConcurrent` distinguishes simultaneous titles, offsets, failed and disabled jobs, including equal glyph counts and identical input paths. `TestLabelledIsolation` retains the 330 px row or stack decision. |

## Command in TySE

| Original tests | Assertions and successors |
| --- | --- |
| `CLIHelp`, `CLIUsage`, `LabelledCLIUsage` | `TestProbeSelection` checks help, spelling, unsplit commas, first bad request, duplicate, validation order, cancellation and exit codes. The official command covers ordinary usage and alias checks. |
| `CLI`, `WrappedCLI` | `TestProbePDF`, `TestProbeSingle`, `TestProbeWrappedPublication`, `TestProbeFailure` and `TestProbeRecovery` exercise the real CLI parser, both input modes, flag order, status streams, exact file bytes, diagnostics and recovery. The unselected replay also goes through official `cli.Run`. |
| `FailureStatusWriter` | [TestPublicationStatusWriter](../tyse/internal/cli/extension_output_test.go) checks the official command with ordinary content. Failure to report completion returns 1 after the complete file has been published. |

## Stage 4 checks

Eight of the 78 original names remain in the TySE suite for shared
selection, marker, argument and wrapper checks. The tables above map
the layout and delivery assertions across both modules.

| Added check | What it establishes |
| --- | --- |
| [TestNoShippedExtensions](../tyse/internal/cli/extension_test.go) | Help omits `--extension`. Both input modes reject it with exit 2 before opening inputs and preserve the destination. |
| [TestNoAvailableExtensions](../tyse/internal/typeset/extension_render_test.go) | An internal request reports the first unavailable name and the empty shipment. |
| [TestOrdinaryMarkedHTML](../tyse/internal/typeset/extension_render_test.go) | Marked and unmarked HTML produce the same ordinary PDF in both modes. |
| [TestProbeSelectionPermutations](../tyse/internal/extensions/selection_test.go) | Selecting private names in different orders enables exactly the requested set. |
| [TestUnprefixedGroup](extensions/binding_test.go) | A producer groups three paragraphs without a prefix inside a three-slot formatter. |
| [TestShowcaseInputs](internal/integration/showcase_inputs_test.go) | The API client loads the guide template and six styled documents, checks marker order and binds the declared calls. After pagination and cleanup it checks the selected placements, page counts and painted glyph counts. |
| [TestShowcaseBatch](internal/integration/showcase_document_test.go) | Two nested warnings share one job with a labelled block. A malformed final input stops the entire batch before production. |

The old **enabled** PDFs are historical evidence. The API tests follow
the actual showcase decisions through frozen paint. TySE follows its
private callbacks through PDF serialization and file publication. The
[stage 4 comparisons](SHOWCASE-PLAN.md#stage-4-results) verify the
official command against the original unselected PDFs.
