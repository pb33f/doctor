// Copyright 2023-2025 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package changerator

import (
	"context"
	"strings"

	"github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/libopenapi/what-changed/model"
)

func (t *Changerator) VisitParameter(ctx context.Context, obj *v3.Parameter) {
	if changes, ok := ctx.Value(v3.Context).(*model.ParameterChanges); ok {
		PushChanges(ctx, obj, &model.ParameterChanges{})

		// Store parameter name for path normalization by consumers.
		name := changes.Name
		if name == "" && obj.Value != nil {
			name = obj.Value.Name
		}
		if name != "" {
			// The name alone is stable across reordering only when it
			// identifies a single location in this parameter list.
			var siblings []*v3.Parameter
			switch parent := obj.Parent.(type) {
			case *v3.Operation:
				siblings = parent.Parameters
			case *v3.PathItem:
				siblings = parent.Parameters
			}
			location, bare, qualified := strings.Cut(name, "=")
			for _, other := range siblings {
				if other == obj {
					continue
				}
				if parameterName(other) == name && parameterIn(other) != parameterIn(obj) ||
					qualified && parameterName(other) == bare && parameterIn(other) == location {
					name = parameterIn(obj) + "=" + name
					break
				}
			}
			paramPath := obj.GenerateJSONPath()
			t.mutex.Lock()
			if t.ParameterNames == nil {
				t.ParameterNames = make(map[string]string)
			}
			t.ParameterNames[paramPath] = name
			t.mutex.Unlock()
		}

		nCtx := ctx
		if obj.Examples != nil && obj.Examples.Len() > 0 && len(changes.ExamplesChanges) > 0 {
			ProcessMaps(ctx, changes.ExamplesChanges, obj.Examples, t)
		}

		if obj.Content != nil && obj.Content.Len() > 0 && len(changes.ContentChanges) > 0 {
			ProcessMaps(ctx, changes.ContentChanges, obj.Content, t)
		}

		if changes.SchemaChanges != nil && obj.SchemaProxy != nil && !obj.SchemaProxy.Value.IsReference() && obj.SchemaProxy.Schema != nil {
			nCtx = context.WithValue(ctx, v3.Context, changes.SchemaChanges)
			obj.SchemaProxy.Schema.Travel(nCtx, t)
		}
		if changes.ExtensionChanges != nil {
			HandleExtensions(ctx, obj, changes.ExtensionChanges)
		}
	}
}
