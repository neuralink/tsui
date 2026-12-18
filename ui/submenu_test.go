package ui

import (
	"fmt"
	"strings"
	"testing"
)

func TestSubmenuRenderEmpty(t *testing.T) {
	var submenu Submenu
	if got := submenu.Render(true, 20, 45); got != "" {
		t.Fatalf("empty menu rendered %q", got)
	}
}

func TestSubmenuRenderWithNoRoom(t *testing.T) {
	// The main menu previews the selected item's submenu, so a terminal too
	// short to fit any item still renders it.
	var submenu Submenu
	submenu.SetItems([]SubmenuItem{
		&ToggleableSubmenuItem{LabeledSubmenuItem: LabeledSubmenuItem{Label: "None"}, IsActive: true},
		&DividerSubmenuItem{},
	})

	if rendered := submenu.Render(false, 0, 40); rendered == "" {
		t.Fatal("expected an overflow indicator")
	}
}

type countingItem struct {
	LabeledSubmenuItem
	renders int
}

func (item *countingItem) render(bool, bool, bool, int) string {
	item.renders++
	return item.Label
}

func TestSubmenuRenderScrolled(t *testing.T) {
	offscreen := &countingItem{}
	items := make([]SubmenuItem, 1000)
	for i := range items {
		items[i] = offscreen
	}
	items[498] = &LabeledSubmenuItem{Label: "clipped"}
	items[499] = &LabeledSubmenuItem{Label: "previous"}
	items[500] = &LabeledSubmenuItem{Label: "selected", AdditionalLabel: "wraps"}
	submenu := Submenu{items: items, cursor: 500}

	// Three lines of content between the two overflow indicators.
	want := []string{"...", "previous", "selected", "wraps", "..."}
	lines := strings.Split(submenu.Render(true, 5, 12), "\n")
	if len(lines) != len(want) {
		t.Fatalf("got %d lines, want %d", len(lines), len(want))
	}
	for i, label := range want {
		if !strings.Contains(lines[i], label) {
			t.Errorf("line %d = %q, want %q", i, lines[i], label)
		}
	}
	if offscreen.renders > 2 {
		t.Errorf("rendered %d items beyond the scroll range, want at most one per side", offscreen.renders)
	}
}

func BenchmarkSubmenuRender(b *testing.B) {
	for _, size := range []int{10, 100, 1000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			items := make([]SubmenuItem, size)
			for i := range items {
				items[i] = &LabeledSubmenuItem{Label: fmt.Sprintf("device-%d", i), AdditionalLabel: "Linux"}
			}
			submenu := Submenu{items: items, cursor: size / 2}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				submenu.Render(true, 20, 45)
			}
		})
	}
}
