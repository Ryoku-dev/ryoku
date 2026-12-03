package ui

import "testing"

func TestStorePreviewWindowKeepsSelectionReachable(t *testing.T) {
	cases := []struct {
		count, selected, capacity int
		start, end                int
	}{
		{10, 0, 3, 0, 3},
		{10, 5, 3, 4, 7},
		{10, 9, 3, 7, 10},
		{10, 9, 0, 9, 10},
		{2, 1, 7, 0, 2},
	}
	for _, tc := range cases {
		start, end := storePreviewWindow(tc.count, tc.selected, tc.capacity)
		if start != tc.start || end != tc.end {
			t.Errorf("window(%d, %d, %d) = [%d, %d), want [%d, %d)", tc.count, tc.selected, tc.capacity, start, end, tc.start, tc.end)
		}
	}
}
