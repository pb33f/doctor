// Copyright 2023-2025 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package changerator

import (
	"context"

	"github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/libopenapi/what-changed/model"
)

func (t *Changerator) VisitMediaType(ctx context.Context, obj *v3.MediaType) {
	if changes, ok := ctx.Value(v3.Context).(*model.MediaTypeChanges); ok {
		PushChanges(ctx, obj, &model.MediaTypeChanges{})
		nCtx := ctx

		if changes.SchemaChanges != nil && obj.SchemaProxy != nil && obj.SchemaProxy.Schema != nil {
			nCtx = context.WithValue(ctx, v3.Context, changes.SchemaChanges)
			obj.SchemaProxy.Schema.Travel(nCtx, t)
		}

		if changes.ItemSchemaChanges != nil && obj.ItemSchema != nil && obj.ItemSchema.Schema != nil {
			obj.ItemSchema.Schema.Travel(context.WithValue(ctx, v3.Context, changes.ItemSchemaChanges), t)
		}
		if changes.ExampleChanges != nil && obj.Examples != nil && obj.Examples.Len() > 0 {
			for k, v := range changes.ExampleChanges {
				if exp := obj.Examples.GetOrZero(k); exp != nil {
					nCtx = context.WithValue(ctx, v3.Context, v)
					exp.Travel(nCtx, t)
				}
			}
		}
		t.visitEncodings(ctx, obj, obj.Encoding, obj.PrefixEncoding, obj.ItemEncoding, changes.EncodingChanges, changes.PrefixEncodingChanges, changes.ItemEncodingChanges)
		if changes.ExtensionChanges != nil {
			HandleExtensions(ctx, obj, changes.ExtensionChanges)
		}
	}
}
