package main

import "fmt"

// A joint follows a part on its own plane. The artist can stack parts in
// either order, so check the graph after reading all layer IDs.
func studioCheckRig(layers []studioLayer) error {
	parts := make(map[string]*studioLayer, len(layers))
	for i := range layers {
		parts[layers[i].ID] = &layers[i]
	}
	for i := range layers {
		part := &layers[i]
		for _, v := range []*float64{part.PivotX, part.PivotY} {
			if v != nil && !sceneRange(*v, 0, 1) {
				return fmt.Errorf("pivot on %s must be between 0 and 1", part.ID)
			}
		}
		for n := 0; part.ParentPart != ""; n++ {
			parent := parts[part.ParentPart]
			if parent == nil || parent.Plane != part.Plane {
				return fmt.Errorf("parentPart on %s must name another layer on %s", part.ID, part.Plane)
			}
			if n >= len(layers) || parent.ID == layers[i].ID {
				return fmt.Errorf("the puppet links on %s form a loop", layers[i].ID)
			}
			part = parent
		}
	}
	return nil
}

// Removing a part or moving it between planes releases its dependants.
// Check only existing links here so invalid new links still report an error.
func studioReleaseParts(before []studioLayer, doc map[string]any) {
	layers, _ := doc["layers"].([]any)
	for _, part := range before {
		if part.ParentPart == "" {
			continue
		}
		self, _ := studioStep(layers, part.ID)
		child, _ := self.(map[string]any)
		if child["parentPart"] != part.ParentPart {
			continue
		}
		prev, _ := studioStep(layers, part.ParentPart)
		parent, _ := prev.(map[string]any)
		if parent == nil || parent["plane"] != child["plane"] {
			delete(child, "parentPart")
		}
	}
}
