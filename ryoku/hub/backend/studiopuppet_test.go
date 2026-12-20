package main

import (
	"strings"
	"testing"
)

func TestStudioPuppet(t *testing.T) {
	studioCLIHome(t)
	id, _ := studioTestCreate(t, "Rig")
	a, err := studioAdd(id, "shape", []string{"src=shape/square", "pivotX=0.5", "pivotY=0", "motion=puppet:0.4"})
	if err != nil || a.PivotY == nil || *a.PivotY != 0 {
		t.Fatalf("zero pivot lost: %v", err)
	}
	b, err := studioAdd(id, "shape", []string{"src=shape/circle", "parentPart=" + a.ID})
	if err != nil || b.ParentPart != a.ID {
		t.Fatalf("child: %v", err)
	}
	for _, pair := range []string{"parentPart=" + b.ID, "parentPart=" + a.ID, "parentPart=missing", "pivotY=1.2"} {
		if _, err := studioCommand([]string{"update", id, a.ID, pair}, strings.NewReader("")); err == nil {
			t.Fatalf("accepted %s", pair)
		}
	}
	studioSay(t, "remove", id, a.ID)
	p, _, err := studioLoad(id)
	if err != nil || len(p.Layers) != 1 || p.Layers[0].ParentPart != "" {
		t.Fatalf("orphaned rig: %v", err)
	}
}
