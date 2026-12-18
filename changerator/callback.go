// Copyright 2023-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package changerator

import (
	v3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/libopenapi/what-changed/model"
	"golang.org/x/net/context"
)

// VisitCallback places callback fields and extensions on their owner and visits changed expressions.
func (t *Changerator) VisitCallback(ctx context.Context, obj *v3.Callback) {
	if changes, ok := ctx.Value(v3.Context).(*model.CallbackChanges); ok && changes != nil {
		PushChanges(ctx, obj, &model.CallbackChanges{})
		if len(changes.ExpressionChanges) > 0 {
			ProcessMaps(ctx, changes.ExpressionChanges, obj.Expression, t)
		}
		HandleExtensions(ctx, obj, changes.ExtensionChanges)
	}
}
