# flow

Use `flow` when you have a queue of custom blocks and want to try several
receiving rectangles before choosing one. This queue is independent of the
[document paginator](../../pagelayout/README.md) and its HTML channels.
For a chart between paragraphs, [bind the finished box to the HTML](../compose/README.md#place-a-box-in-a-document)
with `content.LoadOptions.ResolveBox`. For a warning that wraps at each width,
[bind a formatter](../compose/README.md#reflow-a-warning-in-a-document)
with `content.LoadOptions.ResolveContainer`. The paginator owns placement
and continuation. Accepting a `BlockFlow` trial advances only that queue.
See [how acceptance handles partial entries](../doc/FRAGMENTATION.md#caller-managed-blockflow-acceptance).

## Try a region

Import `github.com/npillmayer/tyse-api/flow`. Append entries in reading
order to a `registers.Register[content.Block]` using
[`content.NewBlock`](../../pagelayout/content/block.go) or
[`Content.FlowBlock`](../compose/README.md#custom-block-flow). Each entry
needs its own source identity. Call `NewBlockFlow` even for an empty queue.

Run [ExampleBlockFlow](example_test.go) from the `tyse-api` module root.
It builds three fixed blocks, each 100 CSS pixels wide, with heights
20, 30 and 40. No font files are needed.

```sh
GOWORK=off go test -mod=readonly ./flow -run '^ExampleBlockFlow$' -count=1 -v
```

Here `queue` is the register built by the example. This excerpt uses
`context`, `fmt`, `github.com/npillmayer/pagelayout/content` and `flow`.
A region 50 px high takes the first two blocks.

```go
original, err := flow.NewBlockFlow(queue)
if err != nil {
	panic(err)
}
space := content.BlockRequest{Width: 100, Height: 50}
trial, err := flow.FillBlockFlow(context.Background(), original, space, nil)
if err != nil {
	panic(err)
}
if trial.Progress() {
	next, err := trial.Accept(original)
	if err != nil {
		panic(err)
	}
	fmt.Println("Placed", trial.Count())
	fmt.Println("Remaining", next.Register().Len())
	fmt.Println("Original", original.Register().Len())
}
```

Go checks the following output.

```text
Placed 2
Remaining 1
Original 3
```

## Choose a trial

Try a height of 40 px first and only the first block fits. To retry, pass
`original` to `FillBlockFlow` again. Keep the chosen trial's `Box()` for
painting and pass the version returned by `Accept` to the next region.

![Discarding a 40 px trial leaves all three entries. Accepting the 50 px trial leaves the 40 px block.](../doc/diagrams/flow-trials.svg)

[Graphviz source](../doc/diagrams/flow-trials.dot)

- Give `FillBlockFlow` a finite rectangle and leave `Complete` false.
  It selects the most logical progress after complete enumeration. To
  compare shorter prefixes, use `EnumerateBlockFlow`. Returning false from
  the visitor gives `layout.FitStopped`. Check for a nil error and
  `layout.FitExhausted` before relying on an exhaustive comparison.
- Check `Progress()` before painting. A partial first entry can give
  `Count() == 0`. Completing a zero-height entry also makes progress.
  If nothing fits, retry the same queue with more space. On error,
  discard the invalid selection.
- `Accept` requires the exact input version. Repeating it on that version
  gives the same result. Even rebuilding the same register with
  `NewBlockFlow` creates a different version and causes
  `ErrBlockFlowSelection` if used with the old trial.
- After a [split](block_split_test.go), the fixed remainder is at the
  front of the returned queue, ahead of any later entries. A wider region
  preserves that interior. A narrower one may have no fit.

For fixed blocks the last argument to `FillBlockFlow` can be `nil`. For
[responsive blocks](../compose/README.md#try-two-column-layouts), supply
the bound executor. For a [table with a fragmenter](../compose/README.md#repeated-table-headers),
also set `space.Fragments`. To fit just a prepared paragraph, use
[`LayoutService.Fill`](../compose/README.md#fill-and-carry-exact-remainders).
