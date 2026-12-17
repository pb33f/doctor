// Copyright 2023-2025 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package changerator

import (
	"context"

	"github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/libopenapi/what-changed/model"
)

func (t *Changerator) VisitSchema(ctx context.Context, schema *v3.Schema) {
	t.visitSchema(ctx, schema, false)
}

func (t *Changerator) visitSchema(ctx context.Context, schema *v3.Schema, insideSibling bool) {
	v3.EnsureSchemaChildrenForRead(schema)
	var nCtx = ctx
	if changes, ok := ctx.Value(v3.Context).(*model.SchemaChanges); ok {
		PushChanges(ctx, schema, &model.SchemaChanges{})
		if changes == nil {
			return
		}

		processSchema := func(ch *model.SchemaChanges, sch *v3.Schema) {
			nCtx = context.WithValue(ctx, v3.Context, ch)
			if sch != nil && sch.Value != nil && sch.Value.GoLow() != nil && !sch.Value.GoLow().IsReference() {
				ensureSchemaChangeNode(sch)
				sch.Travel(nCtx, t)
			}
		}

		// Unchanged branches are omitted and comparison may pair reordered
		// alternatives. Only the matched slot identifies the revised owner.
		processBranches := func(changes []*model.SchemaChanges, read func() []*v3.SchemaProxy, allOf bool) {
			if len(changes) == 0 {
				return
			}
			branches := read()
			for _, ch := range changes {
				if ch == nil {
					continue
				}
				if indexed, ok := any(ch).(interface{ CompositionIndex() (int, bool) }); ok {
					i, found := indexed.CompositionIndex()
					if allOf && !insideSibling && found && i == 0 && hasNormalizedSiblings(schema) {
						// Doctor reads the authored schema. The first synthetic
						// branch has no separate path or graph node.
						ensureSchemaChangeNode(schema)
						t.visitSchema(context.WithValue(ctx, v3.Context, ch), schema, true)
						continue
					}
					if found && i >= 0 && i < len(branches) && branches[i] != nil {
						processSchema(ch, branches[i].SchemaForRead())
						continue
					}
				}
				// Older libopenapi releases only expose the changed objects.
				ProcessSlice(ctx, ch, t)
			}
		}
		processBranches(changes.AnyOfChanges, schema.AnyOfForRead, false)
		processBranches(changes.OneOfChanges, schema.OneOfForRead, false)
		processBranches(changes.AllOfChanges, schema.AllOfForRead, true)
		processBranches(changes.PrefixItemsChanges, schema.PrefixItemsForRead, false)

		// discriminator
		if changes.DiscriminatorChanges != nil {
			nCtx = context.WithValue(ctx, v3.Context, changes.DiscriminatorChanges)
			PushChanges(nCtx, schema, &model.DiscriminatorChanges{})
		}

		// contains
		if changes.ContainsChanges != nil {
			if contains := schema.ContainsForRead(); contains != nil {
				processSchema(changes.ContainsChanges, contains.SchemaForRead())
			}
		}

		// if
		if changes.IfChanges != nil {
			if ifSchema := schema.IfForRead(); ifSchema != nil {
				processSchema(changes.IfChanges, ifSchema.SchemaForRead())
			}
		}

		// else
		if changes.ElseChanges != nil {
			if elseSchema := schema.ElseForRead(); elseSchema != nil {
				processSchema(changes.ElseChanges, elseSchema.SchemaForRead())
			}
		}

		// then
		if changes.ThenChanges != nil {
			if thenSchema := schema.ThenForRead(); thenSchema != nil {
				processSchema(changes.ThenChanges, thenSchema.SchemaForRead())
			}
		}

		// not
		if changes.NotChanges != nil {
			if notSchema := schema.NotForRead(); notSchema != nil {
				processSchema(changes.NotChanges, notSchema.SchemaForRead())
			}
		}

		// xml
		if changes.XMLChanges != nil && schema.XML != nil {
			nCtx = context.WithValue(ctx, v3.Context, changes.XMLChanges)
			schema.XML.Travel(nCtx, t)
		}

		// external doc
		if changes.ExternalDocChanges != nil && schema.ExternalDocs != nil {
			nCtx = context.WithValue(ctx, v3.Context, changes.ExternalDocChanges)
			PushChanges(nCtx, schema, &model.ExternalDocChanges{})
		}

		// property names
		if changes.PropertyNamesChanges != nil {
			if propertyNames := schema.PropertyNamesForRead(); propertyNames != nil {
				processSchema(changes.PropertyNamesChanges, propertyNames.SchemaForRead())
			}
		}

		// unevaluated items
		if changes.UnevaluatedItemsChanges != nil {
			if unevaluatedItems := schema.UnevaluatedItemsForRead(); unevaluatedItems != nil {
				processSchema(changes.UnevaluatedItemsChanges, unevaluatedItems.SchemaForRead())
			}
		}

		dependentSchemas := schema.DependentSchemasForRead()
		if len(changes.DependentSchemasChanges) > 0 && dependentSchemas != nil {
			for k, v := range changes.DependentSchemasChanges {
				if sc := dependentSchemas.GetOrZero(k); sc != nil {
					processSchema(v, sc.SchemaForRead())
				}
			}
		}

		patternProperties := schema.PatternPropertiesForRead()
		if len(changes.PatternPropertiesChanges) > 0 && patternProperties != nil {
			for k, v := range changes.PatternPropertiesChanges {
				if sc := patternProperties.GetOrZero(k); sc != nil {
					processSchema(v, sc.SchemaForRead())
				}
			}
		}

		properties := schema.PropertiesForRead()
		if len(changes.SchemaPropertyChanges) > 0 && properties != nil {
			for k, v := range changes.SchemaPropertyChanges {
				if sc := properties.GetOrZero(k); sc != nil {
					processSchema(v, sc.SchemaForRead())
				}
			}
		}

		if changes.UnevaluatedPropertiesChanges != nil {
			unevaluatedProperties := schema.UnevaluatedPropertiesForRead()
			if unevaluatedProperties != nil && unevaluatedProperties.Value != nil &&
				unevaluatedProperties.Value.IsA() {
				processSchema(changes.UnevaluatedPropertiesChanges, unevaluatedProperties.A.SchemaForRead())
			} else {
				nCtx = context.WithValue(ctx, v3.Context, changes.UnevaluatedPropertiesChanges)
				PushChanges(nCtx, schema, &model.SchemaChanges{})
			}
		}

		if changes.ItemsChanges != nil {
			items := schema.ItemsForRead()
			if items != nil && items.Value != nil && items.Value.IsA() {
				processSchema(changes.ItemsChanges, items.A.SchemaForRead())
			} else {
				nCtx = context.WithValue(ctx, v3.Context, changes.ItemsChanges)
				PushChanges(nCtx, schema, &model.ItemsChanges{})
			}
		}

		if changes.AdditionalPropertiesChanges != nil {
			additionalProperties := schema.AdditionalPropertiesForRead()
			if additionalProperties != nil && additionalProperties.Value != nil &&
				additionalProperties.Value.IsA() {
				processSchema(changes.AdditionalPropertiesChanges, additionalProperties.A.SchemaForRead())
			} else {
				nCtx = context.WithValue(ctx, v3.Context, changes.AdditionalPropertiesChanges)
				PushChanges(nCtx, schema, &model.SchemaChanges{})
			}
		}
		if changes.ExtensionChanges != nil {
			HandleExtensions(ctx, schema, changes.ExtensionChanges)
		}
	}
}

func hasNormalizedSiblings(s *v3.Schema) bool {
	if s.Value == nil || s.Value.GoLow() == nil {
		return false
	}
	proxy := s.Value.GoLow().ParentProxy
	if !proxy.IsTransformedRefWithSiblings() {
		return false
	}
	// An allOf with only the reference has no sibling member.
	wrapper := proxy.GetTransformedRefAllOfSchema()
	return wrapper != nil && len(wrapper.Content) >= 2 && len(wrapper.Content[1].Content) == 2
}

func ensureSchemaChangeNode(schema *v3.Schema) {
	if schema == nil || schema.GetNode() != nil {
		return
	}
	parent := schema.GetNodeParent()
	if parent == nil || parent.GetNode() == nil {
		return
	}
	id := schema.GenerateJSONPath()
	if id == "" {
		return
	}
	label := schema.Name
	if label == "" {
		label = schema.GetKeyValue()
	}
	if label == "" {
		label = schema.GetPathSegment()
	}
	if label == "" {
		label = "schema"
	}
	node := v3.NewSyntheticNode(id, parent.GetNode().Id, label, "schema")
	node.DrInstance = schema
	node.Value = schema.GetValueNode()
	if schema.GetValueNode() != nil {
		node.ValueLine = schema.GetValueNode().Line
	}
	schema.SetNode(node)

	parentNode := parent.GetNode()
	for _, child := range parentNode.Children {
		if child != nil && child.Id == node.Id {
			return
		}
	}
	parentNode.Children = append(parentNode.Children, node)
}
