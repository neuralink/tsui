package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const appmenuItemWidth = 38

// An item in the main menu, containing a submenu.
type AppmenuItem struct {
	// The text to be displayed for this menu item.
	Label string
	// An extra label shown on the right side. Will be shown in a muted color.
	AdditionalLabel string
	// Submenu that this item reveals.
	Submenu Submenu
}

func (i *AppmenuItem) render(isSelected bool, isAnySubmenuOpen bool) string {
	style := lipgloss.NewStyle()

	if isSelected {
		if isAnySubmenuOpen {
			style = style.
				Background(DarkGray)
		} else {
			style = style.
				Background(Primary).
				Foreground(Black)
		}
	} else {
		if isAnySubmenuOpen {
			style = style.
				Faint(true)
		} // else unstyled
	}

	content := RenderSplit(
		" "+i.Label,
		style.
			Faint(true).
			Render(i.AdditionalLabel),
		appmenuItemWidth-3,
		style,
	)
	arrow := style.
		Padding(0, 1).
		Render(">")
	return content + arrow
}

// A state container for the main application menu.
// Each menu item contains a submenu which can be opened and closed.
type Appmenu struct {
	// List of menu items.
	items []*AppmenuItem
	// Current menu item index.
	cursor int
	// Whether the selected submenu is open.
	isOpen bool
}

// Render the menu to a string.
func (appmenu *Appmenu) Render(height int, width int) string {
	if len(appmenu.items) == 0 {
		return ""
	}
	if width <= 0 {
		return ""
	}

	var s strings.Builder

	for i, item := range appmenu.items {
		if i > 0 {
			s.WriteByte('\n')
		}
		s.WriteString(item.render(i == appmenu.cursor, appmenu.isOpen))
	}

	// An open submenu shows the selected item's child submenu next to it even before
	// it's focused, so hide the appmenu if all three columns don't fit.
	submenu := &appmenu.items[appmenu.cursor].Submenu
	if appmenu.isOpen && submenu.selectedChildSubmenu() != nil && width < appmenuItemWidth+minSubmenuItemWidth*2 {
		return submenu.Render(appmenu.isOpen, height, width)
	}

	submenuWidth := max(0, width-appmenuItemWidth)

	// Render the submenu to the right of the appmenu.
	return lipgloss.JoinHorizontal(lipgloss.Top,
		s.String(),
		submenu.Render(appmenu.isOpen, height, submenuWidth))
}

// Move the cursor to the next selectable item in the currently active menu.
func (appmenu *Appmenu) CursorDown() {
	if appmenu.isOpen {
		// Move the cursor in the submenu.
		appmenu.items[appmenu.cursor].Submenu.CursorDown()
	} else {
		// Move the cursor in the appmenu.
		if appmenu.cursor < len(appmenu.items)-1 {
			appmenu.cursor++
		}
	}
}

// Move the cursor to the previous selectable item in the currently active menu.
func (appmenu *Appmenu) CursorUp() {
	if appmenu.isOpen {
		// Move the cursor in the submenu.
		appmenu.items[appmenu.cursor].Submenu.CursorUp()
	} else {
		// Move the cursor in the appmenu.
		if appmenu.cursor > 0 {
			appmenu.cursor--
		}
	}
}

// Set the items list and ensure the cursor is within bounds.
func (appmenu *Appmenu) SetItems(items []*AppmenuItem) {
	appmenu.items = items
	appmenu.clampCursor()
}

// Keep the selection only while the user is browsing this submenu.
func (appmenu *Appmenu) SetSubmenuItems(item *AppmenuItem, items []SubmenuItem) {
	if !appmenu.isOpen || appmenu.items[appmenu.cursor] != item {
		item.Submenu.items = items
		item.Submenu.ResetCursor()
		return
	}
	if !item.Submenu.replaceItems(items) {
		// Enter should reopen the menu, not activate the item that took its place.
		appmenu.CloseSubmenu()
	}
}

// Ensure the cursor is within bounds.
func (appmenu *Appmenu) clampCursor() {
	if len(appmenu.items) == 0 {
		appmenu.cursor = 0
		appmenu.isOpen = false
		return
	}

	if appmenu.cursor > len(appmenu.items)-1 {
		appmenu.cursor = len(appmenu.items) - 1
	}
}

// If a submenu is open, activate the item in the submenu.
// Otherwise, open the currently selected submenu.
func (appmenu *Appmenu) Activate() tea.Cmd {
	if appmenu.isOpen {
		// Activate the item in the submenu.
		return appmenu.items[appmenu.cursor].Submenu.Activate()
	} else if len(appmenu.items) > 0 {
		// Open the submenu.
		appmenu.isOpen = true
	}
	return nil
}

// Open the child submenu for the selected submenu item, if one exists.
func (appmenu *Appmenu) OpenChildSubmenu() bool {
	if !appmenu.isOpen || len(appmenu.items) == 0 {
		return false
	}

	return appmenu.items[appmenu.cursor].Submenu.OpenChildSubmenu()
}

// Close the child submenu for the selected submenu item, if one is open.
func (appmenu *Appmenu) CloseChildSubmenu() bool {
	if !appmenu.isOpen || len(appmenu.items) == 0 {
		return false
	}

	return appmenu.items[appmenu.cursor].Submenu.CloseChildSubmenu()
}

// Returns true if a submenu is currently open.
func (appmenu *Appmenu) IsSubmenuOpen() bool {
	return appmenu.isOpen
}

// Close the submenu.
func (appmenu *Appmenu) CloseSubmenu() {
	appmenu.isOpen = false
	if len(appmenu.items) == 0 {
		return
	}
	appmenu.items[appmenu.cursor].Submenu.ResetCursor()
}
