package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// ivSetup runs the same pipeline as main() on testdir/a and testdir/b
// and returns an interactive model with the given screen size.
func ivSetup(t *testing.T, width, height int) *ivModel {
	t.Helper()
	setNoColor()
	var Paths   []PathPair
	var Entries []Entry
	getUnionSetOfDirContents("testdir/a/", "testdir/b/", &Paths)
	getDirContentInformation("testdir/a/", "testdir/b/", &Paths, &Entries)
	selectEntries(&Entries)
	m := newIvModel(&Entries)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return m
}

func ivKeys(m *ivModel, keys ...string) {
	for _, k := range keys {
		var Msg tea.KeyPressMsg
		switch k {
		case "ctrl+d":
			Msg = tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
		case "ctrl+u":
			Msg = tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
		default:
			Msg = tea.KeyPressMsg{Code: rune(k[0]), Text: k}
		}
		m.Update(Msg)
	}
}

func ivScreen(m *ivModel) []string {
	return strings.Split(ansi.Strip(m.View().Content), "\n")
}

func ivCurrentName(m *ivModel) string {
	return (*m.Contents)[m.Rows[m.Cursor].Index].NormPath
}

func TestInteractiveScreenSize(t *testing.T) {
	m := ivSetup(t, 80, 12)
	Lines := ivScreen(m)
	if len(Lines) != 12 {
		t.Fatalf("expected 12 lines, got %d", len(Lines))
	}
	for i, l := range Lines {
		if W := ansi.StringWidth(l); W != 80 {
			t.Errorf("line %d has width %d, expected 80: %q", i, W, l)
		}
	}
	t.Log("\n" + strings.Join(Lines, "\n"))
}

func TestInteractiveFoldersClosedAtStart(t *testing.T) {
	m := ivSetup(t, 80, 30)
	for _, row := range m.Rows {
		if strings.Contains((*m.Contents)[row.Index].NormPath[:len((*m.Contents)[row.Index].NormPath)-1], "/") {
			t.Errorf("only top level entries expected at start, got %q", (*m.Contents)[row.Index].NormPath)
		}
	}
}

func TestInteractiveOpenCloseAndParent(t *testing.T) {
	m := ivSetup(t, 80, 30)
	Start := len(m.Rows)

	// go to "one/", open it
	for ivCurrentName(m) != "one/" {
		ivKeys(m, "j")
	}
	ivKeys(m, "l")
	if len(m.Rows) <= Start {
		t.Fatalf("opening one/ should add rows")
	}
	// l on an open folder moves to its first child
	ivKeys(m, "l")
	if got := ivCurrentName(m); got != "one/somefile" {
		t.Fatalf("expected cursor on one/somefile, got %q", got)
	}
	// h on a file goes to the parent folder
	ivKeys(m, "h")
	if got := ivCurrentName(m); got != "one/" {
		t.Fatalf("expected cursor on one/, got %q", got)
	}
	// h on an open folder closes it
	ivKeys(m, "h")
	if len(m.Rows) != Start {
		t.Fatalf("closing one/ should restore %d rows, got %d", Start, len(m.Rows))
	}
	if got := ivCurrentName(m); got != "one/" {
		t.Fatalf("cursor should stay on one/, got %q", got)
	}
	t.Log("\n" + strings.Join(ivScreen(m), "\n"))
}

func TestInteractiveScrolling(t *testing.T) {
	m := ivSetup(t, 80, 6) // 4 tree lines
	// open one/ and the folder chain two/ ... six/ below it to get a long tree
	for ivCurrentName(m) != "one/" {
		ivKeys(m, "j")
	}
	ivKeys(m, "l", "j", "j") // open one/, go to one/two/
	for i := 0; i < 4; i++ {
		ivKeys(m, "l", "l") // open the folder, go to its first child
	}
	if got := ivCurrentName(m); got != "one/two/three/four/five/six/" {
		t.Fatalf("expected cursor on six/, got %q", got)
	}
	ivKeys(m, "G")
	if m.Cursor != len(m.Rows)-1 {
		t.Fatalf("G should go to the last row")
	}
	if m.Cursor < m.Offset || m.Cursor >= m.Offset+m.treeHeight() {
		t.Fatalf("cursor %d not on screen (offset %d, height %d)", m.Cursor, m.Offset, m.treeHeight())
	}
	ivKeys(m, "g")
	if m.Cursor != 0 || m.Offset != 0 {
		t.Fatalf("g should go to the top, cursor %d offset %d", m.Cursor, m.Offset)
	}
	ivKeys(m, "ctrl+d")
	if m.Cursor != 2 {
		t.Fatalf("ctrl+d should move half a page (2), got %d", m.Cursor)
	}
	ivKeys(m, "k", "k", "k", "k")
	if m.Cursor != 0 {
		t.Fatalf("k must not go above the first row, got %d", m.Cursor)
	}
	t.Log("\n" + strings.Join(ivScreen(m), "\n"))
}

func TestInteractiveQuit(t *testing.T) {
	m := ivSetup(t, 80, 10)
	_, Cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if Cmd == nil {
		t.Fatalf("q should return a quit command")
	}
	if _, ok := Cmd().(tea.QuitMsg); !ok {
		t.Fatalf("q should quit")
	}
}
