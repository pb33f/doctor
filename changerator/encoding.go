// Copyright 2023-2025 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package changerator

import (
	"context"
	"fmt"

	"github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/libopenapi/orderedmap"
	"github.com/pb33f/libopenapi/what-changed/model"
)

func (t *Changerator) VisitEncoding(ctx context.Context, obj *v3.Encoding) {
	if changes, ok := ctx.Value(v3.Context).(*model.EncodingChanges); ok {
		PushChanges(ctx, obj, &model.EncodingChanges{})
		t.visitEncodings(ctx, obj, obj.Encoding, obj.PrefixEncoding, obj.ItemEncoding, changes.EncodingChanges, changes.PrefixEncodingChanges, changes.ItemEncodingChanges)
		if changes.ExtensionChanges != nil {
			HandleExtensions(ctx, obj, changes.ExtensionChanges)
		}
		nCtx := ctx
		if changes.HeaderChanges != nil && obj.Headers != nil && obj.Headers.Len() > 0 {
			for k, v := range changes.HeaderChanges {
				if exp := obj.Headers.GetOrZero(k); exp != nil {
					nCtx = context.WithValue(ctx, v3.Context, v)
					exp.Travel(nCtx, t)
				}
			}
		}
	}
}

func (t *Changerator) visitEncodings(ctx context.Context, parent v3.Foundational, named *orderedmap.Map[string, *v3.Encoding], prefix []*v3.Encoding, item *v3.Encoding, byName map[string]*model.EncodingChanges, byPosition []*model.EncodingChanges, rest *model.EncodingChanges) {
	visit := func(obj *v3.Encoding, change *model.EncodingChanges) {
		if obj != nil && change != nil {
			obj.Travel(context.WithValue(ctx, v3.Context, change), t)
		}
	}
	for name, change := range byName {
		if named != nil {
			visit(named.GetOrZero(name), change)
		}
	}
	for _, change := range byPosition {
		// The comparison includes only changed positions, so use the source index.
		if change == nil || change.Index == nil || *change.Index < 0 {
			continue
		}
		i := *change.Index
		if i < len(prefix) {
			visit(prefix[i], change)
			continue
		}
		// Removed positions have no right-hand node. Keep their distinct paths.
		path := fmt.Sprintf("%s.prefixEncoding[%d]", parent.GenerateJSONPath(), i)
		PushChangesWithOverride(context.WithValue(ctx, v3.Context, change), parent, &model.EncodingChanges{}, "encoding", path)
	}
	visit(item, rest)
}
