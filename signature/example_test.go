package signature_test

import (
	"fmt"

	"github.com/npillmayer/tyse-api/signature"
)

// Each list has a heading followed by at least one entry. The callback
// can use the returned bounds to slice its own inputs.
func ExampleSpec_Bind() {
	spec, err := signature.New(
		signature.One("heading"),
		signature.OneOrMore("entries"),
	)
	if err != nil {
		panic(err)
	}
	for _, count := range []int{4, 2, 1} {
		slots, err := spec.Bind(count)
		if err != nil {
			fmt.Println(err)
			continue
		}
		start, end, _ := slots.Range("entries")
		fmt.Printf("%d children, entries = inputs[%d:%d]\n", slots.Count(), start, end)
	}
	// Output:
	// 4 children, entries = inputs[1:4]
	// 2 children, entries = inputs[1:2]
	// signature: missing input for role "entries" at slot 1
}
