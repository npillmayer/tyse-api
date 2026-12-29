# Execution

A declaration describes an operation and its inputs. An execution binds
the operation to Go code and borrows the services needed to run it. A
callback receives access for the duration of one call. These lifetimes
are separate so that a document can keep a binding through many width
trials and a selected page can outlive every callback.

## Descriptors and bindings

[`NewProducer` and `NewContainer`](../compose/hooks.go) each create a
fresh `layout.Capability`. A name is a diagnostic label. Two occurrences
called “columns” can have different gaps, inputs and callbacks. Copying
one declaration preserves its capability. Creating it again gives a
different one.

The constructors copy the input slice and producer parameters. Inputs
must be valid and unexhausted. An empty paragraph awaiting layout is
admissible. A temporary group from another call is not.

[`NewExecution`](../compose/execution.go) copies the binding lists and
service wrappers. Within each kind of binding, a capability identifies
one callback. Invalid keys, duplicate bindings and nil callbacks fail
before dispatch. A distinct execution can try another implementation
with the same declaration. The [columns comparison](../internal/integration/columns_example_test.go)
uses this to isolate a change of policy.

## Service ownership

| Resource | Owner and lifetime |
| --- | --- |
| Document `PreparationSession` | The host keeps it open while preparing bindings, measuring and fitting. A `NewLayoutService` borrows the matching snapshot and session. Closing the service leaves the session to its owner. |
| `NewTextService` | Owns the sessions it creates for supplied text and groups. It borrows the configured backends. Close it after the last operation on its material. |
| `Execution` | Owns its callback bindings and borrows the services. Closing it releases those bindings. The host closes the services separately. |
| Request services | Valid synchronously during one callback. A saved service returns `ErrExpiredInvocation` and drops access to the run and its inputs. |
| Finished output | Inspection and painting need no live execution. Borrowed rendering resources such as fonts and images must remain usable. |

A whole prepared scope can use a matching service. A prepared remainder
and its descendants belong to the service that produced the remainder.
A new service over the same snapshot cannot resume that checkpoint.
[Service tests](../compose/compose_test.go) cover qualification, closure
and reentry. [Expiry tests](../compose/hook_retention_test.go) check
references retained after return.

Copies of an execution or service share busy and closed state. Serialize
access, including closure, across all copies and shared backends. Each
top-level call reserves **all** registered services, including the text
service when configured. Reentering a reserved service fails with
`ErrServiceBusy`. Within a callback use the services on the request.

## What a callback can do

| Operation | Access during the call | Required result |
| --- | --- | --- |
| Ordinary producer | Inspect admitted inputs. Prepare supplied paragraphs if `TextService` is configured. Call another bound producer. | One admitted result under the [return rules](#producer-return-rules). |
| Authored producer | Inspect whole supplied blocks. Look up a prepared `Prefix` and group issued values with `Keep` and `Sequence`. | One group covering the full ordered input, with any heading kept at the front. |
| `IntrinsicFormatter.Intrinsic` | Measure admitted items. Standalone calls can measure a nested container. | Finite CSS widths with `0 <= MinContent <= MaxContent`. |
| `ContainerFormatter.Compose` | Measure and lay out items. Standalone calls can also compose nested containers. | One complete box containing one intact layout for each required item. |
| `Fragmenter.Enumerate` | Inspect a finished input and local budget. Offer cuts synchronously to the visitor. | A truthful enumeration status and any error. No paragraph services are supplied. |

The [service adapters](../compose/hook_services.go) give measurement
its own concrete method set. A type assertion cannot turn it into a
layout service. An absent intrinsic provider gives
`layout.ErrUnsupportedCapability`. Authored production also rejects
new preparation and nested production, even when the execution has
those services for ordinary calls.

### Producer return rules

`Execution.Produce` checks the value actually returned. It records the
producer capability on a copy without consuming the input or running
layout. Later fitting does not call the producer again.

| Returned value | Ordinary production |
| --- | --- |
| A prepared input or its admitted prepared descendant | Accepted with a matching live service. |
| A paragraph prepared by this call, or an admitted result from scoped `Produce` | Available to the caller of that scoped service, subject to the same result checks. |
| The exact unexhausted fixed block supplied to this invocation, including a fixed result from a nested producer | Accepted without a layout service. The box, paint, remaining fragments and declared cuts survive. |
| A new wrapper around the same box, a foreign handle or an exhausted value | Rejected. Equal source facts or geometry cannot grant admission. |
| A responsive container declaration or a fixed child extracted from it | Rejected as a producer result. Forwarding a fixed block requires the exact admitted input. |

[The identity producer](../compose/hook_example_test.go) returns
`r.Inputs[0]` unchanged. [The table case](../compose/table_test.go)
passes through an exact suffix without a fragmenter. Splitting it again
still requires the declared binding. The [admission tests](../compose/hooks_test.go)
also cover a responsive input with and without its formatter.

`Execution.ProduceContent` implements a native interface returning
`content.PreparedInput`. A fixed block has no prepared scope. This path
returns `ErrInvalidContent` for it and rolls back any new preparations.
The conversion belongs to the same top-level operation as the callback.

`ProduceInterior` and `ProduceSequenceChild` instead check a complete
[authored group](../compose/sequence.go). The callback receives a copy
of the request slice. It may edit that slice to build its answer. The
original handles still determine what it must cover. Every leaf must
occur exactly once in source order. A prepared prefix must come first
and share a keep with at least the first authored block. Only groups
issued in the current invocation can contribute intermediate results.

## Formatter trials

A formatter can try several widths. The execution records which complete
boxes the current run issued for each input. Validation follows placements
through nested assemblies. A discarded trial is harmless. Omission,
substitution and undeclared duplication fail, even for an empty child.
Geometry alone cannot establish that the formatter used the required
inputs. [Formatter tests](../compose/hooks_test.go) exercise these checks.

Standalone services admit extracted descendants. During a document
arrangement, the parent fitter already holds the document session. It
lends a checked view of the exact ordered children, including any
[checked sequence child](CONTENT-AND-BOXES.md#logical-sequences-and-arrangements).
Only those handles can be measured or laid out. Nested dispatch is
unavailable. Registering a service over the active session can cause
`content.ErrSessionBusy`. The [document example](../internal/integration/columns_document_example_test.go)
binds only the formatters for this phase.

A box returned at the requested interior width may still have overflowing
descendants. The surrounding fitter decides whether the result fits.
A later trial can call the same capability at a different width. Recursive
entry while it is active fails with `layout.ErrExtensionCycle`.

## Work, cancellation and rollback

`ExecutionConfig.MaxWork` limits one top-level call, including nested
callbacks, service calls and fitting work. Zero adds no execution cap.
`MaxSteps` can cap an individual fit or layout. An enclosing page trial
can impose its own limit. A child call cannot reset the caller's budget.
See the [page work accounting tests](../../pagelayout/page_containers_test.go).

Cancellation is cooperative. Long callback loops should call
`r.Services.Check()`, which also charges work. A fragmenter must honour
the context and stop immediately when the visitor declines further
alternatives. [Enumeration status](FRAGMENTATION.md#choosing-a-break)
determines whether a search was complete.

The [top-level call](../compose/hook_run.go) checks the result, recorded
service failure and cancellation before committing. Ignoring a failed
service call cannot turn the operation into a success. On failure it
removes new fitter entries, releases newly created text preparations in
reverse order and frees the reservations. Earlier successful inputs,
sessions and selections survive. This rollback covers API-owned work.
It cannot undo arbitrary effects in application code.

Use `errors.Is` for causes and `errors.As` for the operation and source
in `*compose.Error` or the callback capability in `*layout.ExtensionError`.
A propagated failure is reported once. Distinct failures can have the
same text. Independent cancellation and cleanup errors remain discoverable
alongside the original cause. [Lifecycle tests](../compose/hook_lifecycle_test.go)
cover nested failures, ignored errors and retry.

[Design index](README.md) · [Integration and delivery](EXTENSION-INTEGRATION.md)
