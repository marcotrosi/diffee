package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ivSetup runs the same pipeline as main() on testdir/a and testdir/b
// and returns an interactive model with the given screen size.
func ivSetup(t *testing.T, width, height int) *ivModel {
	t.Helper()
	t.Cleanup(func() { applySettings(ivSettings{}); Arg_Interactive = false }) // all settings off for the next test
	setNoColor()
	Arg_Interactive = true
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
	m := ivSetup(t, 80, 7) // 4 tree lines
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

// ivJumpSequence presses the key count times and returns where the cursor landed each time
func ivJumpSequence(m *ivModel, key string, count int) []string {
	var Result []string
	for i := 0; i < count; i++ {
		ivKeys(m, key)
		Result = append(Result, ivCurrentName(m))
	}
	return Result
}

func ivExpect(t *testing.T, got []string, want []string) {
	t.Helper()
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("\ngot:  %v\nwant: %v", got, want)
	}
}

func TestInteractiveNextDiff(t *testing.T) {
	m := ivSetup(t, 80, 30)
	// the cursor starts on "bar", which is the first difference, so n goes to the second one
	got := ivJumpSequence(m, "n", 8)
	ivExpect(t, got, []string{"blub", "foo", "one/somefile", "potato/", "super/", "trouper", "trouper/", "bar"})
	if m.Message != "continued at top" {
		t.Fatalf("expected wrap message, got %q", m.Message)
	}
	if !m.Expanded[ivIndexOf(m, "one/")] {
		t.Fatalf("one/ should have been opened by the jump")
	}
	t.Log("\n" + strings.Join(ivScreen(m), "\n"))
}

func TestInteractivePrevDiff(t *testing.T) {
	m := ivSetup(t, 80, 30)
	got := ivJumpSequence(m, "N", 3)
	ivExpect(t, got, []string{"trouper/", "trouper", "super/"})
}

func TestInteractiveJumpFromInsideOrphanFolder(t *testing.T) {
	m := ivSetup(t, 80, 30)
	m.jumpTo(ivIndexOf(m, "potato/trouper")) // inside the orphan folder potato/
	ivKeys(m, "n")
	if got := ivCurrentName(m); got != "super/" {
		t.Fatalf("n from inside potato/ should go to super/, got %q", got)
	}
	m.jumpTo(ivIndexOf(m, "potato/trouper"))
	ivKeys(m, "N")
	if got := ivCurrentName(m); got != "one/somefile" {
		t.Fatalf("N from inside potato/ should go to one/somefile, got %q", got)
	}
}

func TestInteractiveJumpCaseSensitive(t *testing.T) {
	Arg_CaseSensitive = true
	defer func() { Arg_CaseSensitive = false }()
	m := ivSetup(t, 80, 30)
	got := ivJumpSequence(m, "n", 3)
	ivExpect(t, got, []string{"blub", "foo", "myfile.txt"})
}

func TestInteractiveJumpTime(t *testing.T) {
	Arg_Time = true
	defer func() { Arg_Time = false }()
	m := ivSetup(t, 80, 30)
	got := ivJumpSequence(m, "n", 4)
	ivExpect(t, got, []string{"blub", "foo", "hello.txt", "myfile.txt"})
}

func TestInteractiveJumpNoDifferences(t *testing.T) {
	Arg_Same = true // only same entries are shown, so nothing to jump to
	defer func() { Arg_Same = false }()
	m := ivSetup(t, 80, 30)
	ivKeys(m, "n")
	if m.Message != "no differences" {
		t.Fatalf("expected 'no differences', got %q", m.Message)
	}
	ivKeys(m, "j")
	if m.Message != "" {
		t.Fatalf("message should be cleared by the next key")
	}
}

func ivIndexOf(m *ivModel, normpath string) int {
	for i, E := range *m.Contents {
		if E.NormPath == normpath {
			return i
		}
	}
	return -1
}

func TestInteractiveColorsContentDiffByDefault(t *testing.T) {
	m := ivSetup(t, 80, 30)
	// ivSetup turns colors off, use a recognizable style for differing content
	Saved := StyleDiff
	StyleDiff = lipgloss.NewStyle().Underline(true)
	defer func() { StyleDiff = Saved }()

	Bar   := &(*m.Contents)[ivIndexOf(m, "bar")]
	Hello := &(*m.Contents)[ivIndexOf(m, "hello.txt")]
	if !strings.Contains(decorateText(Bar, "left"), "\x1b[") {
		t.Fatalf("bar differs, it should be styled in interactive mode without -c: %q", decorateText(Bar, "left"))
	}
	if strings.Contains(decorateText(Hello, "left"), "\x1b[") {
		t.Fatalf("hello.txt is the same, it should not be styled: %q", decorateText(Hello, "left"))
	}

	Arg_Interactive = false // static output: still only with -c
	if strings.Contains(decorateText(Bar, "left"), "\x1b[") {
		t.Fatalf("static output without -c should not style content differences")
	}
}

func TestInteractiveInfoWithoutC(t *testing.T) {
	Arg_Info = true
	defer func() { Arg_Info = false }()
	m := ivSetup(t, 80, 30)
	Bar := &(*m.Contents)[ivIndexOf(m, "bar")]
	if got := ansi.Strip(decorateText(Bar, "left")); got != "bar (differs at byte 1)" {
		t.Fatalf("expected the position with -i -n, got %q", got)
	}
}

func ivRowNames(m *ivModel) []string {
	var Names []string
	for _, row := range m.Rows {
		Names = append(Names, (*m.Contents)[row.Index].NormPath)
	}
	return Names
}

func ivHasRow(m *ivModel, normpath string) bool {
	for _, n := range ivRowNames(m) {
		if n == normpath {
			return true
		}
	}
	return false
}

func TestInteractiveToggleDiffSame(t *testing.T) {
	m := ivSetup(t, 80, 30)
	ivKeys(m, "d")
	if !Arg_Diff || ivHasRow(m, "hello.txt") || !ivHasRow(m, "bar") {
		t.Fatalf("d should show only differences: %v", ivRowNames(m))
	}
	ivKeys(m, "m") // switches d off
	if Arg_Diff || !Arg_Same || ivHasRow(m, "bar") || !ivHasRow(m, "hello.txt") {
		t.Fatalf("m should show only same entries and turn d off: %v", ivRowNames(m))
	}
	ivKeys(m, "m")
	if Arg_Same || !ivHasRow(m, "bar") || !ivHasRow(m, "hello.txt") {
		t.Fatalf("m again should turn the filter off: %v", ivRowNames(m))
	}
}

func TestInteractiveToggleOrphanGroup(t *testing.T) {
	m := ivSetup(t, 80, 30)
	ivKeys(m, "o", "<")
	if Arg_Orphans || !Arg_LeftOrphans {
		t.Fatalf("< should replace o")
	}
	ivExpect(t, ivRowNames(m), []string{"one/", "potato/", "trouper"})
	ivKeys(m, ">")
	ivExpect(t, ivRowNames(m), []string{"blub", "super/", "trouper/"})
}

func TestInteractiveCursorStaysOrGoesUp(t *testing.T) {
	m := ivSetup(t, 80, 30)
	m.moveCursorTo(ivIndexOf(m, "foo"))
	ivKeys(m, "d")
	if got := ivCurrentName(m); got != "foo" {
		t.Fatalf("cursor should stay on foo, got %q", got)
	}
	ivKeys(m, "d") // all back
	m.moveCursorTo(ivIndexOf(m, "hello.txt"))
	ivKeys(m, "d") // hello.txt disappears, the nearest entry above is foo
	if got := ivCurrentName(m); got != "foo" {
		t.Fatalf("cursor should go to the entry above (foo), got %q", got)
	}
}

func TestInteractiveSwitchToContentLoadsIt(t *testing.T) {
	Arg_Size = true // start with -s: contents are not compared
	m := ivSetup(t, 80, 30)
	Bar := &(*m.Contents)[ivIndexOf(m, "bar")]
	if m.ContentLevel != 0 || Bar.IsDiff {
		t.Fatalf("with -s the contents should not be compared at the start")
	}
	ivKeys(m, "c")
	if m.ContentLevel != 1 || !Bar.IsDiff {
		t.Fatalf("c should compare the contents now")
	}
	ivKeys(m, "i") // info needs the position of the first difference
	if got := ansi.Strip(decorateText(Bar, "left")); got != "bar (differs at byte 1)" {
		t.Fatalf("i should load the positions, got %q", got)
	}
}

func TestInteractiveToggleEmptyFoldersLoadsThem(t *testing.T) {
	m := ivSetup(t, 80, 30)
	m.jumpTo(ivIndexOf(m, "one/two/three/four/five/six/"))
	ivKeys(m, "Z")
	if ivHasRow(m, "one/two/three/four/five/six/") || !m.EmptyFoldersOK {
		t.Fatalf("Z should hide six/ (empty on disk): %v", ivRowNames(m))
	}
}

func TestInteractiveResetToStart(t *testing.T) {
	Arg_Diff = true
	m := ivSetup(t, 80, 30)
	ivKeys(m, "m", "x", "s", "0")
	if !Arg_Diff || Arg_Same || Arg_Swap || Arg_Size {
		t.Fatalf("0 should restore the start settings")
	}
	if m.Message == "" {
		t.Fatalf("0 should show a message")
	}
}

func TestInteractiveSwapAndColorsAndFlagsLine(t *testing.T) {
	m := ivSetup(t, 80, 30)
	ivKeys(m, "x")
	Line := ivScreen(m)[2] // second tree line: "░░░░" left, "blub" right before swapping
	if !strings.HasPrefix(Line, "├── blub") {
		t.Fatalf("x should swap the sides: %q", Line)
	}
	ivKeys(m, "C") // colors were off (ivSetup), now on
	if !ColorOn || !strings.Contains(m.View().Content, "\x1b[") {
		t.Fatalf("C should turn colors on")
	}
	ivKeys(m, "d", "O", "e")
	Screen := ivScreen(m)
	Flags := Screen[len(Screen)-2]
	if !strings.Contains(Flags, "flags: -d -O -e -x") || !strings.Contains(Flags, "compare: content") {
		t.Fatalf("unexpected flags line: %q", Flags)
	}
}

func TestInteractiveOpenCloseAll(t *testing.T) {
	m := ivSetup(t, 80, 30)
	Top := len(m.Rows)
	ivKeys(m, "+")
	Visible := 0
	for i := 1; i < len(*m.Contents); i++ {
		if (*m.Contents)[i].Visible {
			Visible++
		}
	}
	if len(m.Rows) != Visible {
		t.Fatalf("+ should open all folders: %d rows, %d visible entries", len(m.Rows), Visible)
	}
	m.moveCursorTo(ivIndexOf(m, "one/two/three/"))
	ivKeys(m, "-")
	if len(m.Rows) != Top {
		t.Fatalf("- should close all folders")
	}
	if got := ivCurrentName(m); got != "one/" {
		t.Fatalf("after - the cursor should be on the top level folder one/, got %q", got)
	}
}

func TestInteractiveRecursiveOpenClose(t *testing.T) {
	m := ivSetup(t, 80, 30)
	m.moveCursorTo(ivIndexOf(m, "one/"))
	ivKeys(m, "L")
	if !ivHasRow(m, "one/two/three/four/five/six/") {
		t.Fatalf("L should open one/ and everything below it: %v", ivRowNames(m))
	}
	m.moveCursorTo(ivIndexOf(m, "one/somefile"))
	ivKeys(m, "H") // on a file: closes the parent folder recursively
	if ivHasRow(m, "one/somefile") || ivCurrentName(m) != "one/" {
		t.Fatalf("H on a file should close its folder and go there: %v", ivRowNames(m))
	}
	ivKeys(m, "l") // one/ opens again, but two/ ... were closed by H
	if ivHasRow(m, "one/two/three/") {
		t.Fatalf("H should have closed the folders below one/ too")
	}
}

func TestInteractiveHelp(t *testing.T) {
	m := ivSetup(t, 80, 40)
	ivKeys(m, "?")
	if !m.ShowHelp || !strings.Contains(strings.Join(ivScreen(m), "\n"), "only left / only right orphans") {
		t.Fatalf("? should show the help")
	}
	ivKeys(m, "d") // any key closes the help and does nothing else
	if m.ShowHelp || Arg_Diff {
		t.Fatalf("a key should only close the help")
	}
	t.Log("\n" + strings.Join(ivScreen(m), "\n"))
}

func TestInteractiveEverythingFilteredOut(t *testing.T) {
	m := ivSetup(t, 80, 10)
	ivKeys(m, "Y", "B") // younger AND bigger on the right: no file in testdir is both
	if len(m.Rows) != 0 {
		t.Fatalf("expected an empty tree, got %v", ivRowNames(m))
	}
	ivKeys(m, "j", "n", "l", "h", "L", "H", "+", "-", "G", "?") // must not crash
	if !m.ShowHelp {
		t.Fatalf("? should work even when nothing is shown")
	}
}
