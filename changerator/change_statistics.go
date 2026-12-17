// Copyright 2023-2025 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package changerator

import (
	"github.com/pb33f/doctor/changerator/renderer"
	"github.com/pb33f/libopenapi/what-changed/model"
)

type ChangeStatistics struct {
	Additions     int
	Modifications int
	Deletions     int
}

// Calculatoratron counts the same distinct edits as the report. A
// graph-only caller may provide changed nodes without a document report.
func (t *Changerator) Calculatoratron() *ChangeStatistics {
	changes := t.DeduplicateChanges()
	if t.ChangeReport == nil && (t.Config == nil || t.Config.DocumentChanges == nil) {
		for _, node := range t.ChangedNodes {
			if node == nil {
				continue
			}
			for _, group := range node.GetChanges() {
				if group != nil {
					changes = append(changes, group.GetAllChanges()...)
				}
			}
		}
		changes = renderer.DeduplicateChanges(changes)
	}
	stats := new(ChangeStatistics)
	for _, ch := range changes {
		switch ch.ChangeType {
		case model.Modified:
			stats.Modifications++
		case model.ObjectRemoved, model.PropertyRemoved:
			stats.Deletions++
		case model.ObjectAdded, model.PropertyAdded:
			stats.Additions++
		}
	}
	return stats
}
