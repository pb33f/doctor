// Copyright 2023-2025 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package changerator

import (
	"context"
	"strings"

	"github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi/what-changed/model"
)

func (t *Changerator) VisitOperation(ctx context.Context, obj *v3.Operation) {
	if changes, ok := ctx.Value(v3.Context).(*model.OperationChanges); ok {

		if changes == nil {
			return
		}

		// Split tag-related PropertyChanges from other operation PropertyChanges.
		// Tag changes are stored as generic PropertyChanges with Property == "tags".
		var tagChanges []*model.Change
		var nonTagChanges []*model.Change
		if changes.PropertyChanges != nil {
			for _, ch := range changes.GetPropertyChanges() {
				if ch.Property == "tags" {
					tagChanges = append(tagChanges, ch)
				} else {
					nonTagChanges = append(nonTagChanges, ch)
				}
			}
		}

		// Build a filtered OperationChanges with only non-tag PropertyChanges
		// and push that to the operation node. This prevents tag additions/removals
		// from appearing as operation-level changes.
		filteredChanges := &model.OperationChanges{
			PropertyChanges:            model.NewPropertyChanges(nonTagChanges),
			ExternalDocChanges:         changes.ExternalDocChanges,
			ParameterChanges:           changes.ParameterChanges,
			ResponsesChanges:           changes.ResponsesChanges,
			SecurityRequirementChanges: changes.SecurityRequirementChanges,
			RequestBodyChanges:         changes.RequestBodyChanges,
			ServerChanges:              changes.ServerChanges,
			ExtensionChanges:           changes.ExtensionChanges,
			CallbackChanges:            changes.CallbackChanges,
		}
		filteredCtx := context.WithValue(ctx, v3.Context, filteredChanges)
		PushChanges(filteredCtx, obj, &model.OperationChanges{})

		// Route tag changes to the Tags child node.
		if len(tagChanges) > 0 {
			// If the Tags child node doesn't exist (all tags removed on right side),
			// create a synthetic one. Walk-time helpers are not available here.
			if obj.Tags == nil && obj.GetNode() != nil {
				tagsFoundation := &v3.Foundation{}
				tagsFoundation.Parent = obj
				tagsFoundation.NodeParent = obj
				tagsFoundation.SetPathSegment("tags")

				opNode := obj.GetNode()
				nodeId := opNode.Id + "-tags"
				tagsNode := v3.NewSyntheticNode(nodeId, opNode.Id, "Tags", "tags")
				tagsNode.IsArray = true
				tagsNode.ArrayIndex = -1
				tagsFoundation.SetNode(tagsNode)

				opNode.Mutex.Lock()
				opNode.Children = append(opNode.Children, tagsNode)
				opNode.Mutex.Unlock()

				obj.Tags = tagsFoundation
			}

			// Push tag changes to the Tags child node using an OperationChanges
			// wrapper so it satisfies the Changed interface.
			tagOpChanges := &model.OperationChanges{
				PropertyChanges: model.NewPropertyChanges(tagChanges),
			}
			tagCtx := context.WithValue(ctx, v3.Context, tagOpChanges)
			PushChangesWithOverride(tagCtx, obj.Tags, tagOpChanges,
				"tags", obj.GenerateJSONPath()+".tags")

		}

		nCtx := ctx

		if len(changes.ParameterChanges) > 0 {
			if len(obj.Parameters) > 0 {
				t.visitParameters(ctx, obj.Parameters, changes.ParameterChanges)
			} else {
				nCtx = context.WithValue(ctx, v3.Context, changes.ParameterChanges)
				PushChangesFromSlice(nCtx, obj, []*model.ParameterChanges{}, "", "")
			}
		}

		if len(changes.ServerChanges) > 0 {
			if len(obj.Servers) > 0 {
				for i := range obj.Servers {
					nCtx = context.WithValue(ctx, v3.Context, changes.ServerChanges[i])
					obj.Servers[i].Travel(nCtx, t)
				}
			} else {
				nCtx = context.WithValue(ctx, v3.Context, changes.ServerChanges)
				PushChangesFromSlice(nCtx, obj, []*model.ServerChanges{}, "", "")
			}
		}

		if len(changes.SecurityRequirementChanges) > 0 {
			if len(obj.Security) > 0 {
				for i := range changes.SecurityRequirementChanges {
					requirement := matchSecurityRequirementChange(obj.Security, changes.SecurityRequirementChanges[i], i)
					if requirement == nil {
						if i >= len(obj.Security) || obj.Security[i] == nil {
							continue
						}
						requirement = obj.Security[i]
					}
					nCtx = context.WithValue(ctx, v3.Context, changes.SecurityRequirementChanges[i])
					requirement.Travel(nCtx, t)
				}
			} else {
				nCtx = context.WithValue(ctx, v3.Context, changes.SecurityRequirementChanges)
				PushChangesFromSlice(nCtx, obj, []*model.SecurityRequirementChanges{}, "", "")
			}
		}

		if changes.ExternalDocChanges != nil && obj.ExternalDocs != nil {
			nCtx = context.WithValue(ctx, v3.Context, changes.ExternalDocChanges)
			obj.ExternalDocs.Travel(nCtx, t)
		}

		if changes.RequestBodyChanges != nil && obj.RequestBody != nil {
			nCtx = context.WithValue(ctx, v3.Context, changes.RequestBodyChanges)
			obj.RequestBody.Travel(nCtx, t)
		}

		if changes.ResponsesChanges != nil && obj.Responses != nil {
			nCtx = context.WithValue(ctx, v3.Context, changes.ResponsesChanges)
			obj.Responses.Travel(nCtx, t)
		}

		if obj.Callbacks != nil && obj.Callbacks.Len() > 0 {
			if changes.CallbackChanges != nil {
				for key, change := range changes.CallbackChanges {
					nCtx = context.WithValue(ctx, v3.Context, change)
					if obj.Callbacks.GetOrZero(key) != nil {
						callback := obj.Callbacks.GetOrZero(key)
						callback.Travel(nCtx, t)
					}
				}
			}
		}
		if changes.ExtensionChanges != nil {
			HandleExtensions(ctx, obj, changes.ExtensionChanges)
		}
	}
}

// Match against the revised owner before visiting nested schema and content
// changes. A child node alone cannot identify its containing parameter.
func (t *Changerator) visitParameters(ctx context.Context, params []*v3.Parameter, changes []*model.ParameterChanges) {
	used := make([]bool, len(params))
	for i, change := range changes {
		if param := matchOperationParameterChange(params, change, used, i); param != nil {
			param.Travel(context.WithValue(ctx, v3.Context, change), t)
		}
	}
}

func matchOperationParameterChange(
	parameters []*v3.Parameter,
	change *model.ParameterChanges,
	used []bool,
	preferredIndex int,
) *v3.Parameter {
	if len(parameters) == 0 {
		return nil
	}

	changeName := parameterChangeName(change)
	changeIn := parameterChangeIn(change)

	if changeName != "" && changeIn != "" {
		if idx := findUnmatchedParameterIndex(parameters, used, func(parameter *v3.Parameter) bool {
			return parameterName(parameter) == changeName && parameterIn(parameter) == changeIn
		}); idx >= 0 {
			used[idx] = true
			return parameters[idx]
		}
	}

	if changeName != "" {
		first := -1
		for i, p := range parameters {
			if used[i] || parameterName(p) != changeName {
				continue
			}
			if first >= 0 {
				if owner := sameNameParameterIndex(parameters, used, change); owner >= 0 {
					first = owner
				}
				break
			}
			first = i
		}
		if first >= 0 {
			used[first] = true
			return parameters[first]
		}
	}

	if changeIn != "" {
		if idx := findUnmatchedParameterIndex(parameters, used, func(parameter *v3.Parameter) bool {
			return parameterIn(parameter) == changeIn
		}); idx >= 0 {
			used[idx] = true
			return parameters[idx]
		}
	}

	if preferredIndex >= 0 && preferredIndex < len(parameters) && !used[preferredIndex] && parameters[preferredIndex] != nil {
		used[preferredIndex] = true
		return parameters[preferredIndex]
	}

	if idx := findUnmatchedParameterIndex(parameters, used, func(parameter *v3.Parameter) bool {
		return parameter != nil
	}); idx >= 0 {
		used[idx] = true
		return parameters[idx]
	}

	return nil
}

// A query and a header can share a name. Use the edited parameter's
// identity even when the edited keyword was removed. Annotation edits
// have no contract use, so match their revised source position instead.
func sameNameParameterIndex(parameters []*v3.Parameter, used []bool, change *model.ParameterChanges) int {
	if change.PropertyChanges == nil {
		return -1
	}
	for _, edit := range change.GetAllChanges() {
		if edit == nil {
			continue
		}
		// The comparator retains the right-hand field even when an
		// annotation is removed and has no revised source coordinates.
		if edit.NewObject != nil {
			if idx := findUnmatchedParameterIndex(parameters, used, func(p *v3.Parameter) bool {
				if parameterName(p) != change.Name || p.Value.GoLow() == nil {
					return false
				}
				param := p.Value.GoLow()
				switch edit.NewObject {
				case param.GetDescription(), param.GetRequired(), param.GetDeprecated(), param.GetStyle(),
					param.GetExplode(), param.GetAllowEmptyValue(), param.GetAllowReserved(), param.GetExample():
					return true
				}
				return false
			}); idx >= 0 {
				return idx
			}
		}
		for _, use := range edit.GetUses() {
			if i := strings.LastIndex(use.Identity, "/parameters/"); i >= 0 {
				location, _, ok := strings.Cut(use.Identity[i+len("/parameters/"):], "=")
				if ok {
					return findUnmatchedParameterIndex(parameters, used, func(p *v3.Parameter) bool {
						return parameterName(p) == change.Name && parameterIn(p) == location
					})
				}
			}
		}
		c := edit.Context
		if c != nil && c.NewLine != nil && c.NewColumn != nil {
			return findUnmatchedParameterIndex(parameters, used, func(p *v3.Parameter) bool {
				return parameterName(p) == change.Name && p.Value.GoLow() != nil &&
					containsParameterPosition(p.Value.GoLow().RootNode, *c.NewLine, *c.NewColumn)
			})
		}
	}
	return -1
}

func containsParameterPosition(n *yaml.Node, line, column int) bool {
	if n == nil {
		return false
	}
	if n.Line == line && n.Column == column {
		return true
	}
	for _, child := range n.Content {
		if containsParameterPosition(child, line, column) {
			return true
		}
	}
	return false
}

func findUnmatchedParameterIndex(parameters []*v3.Parameter, used []bool, match func(*v3.Parameter) bool) int {
	for i := range parameters {
		if used[i] || parameters[i] == nil {
			continue
		}
		if match(parameters[i]) {
			return i
		}
	}
	return -1
}

func parameterChangeName(change *model.ParameterChanges) string {
	if change == nil {
		return ""
	}
	return change.Name
}

func parameterChangeIn(change *model.ParameterChanges) string {
	if change != nil && change.In != "" {
		return change.In
	}
	if change == nil || change.PropertyChanges == nil {
		return ""
	}
	for _, propertyChange := range change.GetPropertyChanges() {
		if propertyChange == nil || propertyChange.Property != "in" {
			continue
		}
		if propertyChange.New != "" {
			return propertyChange.New
		}
		if propertyChange.Original != "" {
			return propertyChange.Original
		}
	}
	return ""
}

func parameterName(parameter *v3.Parameter) string {
	if parameter == nil || parameter.Value == nil {
		return ""
	}
	return parameter.Value.Name
}

func parameterIn(parameter *v3.Parameter) string {
	if parameter == nil || parameter.Value == nil {
		return ""
	}
	return parameter.Value.In
}
