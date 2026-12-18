// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package changerator

import (
	"testing"

	v3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/testify/require"
)

func TestSchemaOwnersRequireUniqueMapping(t *testing.T) {
	one := &yaml.Node{Line: 1, Column: 1}
	other := &yaml.Node{Line: 1, Column: 1}
	a := &v3.Node{DrInstance: &v3.Schema{}, Value: one}
	b := &v3.Node{DrInstance: &v3.Schema{}, Value: other}
	nonSchema := &v3.Node{DrInstance: &v3.Parameter{}, Value: one}
	owners := schemaOwners([]*v3.Node{a, b, nonSchema, a})
	require.Same(t, a, owners[one])
	require.Same(t, b, owners[other])
	alias := &v3.Node{DrInstance: &v3.Schema{}, Value: one}
	owners = schemaOwners([]*v3.Node{a, b, alias, a})
	require.Nil(t, owners[one])
	require.Same(t, b, owners[other])
}
