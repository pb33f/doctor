// Copyright 2023-2025 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package changerator

import (
	"context"
	"reflect"

	"github.com/pb33f/doctor/changerator/renderer"
	"github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi/datamodel/high"
	"github.com/pb33f/libopenapi/datamodel/low"
	"github.com/pb33f/libopenapi/orderedmap"
	"github.com/pb33f/libopenapi/utils"
	"github.com/pb33f/libopenapi/what-changed"
	wcModel "github.com/pb33f/libopenapi/what-changed/model"
)

type nodePropertyChanges struct {
	changes []*wcModel.Change
}

func (n *nodePropertyChanges) GetAllChanges() []*wcModel.Change {
	return n.changes
}

func (n *nodePropertyChanges) TotalChanges() int {
	return len(n.changes)
}

func (n *nodePropertyChanges) TotalBreakingChanges() int {
	return wcModel.CountBreakingChanges(n.changes)
}

func (n *nodePropertyChanges) GetPropertyChanges() []*wcModel.Change {
	return n.changes
}

func (n *nodePropertyChanges) PropertiesOnly() {}

func nodeScopedChanges(ch what_changed.Changed) what_changed.Changed {
	if ch == nil {
		return nil
	}

	switch typed := any(ch).(type) {
	case *wcModel.SchemaChanges:
		if typed == nil || typed.PropertyChanges == nil {
			return &nodePropertyChanges{}
		}
		return &nodePropertyChanges{changes: typed.PropertyChanges.GetPropertyChanges()}
	case *wcModel.DocumentChanges:
		if typed == nil || typed.PropertyChanges == nil {
			return &nodePropertyChanges{}
		}
		return &nodePropertyChanges{changes: typed.PropertyChanges.GetPropertyChanges()}
	default:
		ch.PropertiesOnly()
		return ch
	}
}

func nestedRemovalScopedChanges(ch what_changed.Changed) what_changed.Changed {
	if ch == nil {
		return nil
	}

	var removals []*wcModel.Change
	for _, change := range ch.GetAllChanges() {
		if change == nil {
			continue
		}
		switch change.ChangeType {
		case wcModel.PropertyRemoved, wcModel.ObjectRemoved:
			removals = append(removals, change)
		}
	}
	if len(removals) == 0 {
		return nil
	}
	return &nodePropertyChanges{changes: removals}
}

func handleChanges[N v3.Foundational](node *v3.Node, ch what_changed.Changed, mo N, nType, nPath string) *v3.NodeChange {
	var q any
	q = ch
	var aux *v3.NodeChange
	if q != nil && !reflect.ValueOf(q).IsNil() {
		nodeChanges := nodeScopedChanges(ch)
		if nodeChanges == nil {
			return nil
		}
		if len(nodeChanges.GetPropertyChanges()) == 0 {
			nodeChanges = nestedRemovalScopedChanges(nodeChanges)
			if nodeChanges == nil {
				return nil
			}
		}
		// flesh out the node path and type on the change.
		for _, c := range nodeChanges.GetPropertyChanges() {
			if nType != "" {
				c.Type = nType
			} else {
				c.Type = node.Type
			}
			if nPath != "" {
				c.Path = nPath
			} else {
				c.Path = mo.GenerateJSONPath()
			}
		}

		aux = &v3.NodeChange{
			Id:         node.Id,
			IdHash:     node.IdHash,
			Type:       node.Type,
			Path:       mo.GenerateJSONPath(),
			ArrayIndex: node.ArrayIndex,
		}
		aux.SetChanges(nodeChanges)
	}

	if aux != nil {
		// Only the overlapping edits can be omitted. A repeated declaration
		// may be delivered with a new sibling in the same change set.
		if existing := node.GetChanges(); len(existing) > 0 {
			seen := make(map[renderer.EditIdentity]bool)
			for _, group := range existing {
				for _, row := range group.GetPropertyChanges() {
					seen[renderer.IdentityOf(row)] = true
				}
			}
			var remaining []*wcModel.Change
			for _, row := range aux.GetPropertyChanges() {
				if !seen[renderer.IdentityOf(row)] {
					remaining = append(remaining, row)
				}
			}
			if len(remaining) == 0 {
				return nil
			}
			if len(remaining) != len(aux.GetPropertyChanges()) {
				aux.SetChanges(&nodePropertyChanges{changes: remaining})
			}
		}
		node.AppendChange(aux.Changes)
		mo.AddChange(aux)
	}
	var m interface{}
	m = mo
	// an ancestor holding a change for a node-less model keeps its own size.
	if hs, kk := m.(v3.HasSize); kk && mo.GetNode() == node {
		if !reflect.ValueOf(hs).IsNil() {
			h, w := node.SizeOf(hs)
			if node.Height <= 0 {
				node.Height = h
			} else {
				if h > node.Height {
					node.Height = h
				}
			}
			if node.Width <= 0 {
				node.Width = w
			} else {
				if w > node.Width {
					node.Width = w
				}
			}
		}
	}
	return aux
}

func PushChangesWithOverride[N v3.Foundational, R what_changed.Changed](ctx context.Context, model N, y R, nType, nPath string) {

	if ch, ok := ctx.Value(v3.Context).(R); ok {
		nChan := ctx.Value(NodeChannel)
		if reflect.ValueOf(model).IsNil() {
			return
		}

		if model.GetNode() != nil {

			var node *v3.Node
			node = model.GetNode()
			handleChanges(node, ch, model, nType, nPath)

			if nChan != nil {
				nChan.(chan *modelChange) <- &modelChange{
					model: model,
					node:  node,
				}
			}
		} else {

			var q any
			q = model
			if wf, kq := q.(v3.HasValue); kq {
				if c, kk := wf.GetValue().(high.GoesLowUntyped); kk {
					gl := c.GoLowUntyped()
					if is, kp := gl.(low.IsReferenced); kp {
						if is.IsReference() {
							if nChan != nil {
								_, u := utils.ConvertComponentIdIntoFriendlyPathSearch(is.GetReference())
								nChan.(chan *modelChange) <- &modelChange{
									referenceJSONPath: u,
									model:             model,
									change:            ch,
								}
							}
							return
						}
					}
				}
			}

			// primitive schemas have no graph node, so the nearest ancestor holds their changes.
			if node := nearestNode(ctx, model); node != nil {
				handleChanges(node, ch, model, nType, nPath)
				if nChan != nil {
					nChan.(chan *modelChange) <- &modelChange{
						model: model,
						node:  node,
					}
				}
			}
		}
	}
}

// nearestNode returns the graph node of the closest ancestor that has one. A reference
// resolves to its target first, because a parent chain follows the usage that reached a
// shared component and the change belongs to the component itself. Usage nodes remain
// the fallback when the target is not in the graph, such as an external file.
func nearestNode(ctx context.Context, model v3.Foundational) *v3.Node {
	nodes, _ := ctx.Value(NodeIndex).(map[string]*v3.Node)
	for parent := model.GetParent(); parent != nil && !reflect.ValueOf(parent).IsNil(); parent = parent.GetParent() {
		if node := nodes[referenceTarget(parent)]; node != nil {
			return node
		}
		if node := nodes[parent.GenerateJSONPath()]; node != nil {
			return node
		}
		if node := parent.GetNode(); node != nil {
			return node
		}
	}
	return nil
}

// referenceTarget returns the JSONPath a referencing model points at, if any.
func referenceTarget(model v3.Foundational) string {
	var q any = model
	if wf, ok := q.(v3.HasValue); ok {
		if c, kk := wf.GetValue().(high.GoesLowUntyped); kk {
			if is, kp := c.GoLowUntyped().(low.IsReferenced); kp && is.IsReference() {
				_, path := utils.ConvertComponentIdIntoFriendlyPathSearch(is.GetReference())
				return path
			}
		}
	}
	return ""
}

func PushChanges[N v3.Foundational, R what_changed.Changed](ctx context.Context, model N, r R) {
	PushChangesWithOverride[N, R](ctx, model, r, "", "")
}

func PushChangesFromSlice[N v3.Foundational, T what_changed.Changed](ctx context.Context, model N, _ []T, nType, nPath string) {
	if ch, ok := ctx.Value(v3.Context).([]T); ok {

		nChan := ctx.Value(NodeChannel)
		var node *v3.Node
		if model.GetNode() != nil {
			node = model.GetNode()

			for _, change := range ch {
				handleChanges(node, change, model, nType, nPath)
			}

			if nChan != nil {

				nChan.(chan *modelChange) <- &modelChange{
					model: model,
					node:  node,
				}
			}

		} else {

			var q any
			q = model
			if wf, kq := q.(v3.HasValue); kq {
				if c, kk := wf.GetValue().(high.GoesLowUntyped); kk {
					gl := c.GoLowUntyped()
					if is, kp := gl.(low.IsReferenced); kp {
						if is.IsReference() {
							if nChan != nil {
								_, u := utils.ConvertComponentIdIntoFriendlyPathSearch(is.GetReference())
								for _, change := range ch {
									handleChanges(model.GetNodeParent().GetNode(), change, model, nType, nPath)
									nChan.(chan *modelChange) <- &modelChange{
										referenceJSONPath: u,
										model:             model,
										change:            change,
									}
								}
							}
						}
					}
				}
			}
		}
	}
}

func ProcessSlice[C what_changed.Changed](ctx context.Context, ch C, t v3.Tardis) {
	// Older Doctor implementations only expose the line-based lookup.
	doc := t.GetDoctor()
	locate := func(node *yaml.Node) []v3.Foundational {
		if exact, ok := doc.(interface {
			ModelsForNode(*yaml.Node) []v3.Foundational
		}); ok {
			return exact.ModelsForNode(node)
		}
		models, err := doc.LocateModel(node)
		if err != nil {
			return nil
		}
		return models
	}
	travel := func(located []v3.Foundational, ch C) {
		for _, z := range located {
			nCtx := context.WithValue(ctx, v3.Context, ch)
			if tr, yy := z.(v3.Companion); yy {
				if tr != nil {
					tr.Travel(nCtx, t)
				}
			}
		}
	}
	processSlice := func(ch C) {
		// for each change, locate the object
		for _, x := range ch.GetAllChanges() {
			if x.NewObject != nil {
				if hrn, kk := x.NewObject.(low.HasRootNode); kk {
					travel(locate(hrn.GetRootNode()), ch)
				}
				if hrn, kk := x.NewObject.(low.HasKeyNode); kk {
					travel(locate(hrn.GetKeyNode()), ch)
				}
			}
		}
	}
	processSlice(ch)
}

func ProcessMaps[T any, R v3.Companion](ctx context.Context,
	changes map[string]*T, obj *orderedmap.Map[string, R], tardis v3.Tardis) {
	for ch, change := range changes {
		value := obj.GetOrZero(ch)
		companion, ok := interface{}(value).(v3.Companion)
		if !ok {
			continue
		}

		nCtx := context.WithValue(ctx, v3.Context, change)
		companion.Travel(nCtx, tardis)
	}
}
