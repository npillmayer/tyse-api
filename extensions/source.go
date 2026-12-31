package extensions

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// Ordinary wrappers share the path back to the residual root. The root
// itself has no scope. A direct producer will get its host from its parent.
type sourceScope struct {
	source content.SourceRef
	outer  *sourceScope
}

// Keep only the path to the previous observation. At each level, remaining
// starts after the last visited branch. This checks preorder using the
// document's child lists, without ordering node IDs or parsing paths.
type sourceWalk struct {
	root  content.SourceInfo
	path  []level
	depth map[layout.NodeID]int
}

type level struct {
	id        layout.NodeID
	remaining []layout.NodeID
	wrapper   *sourceScope
	call      *call
}

func newSourceWalk(doc *content.Document) (*sourceWalk, error) {
	box, ok := doc.Residual().Root.Info()
	if !ok {
		return nil, errors.New("extensions: observed hosts require a residual root")
	}
	root, ok := doc.NodeSource(box.Source.NodeID)
	if !ok || root.Source != box.Source {
		return nil, errors.New("extensions: missing main-flow source")
	}
	w := &sourceWalk{root: root, depth: make(map[layout.NodeID]int)}
	w.push(root, nil, nil)
	return w, nil
}

func (w *sourceWalk) mainElement(src content.SourceInfo) bool {
	return src.Kind == w.root.Kind && src.Classification == content.SourceResidual &&
		src.Tree == w.root.Tree && src.Channel == "main" && src.BranchRoot == w.root.Source.NodeID
}

func (w *sourceWalk) push(src content.SourceInfo, wrapper *sourceScope, c *call) {
	id := src.Source.NodeID
	w.depth[id] = len(w.path)
	w.path = append(w.path, level{id: id, remaining: src.Children, wrapper: wrapper, call: c})
}

func (w *sourceWalk) visit(ctx context.Context, doc *content.Document, host content.SourceInfo, c *call) error {
	if host.Source == w.root.Source {
		return errors.New("the main-flow root cannot be an extension host")
	}
	// Climb to the common ancestor. Any new intermediate nodes are
	// ordinary wrappers, since observations arrive in source order.
	var pending []content.SourceInfo
	id := host.Parent
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if i, ok := w.depth[id]; ok {
			for _, done := range w.path[i+1:] {
				delete(w.depth, done.id)
			}
			w.path = w.path[:i+1]
			break
		}
		src, ok := doc.NodeSource(id)
		if !ok || !w.mainElement(src) {
			return errors.New("invalid main-flow ancestor")
		}
		pending = append(pending, src)
		id = src.Parent
	}

	parent := &w.path[len(w.path)-1]
	if enclosing := parent.call; enclosing != nil {
		allowed := enclosing.def.DirectChild
		// A resolved name can have a pending attribute error and no
		// callback yet. Only fully validated definitions proceed to binding.
		if len(pending) != 0 || allowed == "" || allowed != c.def.Name || c.def.Formatter != nil {
			reason := "no nested calls allowed, even as direct children"
			if allowed != "" {
				reason = fmt.Sprintf("only %s may be nested as a direct child", allowed)
			}
			return fmt.Errorf("unsupported nesting inside %s at %s (%s)", enclosing.def.Name, enclosing.host.Path, reason)
		}
		c.parent = enclosing.host
	}
	for _, src := range slices.Backward(pending) {
		if err := parent.advance(src.Source.NodeID); err != nil {
			return err
		}
		w.push(src, &sourceScope{source: src.Source, outer: parent.wrapper}, nil)
		parent = &w.path[len(w.path)-1]
	}
	if err := parent.advance(host.Source.NodeID); err != nil {
		return err
	}
	c.wrapper = parent.wrapper
	w.push(host, nil, c)
	return nil
}

func (p *level) advance(child layout.NodeID) error {
	i := slices.Index(p.remaining, child)
	if i < 0 {
		return errors.New("expected observations in source order")
	}
	p.remaining = p.remaining[i+1:]
	return nil
}
