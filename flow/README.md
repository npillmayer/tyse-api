# flow

Use `flow` when you have a queue of custom blocks and want to try several
receiving rectangles before choosing one. This queue is independent of the
[document paginator](../../pagelayout/README.md) and its HTML channels.
For a chart between paragraphs, [bind the finished box to the HTML](../compose/README.md#place-a-box-in-a-document)
with `content.LoadOptions.ResolveBox`. For a warning that wraps at each width,
[bind a formatter](../compose/README.md#reflow-a-warning-in-a-document)
with `content.LoadOptions.ResolveContainer`. The paginator owns placement
and continuation. Accepting a `BlockFlow` trial advances only that queue.

```go
import "github.com/npillmayer/tyse-api/flow"
```

## Try a region

Start with a `registers.Register[content.Block]` in reading order. Obtain entries
from [`content.NewBlock`](../../pagelayout/content/block.go) or use
[`Content.FlowBlock`](../compose/README.md#custom-block-flow) on a custom
entry prepared with `compose`. Each entry needs its own source identity.

The [executable example](example_test.go) uses blocks 20, 30 and 40 CSS pixels
high. A 50-pixel receiver can take the first two. The original queue still
contains all three, so the caller can try a different height.

```go
state, err := flow.NewBlockFlow(queue)
if err != nil {
    return err
}
space := content.BlockRequest{Width: 100, Height: 50}
trial, err := flow.FillBlockFlow(ctx, state, space, nil)
if err != nil {
    return err
}
if trial.Progress() {
    state, err = trial.Accept(state)
    if err != nil {
        return err
    }
    // Keep trial.Box() for painting. Use state for the next receiver.
    fmt.Println("Remaining", state.Register().Len())
}
```

Fixed entries need no formatter. For responsive entries, pass the bound
container executor as the last argument. For a table with a declared
fragmenter, also supply `space.Fragments`. See the
[repeated header example](../compose/README.md#repeated-table-headers).

## Choose a trial

- `FillBlockFlow` selects the most logical progress after complete enumeration.
  `EnumerateBlockFlow` lets you compare fitting alternatives, including shorter
  prefixes. A visitor can stop early. Check the returned status and error.
- `Progress()` includes a partial entry or a zero-height completion. `Count()`
  counts only completed entries. When nothing fits, keep the original queue.
- `Accept` checks the exact input version. Accepting the same trial against its
  original version again returns the same suffix. Applying it to a different
  version returns `ErrBlockFlowSelection`.
- A split leaves its exact fixed remainder at the front of the new queue.
  A wider receiver preserves that interior. A narrower one may have no fit.

Keep the original version to reject a trial. A finished box alone carries no
authority to advance this queue or any document register.
