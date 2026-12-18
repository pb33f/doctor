// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package renderer

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/pb33f/libopenapi/what-changed/model"
)

// EditIdentity keeps distinct edits to one property (an enum add and remove)
// separate. Only repeated comparisons of the same edit collapse.
type EditIdentity struct {
	resource, path, property, original, modified string
	originalEncoded, newEncoded, reference       string
	parameterIn                                  string
	tupleSlot                                    int
	changeType                                   int
	breaking                                     bool
	// Changes without a semantic path are identified by their source position, or
	// by the change itself when that is unknown too.
	position  sourcePosition
	unlocated *model.Change
}

type sourcePosition struct {
	document                                         string
	originalLine, originalColumn, newLine, newColumn int
}

// DeduplicateChanges collapses repeated comparisons of one edit.
func DeduplicateChanges(changes []*model.Change) []*model.Change {
	seen := make(map[EditIdentity]bool, len(changes))
	deduplicated := make([]*model.Change, 0, len(changes))
	for _, ch := range changes {
		if ch == nil {
			continue
		}
		key := IdentityOf(ch)
		if seen[key] {
			continue
		}
		seen[key] = true
		deduplicated = append(deduplicated, ch)
	}
	return deduplicated
}

// IdentityOf returns the comparable key used by reports and graph placement.
// A source position identifies an unpathed edit or an unordered composition
// member. A tuple slot and a parameter location have explicit identities.
func IdentityOf(ch *model.Change) EditIdentity {
	if ch == nil {
		return EditIdentity{}
	}
	key := EditIdentity{
		parameterIn: ch.ParameterIn,
		resource:    ch.SchemaResource, path: ch.Path, property: ch.Property, original: ch.Original, modified: ch.New,
		originalEncoded: ch.OriginalEncoded, newEncoded: ch.NewEncoded,
		reference: ch.Reference, changeType: ch.ChangeType, breaking: ch.Breaking,
	}
	if ch.TupleIndex != nil {
		key.tupleSlot = *ch.TupleIndex + 1
	}
	if ch.Path == "" || (compositionMember(ch) && ch.TupleIndex == nil) {
		if position, ok := changePosition(ch.Context); ok {
			key.position = position
		} else {
			key.unlocated = ch
		}
	}
	return key
}

// An added or removed branch has its parent's path. The declaration
// position distinguishes different members of the same composition.
func compositionMember(ch *model.Change) bool {
	switch ch.Property {
	case "anyOf", "oneOf", "allOf", "prefixItems":
		return ch.ChangeType == model.ObjectAdded || ch.ChangeType == model.ObjectRemoved
	}
	return false
}

func changePosition(context *model.ChangeContext) (sourcePosition, bool) {
	if context == nil || (context.OriginalLine == nil && context.NewLine == nil) {
		return sourcePosition{}, false
	}
	value := func(number *int) int {
		if number == nil {
			return -1
		}
		return *number
	}
	return sourcePosition{
		document:       context.DocumentLocation,
		originalLine:   value(context.OriginalLine),
		originalColumn: value(context.OriginalColumn),
		newLine:        value(context.NewLine),
		newColumn:      value(context.NewColumn),
	}, true
}

// Hash produces a deterministic content digest for node-based callers.
// A nil path and missing position fall back to content there. IdentityOf
// retains separate unlocated rows in a report that lacks a graph.
func (key EditIdentity) Hash() string {
	h := sha256.New()
	fmt.Fprintf(h, "%q/%q/%q/%q/%q/%q/%q/%q/%q/%d/%d/%t/%q/%d/%d/%d/%d",
		key.resource, key.path, key.property, key.original, key.modified, key.originalEncoded, key.newEncoded, key.reference, key.parameterIn,
		key.tupleSlot, key.changeType, key.breaking, key.position.document, key.position.originalLine, key.position.originalColumn, key.position.newLine, key.position.newColumn)
	return hex.EncodeToString(h.Sum(nil))
}
