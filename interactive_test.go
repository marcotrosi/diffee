package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Tests of the interactive mode, on the folders of test/ (see testtree_test.go).
// Most of them use navigation/ (at the start, all folders closed):
//
//   a_same.txt  b_differs.txt  c_only_left.txt  d_only_right.txt  deep/  folder_same/
//   folder_with_diffs/  only_left_folder/  only_right_folder/  z_last.txt

// ivOpen runs the pipeline like main() on a feature folder of a fresh copy of test/ and returns the
// interactive model with the given screen size, and the left and right folder (ending with "/").
// Options set before are used, all options are turned off again after the test.
func ivOpen(t *testing.T, feature string, width, height int) (*ivModel, string, string) {
	t.Helper()
	Tree := testTree(t)
	Arg_Interactive = true
	Entries := runPipeline(t, Tree, feature)
	setNoColor()
	m := newIvModel(Entries)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return m, Tree + "a/" + feature + "/", Tree + "b/" + feature + "/"
}

func ivKeys(m *ivModel, keys ...string) {
	for _, k := range keys {
		var Msg tea.KeyPressMsg
		switch k {
		case "space":
			Msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
		case "backspace":
			Msg = tea.KeyPressMsg{Code: tea.KeyBackspace}
		case "tab":
			Msg = tea.KeyPressMsg{Code: tea.KeyTab}
		case "enter":
			Msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		default:
			Msg = tea.KeyPressMsg{Code: rune(k[0]), Text: k}
		}
		m.Update(Msg)
	}
}

func ivScreen(m *ivModel) []string {
	return strings.Split(ansi.Strip(m.View().Content), "\n")
}

func ivStatus(m *ivModel) string {
	Screen := ivScreen(m)
	return strings.TrimSpace(Screen[len(Screen)-1])
}

func ivFlagsLine(m *ivModel) string {
	Screen := ivScreen(m)
	return Screen[len(Screen)-2]
}

func ivCursorLine(m *ivModel) string {
	return ivScreen(m)[1+m.Cursor-m.Offset]
}

func ivCurrentName(m *ivModel) string {
	return (*m.Contents)[m.Rows[m.Cursor].Index].NormPath
}

func ivIndexOf(m *ivModel, normpath string) int {
	for i, E := range *m.Contents {
		if E.NormPath == normpath {
			return i
		}
	}
	return -1
}

func ivEntry(m *ivModel, normpath string) *Entry {
	return &(*m.Contents)[ivIndexOf(m, normpath)]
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

// ivJumpSequence presses the key count times and returns where the cursor landed each time
func ivJumpSequence(m *ivModel, key string, count int) []string {
	var Result []string
	for i := 0; i < count; i++ {
		ivKeys(m, key)
		Result = append(Result, ivCurrentName(m))
	}
	return Result
}

func ivExpect(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("\ngot:  %v\nwant: %v", got, want)
	}
}

func ivRead(t *testing.T, path string) string {
	t.Helper()
	Data, Err := os.ReadFile(path)
	if Err != nil {
		t.Fatal(Err)
	}
	return string(Data)
}

// screen and navigation <<<

func TestInteractiveScreenSize(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 12)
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
	m, _, _ := ivOpen(t, "navigation", 80, 30)
	ivExpect(t, ivRowNames(m), "a_same.txt", "b_differs.txt", "c_only_left.txt", "d_only_right.txt", "deep/",
		"folder_same/", "folder_with_diffs/", "only_left_folder/", "only_right_folder/", "z_last.txt")
}

func TestInteractiveOpenCloseAndParent(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 30)
	Start := len(m.Rows)
	for ivCurrentName(m) != "folder_same/" {
		ivKeys(m, "j")
	}
	ivKeys(m, "l")
	if len(m.Rows) != Start+1 {
		t.Fatalf("opening folder_same/ should add its file")
	}
	ivKeys(m, "l") // on an open folder: go to its first child
	if got := ivCurrentName(m); got != "folder_same/same.txt" {
		t.Fatalf("expected cursor on folder_same/same.txt, got %q", got)
	}
	ivKeys(m, "h") // on a file: go to the parent folder
	if got := ivCurrentName(m); got != "folder_same/" {
		t.Fatalf("expected cursor on folder_same/, got %q", got)
	}
	ivKeys(m, "h") // on an open folder: close it
	if len(m.Rows) != Start || ivCurrentName(m) != "folder_same/" {
		t.Fatalf("closing should restore %d rows and keep the cursor, got %d rows, cursor %q", Start, len(m.Rows), ivCurrentName(m))
	}
}

func TestInteractiveScrolling(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 7) // 4 tree lines
	m.moveCursorTo(ivIndexOf(m, "deep/"))
	for i := 0; i < 6; i++ {
		ivKeys(m, "l", "l") // open the folder, go to its first child
	}
	if got := ivCurrentName(m); got != "deep/1/2/3/4/5/deep.txt" {
		t.Fatalf("expected cursor on deep.txt, got %q", got)
	}
	if m.Cursor < m.Offset || m.Cursor >= m.Offset+m.treeHeight() {
		t.Fatalf("cursor %d not on screen (offset %d, height %d)", m.Cursor, m.Offset, m.treeHeight())
	}
	ivKeys(m, "G")
	if m.Cursor != len(m.Rows)-1 || m.Cursor >= m.Offset+m.treeHeight() {
		t.Fatalf("G should go to the last row, on screen")
	}
	ivKeys(m, "g")
	if m.Cursor != 0 || m.Offset != 0 {
		t.Fatalf("g should go to the top, cursor %d offset %d", m.Cursor, m.Offset)
	}
	ivKeys(m, "}")
	if m.Cursor != 2 {
		t.Fatalf("} should move half a page down (2), got %d", m.Cursor)
	}
	ivKeys(m, "{")
	if m.Cursor != 0 {
		t.Fatalf("{ should move half a page up (0), got %d", m.Cursor)
	}
	ivKeys(m, "}", "k", "k", "k", "k")
	if m.Cursor != 0 {
		t.Fatalf("k must not go above the first row, got %d", m.Cursor)
	}
}

func TestInteractiveQuit(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 10)
	_, Cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if Cmd == nil {
		t.Fatalf("q should return a quit command")
	}
	if _, ok := Cmd().(tea.QuitMsg); !ok {
		t.Fatalf("q should quit")
	}
}

func TestInteractiveOpenCloseAll(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 40)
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
	m.moveCursorTo(ivIndexOf(m, "deep/1/2/"))
	ivKeys(m, "-")
	if len(m.Rows) != Top || ivCurrentName(m) != "deep/" {
		t.Fatalf("- should close all folders, the cursor on the top folder deep/, got %q", ivCurrentName(m))
	}
}

func TestInteractiveRecursiveOpenClose(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 40)
	m.moveCursorTo(ivIndexOf(m, "deep/"))
	ivKeys(m, "L")
	if !ivHasRow(m, "deep/1/2/3/4/5/deep.txt") {
		t.Fatalf("L should open deep/ and everything below it: %v", ivRowNames(m))
	}
	m.moveCursorTo(ivIndexOf(m, "deep/1/same.txt"))
	ivKeys(m, "H") // on a file: closes the parent folder recursively
	if ivHasRow(m, "deep/1/same.txt") || ivCurrentName(m) != "deep/1/" {
		t.Fatalf("H on a file should close its folder and go there: %v", ivRowNames(m))
	}
	ivKeys(m, "l") // deep/1/ opens again, but 2/ was closed by H
	if !ivHasRow(m, "deep/1/2/") || ivHasRow(m, "deep/1/2/3/") {
		t.Fatalf("H should have closed the folders below deep/1/ too: %v", ivRowNames(m))
	}
}

func TestInteractiveHelp(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 50)
	ivKeys(m, "?")
	if !m.ShowHelp || !strings.Contains(strings.Join(ivScreen(m), "\n"), "only left / only right orphans") {
		t.Fatalf("? should show the help")
	}
	ivKeys(m, "d") // any key closes the help and does nothing else
	if m.ShowHelp || Arg_Diff {
		t.Fatalf("a key should only close the help")
	}
}

func TestInteractiveEverythingFilteredOut(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 10)
	ivKeys(m, "Y") // all times are the same in navigation/
	if len(m.Rows) != 0 {
		t.Fatalf("expected an empty tree, got %v", ivRowNames(m))
	}
	ivKeys(m, "j", "n", "l", "h", "L", "H", "+", "-", "G", "space", "D", "<", ">", "enter", "?") // must not crash
	if !m.ShowHelp {
		t.Fatalf("? should work even when nothing is shown")
	}
}
// >>>

// n/N <<<

func TestInteractiveNextDiff(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 40)
	// the contents of orphan folders are not visited, the folders themselves are the targets
	ivExpect(t, ivJumpSequence(m, "n", 9), "b_differs.txt", "c_only_left.txt", "d_only_right.txt",
		"deep/1/2/3/4/5/deep.txt", "folder_with_diffs/differs.txt", "folder_with_diffs/sub/differs.txt",
		"only_left_folder/", "only_right_folder/", "b_differs.txt")
	if m.Message != "continued at top" {
		t.Fatalf("expected wrap message, got %q", m.Message)
	}
	if !m.Expanded[ivIndexOf(m, "folder_with_diffs/sub/")] {
		t.Fatalf("folder_with_diffs/sub/ should have been opened by the jump")
	}
}

func TestInteractivePrevDiff(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 40)
	ivExpect(t, ivJumpSequence(m, "N", 3), "only_right_folder/", "only_left_folder/", "folder_with_diffs/sub/differs.txt")
	if m.Message != "" {
		t.Fatalf("the wrap message is shown until the next key, got %q", m.Message)
	}
}

func TestInteractiveJumpFromInsideOrphanFolder(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 40)
	m.jumpTo(ivIndexOf(m, "only_left_folder/inside.txt"))
	ivKeys(m, "n")
	if got := ivCurrentName(m); got != "only_right_folder/" {
		t.Fatalf("n from inside only_left_folder/ should go to only_right_folder/, got %q", got)
	}
	m.jumpTo(ivIndexOf(m, "only_left_folder/inside.txt"))
	ivKeys(m, "N")
	if got := ivCurrentName(m); got != "folder_with_diffs/sub/differs.txt" {
		t.Fatalf("N from inside only_left_folder/ should go to folder_with_diffs/sub/differs.txt, got %q", got)
	}
}

func TestInteractiveJumpCase(t *testing.T) {
	m, _, _ := ivOpen(t, "case", 80, 30) // without -k only the content counts
	ivExpect(t, ivJumpSequence(m, "n", 2), "notes.txt", "notes.txt")

	Arg_CaseSensitive = true
	m, _, _ = ivOpen(t, "case", 80, 30) // the cursor starts on docs/, a target itself
	ivExpect(t, ivJumpSequence(m, "n", 3), "notes.txt", "readme.txt", "docs/")
}

func TestInteractiveJumpTime(t *testing.T) {
	Arg_Time = true
	m, _, _ := ivOpen(t, "time", 80, 30)
	ivExpect(t, ivJumpSequence(m, "n", 2), "newer_right.txt", "newer_left.txt")
}

func TestInteractiveJumpNoDifferences(t *testing.T) {
	Arg_Same = true // only same entries are shown, so nothing to jump to
	m, _, _ := ivOpen(t, "navigation", 80, 30)
	ivKeys(m, "n")
	if m.Message != "no differences" {
		t.Fatalf("expected 'no differences', got %q", m.Message)
	}
	ivKeys(m, "j")
	if m.Message != "" {
		t.Fatalf("message should be cleared by the next key")
	}
}
// >>>

// colors, info, status lines <<<

func TestInteractiveColorsContentDiffByDefault(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 30)
	Saved := StyleDiff // colors are off in the tests, use a recognizable style for differing content
	StyleDiff = lipgloss.NewStyle().Underline(true)
	defer func() { StyleDiff = Saved }()

	if Text := decorateText(ivEntry(m, "b_differs.txt"), "left"); !strings.Contains(Text, "\x1b[") {
		t.Fatalf("b_differs.txt should be styled in interactive mode without -c: %q", Text)
	}
	if Text := decorateText(ivEntry(m, "a_same.txt"), "left"); strings.Contains(Text, "\x1b[") {
		t.Fatalf("a_same.txt should not be styled: %q", Text)
	}
	Arg_Interactive = false // static output: only with -c
	if strings.Contains(decorateText(ivEntry(m, "b_differs.txt"), "left"), "\x1b[") {
		t.Fatalf("static output without -c should not style content differences")
	}
}

func TestInteractiveInfoWithoutC(t *testing.T) {
	Arg_Info = true
	m, _, _ := ivOpen(t, "content", 80, 30)
	if got := ansi.Strip(decorateText(ivEntry(m, "differs_at_end.txt"), "left")); got != "differs_at_end.txt (differs at byte 11)" {
		t.Fatalf("expected the position with -i -n, got %q", got)
	}
}

func TestInteractiveCursorLineShowsInfo(t *testing.T) {
	Arg_Info = true
	m, _, _ := ivOpen(t, "content", 100, 30)
	m.moveCursorTo(ivIndexOf(m, "differs_at_end.txt"))
	if Line := ivCursorLine(m); !strings.Contains(Line, "differs_at_end.txt (differs at byte 11)") {
		t.Fatalf("the cursor line should show the info: %q", Line)
	}
}

func TestInteractiveStatusDetails(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 200, 30)
	for _, c := range []struct{ Path, Want string }{
		{"b_differs.txt", "b_differs.txt   L: 5 B  "},
		{"b_differs.txt", "differs at byte 1"},
		{"a_same.txt", "same content"},
		{"c_only_left.txt", "c_only_left.txt   only left   5 B"},
		{"d_only_right.txt", "d_only_right.txt   only right   6 B"},
		{"deep/", "deep/   1 difference inside"},
		{"folder_with_diffs/", "folder_with_diffs/   2 differences inside"},
		{"folder_same/", "folder_same/   no differences inside"},
		{"only_left_folder/", "only_left_folder/   only left"},
	} {
		m.jumpTo(ivIndexOf(m, c.Path))
		m.Update(nil) // runs the offset loader like after a key
		if !strings.Contains(ivStatus(m), c.Want) {
			t.Errorf("%s: status should contain %q: %q", c.Path, c.Want, ivStatus(m))
		}
	}
	// the position is only looked up for the file under the cursor
	if m.OffsetTried[ivIndexOf(m, "folder_with_diffs/differs.txt")] {
		t.Errorf("folder_with_diffs/differs.txt was never under the cursor")
	}
}

func TestInteractiveStatusRealNames(t *testing.T) {
	m, _, _ := ivOpen(t, "case", 200, 30)
	m.moveCursorTo(ivIndexOf(m, "readme.txt"))
	if !strings.HasPrefix(ivStatus(m), "4/4   readme.txt   L: ") {
		t.Fatalf("the status should show the real name: %q", ivStatus(m))
	}
	ivKeys(m, "x") // swapped: the name of the side shown on the left
	if !strings.HasPrefix(ivStatus(m), "4/4   README.txt   L: ") {
		t.Fatalf("got %q", ivStatus(m))
	}
}

func TestInteractiveStatusSizeModeNoContent(t *testing.T) {
	Arg_Size = true
	m, _, _ := ivOpen(t, "navigation", 200, 30)
	m.moveCursorTo(ivIndexOf(m, "b_differs.txt"))
	m.Update(nil)
	if S := ivStatus(m); strings.Contains(S, "content") || strings.Contains(S, "differs at") {
		t.Fatalf("with -s the content is not known and should not be shown: %q", S)
	}
}

func TestInteractiveFolderWithDiffsColored(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 100, 40)
	ivKeys(m, "C") // colors on
	Folder := ivIndexOf(m, "folder_with_diffs/")
	Diff := StyleDiff.Render("folder_with_diffs/")
	for _, Open := range []bool{false, true} {
		m.Expanded[Folder] = Open
		m.buildRows()
		m.moveCursorTo(ivIndexOf(m, "a_same.txt")) // the cursor line is not colored
		if !strings.Contains(m.View().Content, Diff) {
			t.Fatalf("folder_with_diffs/ should be colored like a difference (open=%v)", Open)
		}
	}
	if strings.Contains(m.View().Content, StyleDiff.Render("folder_same/")) {
		t.Fatalf("folder_same/ has no differences inside")
	}
	Orphan := m.renderCell(ivRow{Index: ivIndexOf(m, "only_left_folder/")}, "left", false, false, 50)
	if !strings.Contains(Orphan, StyleOrphan.Render("only_left_folder/")) {
		t.Fatalf("orphan folders keep the orphan color: %q", Orphan)
	}
	ivKeys(m, "m") // only same: nothing different inside
	if strings.Contains(m.View().Content, Diff) {
		t.Fatalf("with m folder_with_diffs/ should not be colored")
	}
}

func TestInteractiveActiveSide(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 30)
	ivKeys(m, "C") // colors on, to see the styles
	Halves := strings.Split(strings.Split(m.View().Content, "\n")[1], ivDivider)
	if !strings.Contains(Halves[0], "\x1b[7m") || strings.Contains(Halves[1], "\x1b[7m") {
		t.Fatalf("left half should be reversed, right not: %q", Halves)
	}
	ivKeys(m, "tab")
	Halves = strings.Split(strings.Split(m.View().Content, "\n")[1], ivDivider)
	if strings.Contains(Halves[0], "\x1b[7m") || !strings.Contains(Halves[1], "\x1b[7m") {
		t.Fatalf("after tab the right half should be reversed: %q", Halves)
	}
	ivKeys(m, "j", "n", "N", "x", "G", "d", "r") // the active side does not change by itself
	if !m.ActiveRight {
		t.Fatalf("the active side changed by itself")
	}
	if Side, Screen := m.activeSide(); Side != "left" || Screen != "right" {
		t.Fatalf("swapped: the right screen side shows the left data, got %s %s", Side, Screen)
	}
}
// >>>

// toggles <<<

func TestInteractiveToggleDiffSame(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 30)
	ivKeys(m, "d")
	if !Arg_Diff || ivHasRow(m, "a_same.txt") || !ivHasRow(m, "b_differs.txt") {
		t.Fatalf("d should show only differences: %v", ivRowNames(m))
	}
	ivKeys(m, "m") // switches d off
	if Arg_Diff || !Arg_Same || ivHasRow(m, "b_differs.txt") || !ivHasRow(m, "a_same.txt") {
		t.Fatalf("m should show only same entries and turn d off: %v", ivRowNames(m))
	}
	ivKeys(m, "m")
	if Arg_Same || !ivHasRow(m, "b_differs.txt") || !ivHasRow(m, "a_same.txt") {
		t.Fatalf("m again should turn the filter off: %v", ivRowNames(m))
	}
}

func TestInteractiveToggleOrphanGroup(t *testing.T) {
	m, _, _ := ivOpen(t, "orphans", 80, 30)
	ivKeys(m, "o")
	ivExpect(t, ivRowNames(m), "only_left.txt", "only_left_folder/", "only_right.txt", "only_right_folder/")
	ivKeys(m, "[")
	if Arg_Orphans || !Arg_LeftOrphans {
		t.Fatalf("[ should replace o")
	}
	ivExpect(t, ivRowNames(m), "only_left.txt", "only_left_folder/")
	ivKeys(m, "]")
	ivExpect(t, ivRowNames(m), "only_right.txt", "only_right_folder/")
	ivKeys(m, "O")
	ivExpect(t, ivRowNames(m), "in_both.txt")
}

func TestInteractiveToggleFilesFolders(t *testing.T) {
	m, _, _ := ivOpen(t, "orphans", 80, 30)
	ivKeys(m, "f")
	ivExpect(t, ivRowNames(m), "in_both.txt", "only_left.txt", "only_left_folder/", "only_right.txt", "only_right_folder/")
	if !(*m.Contents)[ivIndexOf(m, "only_left_folder/")].Visible || (*m.Contents)[ivIndexOf(m, "only_left_folder/")].IsMatch {
		t.Fatalf("with f folders are only shown as parents of files")
	}
	ivKeys(m, "F")
	ivExpect(t, ivRowNames(m), "only_left_folder/", "only_right_folder/")
}

func TestInteractiveCursorStaysOrGoesUp(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 30)
	m.moveCursorTo(ivIndexOf(m, "b_differs.txt"))
	ivKeys(m, "d")
	if got := ivCurrentName(m); got != "b_differs.txt" {
		t.Fatalf("cursor should stay on b_differs.txt, got %q", got)
	}
	ivKeys(m, "d") // all back
	m.moveCursorTo(ivIndexOf(m, "folder_same/"))
	ivKeys(m, "d") // folder_same/ disappears, the nearest entry above is deep/
	if got := ivCurrentName(m); got != "deep/" {
		t.Fatalf("cursor should go to the entry above (deep/), got %q", got)
	}
}

func TestInteractiveSwitchToContentLoadsIt(t *testing.T) {
	Arg_Size = true // with -s the contents are not compared
	m, _, _ := ivOpen(t, "content", 80, 30)
	E := ivEntry(m, "differs_at_start.txt") // same size
	if m.ContentLevel != 0 || E.IsDiff {
		t.Fatalf("with -s the contents should not be compared at the start")
	}
	ivKeys(m, "c")
	if m.ContentLevel != 1 || !E.IsDiff {
		t.Fatalf("c should compare the contents now")
	}
	ivKeys(m, "i") // info needs the position of the first difference
	if got := ansi.Strip(decorateText(E, "left")); got != "differs_at_start.txt (differs at byte 1)" {
		t.Fatalf("i should load the positions, got %q", got)
	}
}

func TestInteractiveToggleEmptyFolders(t *testing.T) {
	m, _, _ := ivOpen(t, "empty", 80, 30)
	if !ivHasRow(m, "folder_empty_both/") || m.EmptyFoldersOK {
		t.Fatalf("empty folders are shown and not checked at the start")
	}
	ivKeys(m, "Z")
	if ivHasRow(m, "folder_empty_both/") || ivHasRow(m, "folder_empty_only_left/") || !ivHasRow(m, "folder_only_hidden/") || !m.EmptyFoldersOK {
		t.Fatalf("Z should hide the folders empty on disk: %v", ivRowNames(m))
	}
	ivKeys(m, "Z", "z")
	if ivHasRow(m, "empty_both.txt") || ivHasRow(m, "empty_only_left.txt") || !ivHasRow(m, "empty_left_full_right.txt") {
		t.Fatalf("z should hide the empty files: %v", ivRowNames(m))
	}
}

func TestInteractiveToggleDotfiles(t *testing.T) {
	m, _, _ := ivOpen(t, "dotfiles", 80, 30)
	m.jumpTo(ivIndexOf(m, "sub/file.txt")) // sub/ open
	m.moveCursorTo(ivIndexOf(m, "visible.txt"))
	if ivHasRow(m, ".hidden") {
		t.Fatalf("no dotfiles at the start")
	}
	ivKeys(m, "a")
	if !Arg_All || !ivHasRow(m, ".hidden") || !ivHasRow(m, ".config/") || ivIndexOf(m, ".git/") >= 0 || ivIndexOf(m, "sub/.git") >= 0 {
		t.Fatalf("a should show dotfiles but not .git: %v", ivRowNames(m))
	}
	if ivCurrentName(m) != "visible.txt" || !ivHasRow(m, "sub/file.txt") {
		t.Fatalf("cursor and open folders should stay, cursor %q", ivCurrentName(m))
	}
	ivKeys(m, "A")
	if Arg_All || !Arg_AllWithGit {
		t.Fatalf("A should replace a")
	}
	if !ivHasRow(m, ".git/") || !ivHasRow(m, "sub/.git") || !ivHasRow(m, ".hidden") {
		t.Fatalf("A should show .git too: %v", ivRowNames(m))
	}
	if !strings.Contains(ivFlagsLine(m), "flags: -A") {
		t.Fatalf("flags line: %q", ivFlagsLine(m))
	}
	ivKeys(m, "0")
	if Arg_AllWithGit || ivHasRow(m, ".hidden") {
		t.Fatalf("0 should go back to no dotfiles (rescan)")
	}
}

func TestInteractiveExclude(t *testing.T) {
	m, _, _ := ivOpen(t, "filters", 120, 30)
	m.moveCursorTo(ivIndexOf(m, "build/"))
	ivKeys(m, "E")
	if ivIndexOf(m, "build/") >= 0 || ivIndexOf(m, "build/output.bin") >= 0 || m.Message != "excluded 'build/'" {
		t.Fatalf("E should exclude build/ with everything inside: %v %q", ivRowNames(m), m.Message)
	}
	if ivCurrentName(m) != "debug.log" {
		t.Fatalf("the cursor should go to the nearest entry, got %q", ivCurrentName(m))
	}
	m.moveCursorTo(ivIndexOf(m, "main.c"))
	ivKeys(m, "E")
	if ivIndexOf(m, "main.c") >= 0 || ivIndexOf(m, "main_test.c") < 0 {
		t.Fatalf("E on a file should exclude exactly that file: %v", ivRowNames(m))
	}
	if Flags := ivFlagsLine(m); !strings.Contains(Flags, `-E '(?i)^build/' -E '(?i)^main\.c$'`) {
		t.Fatalf("the flags line should show the patterns: %q", Flags)
	}
}

func TestInteractiveInclude(t *testing.T) {
	m, _, _ := ivOpen(t, "filters", 120, 30)
	m.jumpTo(ivIndexOf(m, "src/util.h"))
	ivKeys(m, "space") // marked, then gone because only util.c is included
	m.moveCursorTo(ivIndexOf(m, "src/util.c"))
	ivKeys(m, "I")
	ivExpect(t, ivRowNames(m), "src/", "src/util.c") // the parent folder stays, and stays open
	if ivCurrentName(m) != "src/util.c" || m.Message != "included 'src/util.c'" {
		t.Fatalf("the cursor should stay on the included entry: %q %q", ivCurrentName(m), m.Message)
	}
	if len(m.Marks) != 0 {
		t.Fatalf("the mark of util.h should be gone with it")
	}
	ivKeys(m, "I") // again: not included anymore, everything is back
	if ivIndexOf(m, "notes.txt") < 0 || m.Message != "'src/util.c' not included anymore" {
		t.Fatalf("got %v %q", ivRowNames(m), m.Message)
	}
}

func TestInteractiveIncludeAddsUp(t *testing.T) {
	// after the first include everything else is gone from the screen, a second one can come from the command line
	Arg_Include.Set(`(?i)^notes\.txt$`)
	m, _, _ := ivOpen(t, "filters", 120, 30)
	ivExpect(t, ivRowNames(m), "notes.txt")
	Arg_Include = append(Arg_Include, regexp.MustCompile(`(?i)^src/`)) // as if included by key before
	ivKeys(m, "r")
	m.jumpTo(ivIndexOf(m, "src/util.c"))
	m.moveCursorTo(ivIndexOf(m, "src/"))
	ivKeys(m, "I") // src/ was included: not anymore
	ivExpect(t, ivRowNames(m), "notes.txt")
}

func TestInteractiveUndoIncludeExclude(t *testing.T) {
	Arg_Exclude.Set(`\.log$`) // from the command line
	m, _, _ := ivOpen(t, "filters", 120, 30)
	m.moveCursorTo(ivIndexOf(m, "build/"))
	ivKeys(m, "E", "d", "0") // 0 does not touch includes/excludes
	if ivIndexOf(m, "build/") >= 0 {
		t.Fatalf("0 should not undo the exclude")
	}
	ivKeys(m, "U")
	if ivIndexOf(m, "build/") < 0 || ivIndexOf(m, "debug.log") >= 0 || m.Message != "back to the includes/excludes of the command line" {
		t.Fatalf("U should go back to the command line excludes: %v %q", ivRowNames(m), m.Message)
	}
	ivKeys(m, "U")
	if ivIndexOf(m, "debug.log") < 0 || m.Message != "all includes and excludes removed" {
		t.Fatalf("U again should remove the command line excludes too: %q", m.Message)
	}
	ivKeys(m, "U")
	if m.Message != "no includes or excludes" {
		t.Fatalf("got %q", m.Message)
	}
	Arg_Exclude = nil // without command line patterns: U removes all at once
	m, _, _ = ivOpen(t, "filters", 120, 30)
	ivKeys(m, "E", "U")
	if len(Arg_Exclude) != 0 || m.Message != "all includes and excludes removed" {
		t.Fatalf("got %q", m.Message)
	}
}

func TestInteractiveExcludeBothCasings(t *testing.T) {
	m, _, _ := ivOpen(t, "case", 120, 30) // docs/ left, Docs/ right, paired
	m.moveCursorTo(ivIndexOf(m, "docs/"))
	ivKeys(m, "E")
	if ivIndexOf(m, "docs/") >= 0 || ivIndexOf(m, "Docs/") >= 0 {
		t.Fatalf("E should exclude docs/ and Docs/: %v", ivRowNames(m))
	}

	Arg_Exclude = nil
	Arg_StrictCase = true // separate entries: only the one under the cursor
	m, _, _ = ivOpen(t, "case", 120, 30)
	m.moveCursorTo(ivIndexOf(m, "docs/"))
	ivKeys(m, "E")
	if ivIndexOf(m, "docs/") >= 0 || ivIndexOf(m, "Docs/") < 0 {
		t.Fatalf("with -K only docs/ should be excluded: %v", ivRowNames(m))
	}
}

func TestInteractiveResetToStart(t *testing.T) {
	Arg_Diff = true
	m, _, _ := ivOpen(t, "navigation", 80, 30)
	ivKeys(m, "m", "x", "s", "0")
	if !Arg_Diff || Arg_Same || Arg_Swap || Arg_Size {
		t.Fatalf("0 should restore the start settings")
	}
	if m.Message != "back to the settings at the start" {
		t.Fatalf("0 should show a message, got %q", m.Message)
	}
}

func TestInteractiveSwapColorsFlagsLine(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 30)
	if Line := ivScreen(m)[4]; !strings.HasPrefix(Line, "├── ░░░") {
		t.Fatalf("d_only_right.txt is missing on the left: %q", Line)
	}
	ivKeys(m, "x")
	if Line := ivScreen(m)[4]; !strings.HasPrefix(Line, "├── d_only_right.txt") {
		t.Fatalf("x should swap the sides: %q", Line)
	}
	ivKeys(m, "C") // colors were off, now on
	if !ColorOn || !strings.Contains(m.View().Content, "\x1b[") {
		t.Fatalf("C should turn colors on")
	}
	ivKeys(m, "d", "O", "e")
	if Flags := ivFlagsLine(m); !strings.Contains(Flags, "flags: -d -O -e -x") || !strings.Contains(Flags, "compare: content") {
		t.Fatalf("unexpected flags line: %q", Flags)
	}
}
// >>>

// diff tool and rescan <<<

func TestShellQuote(t *testing.T) {
	if got := shellQuote("it's a file"); got != `'it'\''s a file'` {
		t.Fatalf("got %s", got)
	}
	Out, Err := exec.Command("sh", "-c", "printf %s "+shellQuote("a 'b' $c {right}")).Output()
	if Err != nil || string(Out) != "a 'b' $c {right}" {
		t.Fatalf("sh did not get the original string back: %q %v", Out, Err)
	}
}

func TestInteractiveDiffCommandLine(t *testing.T) {
	t.Setenv("DIFFEE_DIFFCMD", "mytool {left} {right} | less -R")
	m, L, R := ivOpen(t, "navigation", 80, 30)
	Want := func(l, r string) string { return "mytool " + shellQuote(l) + " " + shellQuote(r) + " | less -R" }

	if Line, _ := m.diffCommandLine(ivIndexOf(m, "b_differs.txt")); Line != Want(L+"b_differs.txt", R+"b_differs.txt") {
		t.Fatalf("got %q", Line)
	}
	// a missing side gets the path where the file would be
	if Line, _ := m.diffCommandLine(ivIndexOf(m, "d_only_right.txt")); Line != Want(L+"d_only_right.txt", R+"d_only_right.txt") {
		t.Fatalf("got %q", Line)
	}
	ivKeys(m, "x") // swapped: {left} is what is shown on the left
	if Line, _ := m.diffCommandLine(ivIndexOf(m, "b_differs.txt")); Line != Want(R+"b_differs.txt", L+"b_differs.txt") {
		t.Fatalf("got %q", Line)
	}
}

func TestInteractiveDiffCommandLineNames(t *testing.T) {
	t.Setenv("DIFFEE_DIFFCMD", "printf '%s|%s' {left} {right}")
	m, L, R := ivOpen(t, "names", 80, 30)
	for _, Name := range []string{"it's quoted.txt", "with spaces.txt", "{left} {right}.txt"} {
		Line, _ := m.diffCommandLine(ivIndexOf(m, Name))
		Out, Err := exec.Command("sh", "-c", Line).Output()
		if Err != nil || string(Out) != L+Name+"|"+R+Name {
			t.Errorf("%s: the tool should get the exact paths, got %q %v", Name, Out, Err)
		}
	}
	// with case-insensitive pairing the real names are used
	m, L, R = ivOpen(t, "fileops", 80, 30)
	if Line, _ := m.diffCommandLine(ivIndexOf(m, "name.txt")); !strings.Contains(Line, shellQuote(L+"name.txt")+" "+shellQuote(R+"NAME.txt")) {
		t.Fatalf("got %q", Line)
	}
}

func TestInteractiveEnterOnlyOnFiles(t *testing.T) {
	t.Setenv("DIFFEE_DIFFCMD", "true")
	m, _, _ := ivOpen(t, "navigation", 80, 30)
	m.moveCursorTo(ivIndexOf(m, "folder_same/"))
	if _, Cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); Cmd != nil || m.Expanded[ivIndexOf(m, "folder_same/")] {
		t.Fatalf("enter on a folder should do nothing")
	}
	m.moveCursorTo(ivIndexOf(m, "b_differs.txt"))
	if _, Cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); Cmd == nil {
		t.Fatalf("enter on a file should start the diff tool")
	}
}

func TestInteractiveRereadAfterDiffTool(t *testing.T) {
	m, L, _ := ivOpen(t, "navigation", 80, 30)
	Right := ivIndexOf(m, "d_only_right.txt")
	// as if the missing file was created in the diff tool, with the content of the right one
	os.WriteFile(L+"d_only_right.txt", []byte("right\n"), 0o644)
	m.Update(ivDiffDoneMsg{Index: Right})
	if E := ivEntry(m, "d_only_right.txt"); E.IsOrphan["right"] || E.IsMissing["left"] || E.Differs {
		t.Fatalf("d_only_right.txt should now exist on both sides and be the same")
	}
	Differs := ivIndexOf(m, "b_differs.txt")
	os.WriteFile(L+"b_differs.txt", []byte("right\n"), 0o644) // the same content now
	m.Update(ivDiffDoneMsg{Index: Differs})
	if ivEntry(m, "b_differs.txt").Differs {
		t.Fatalf("b_differs.txt should be the same now")
	}
	os.WriteFile(L+"b_differs.txt", []byte("changed\n"), 0o644)
	m.Update(ivDiffDoneMsg{Index: Differs})
	if !ivEntry(m, "b_differs.txt").Differs {
		t.Fatalf("b_differs.txt should differ again")
	}
}

func TestInteractiveDiffToolExitCodes(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 80, 30)
	for Code, Want := range map[int]string{0: "", 1: "", 2: "diff tool exited with code 2"} {
		Err := exec.Command("sh", "-c", fmt.Sprintf("exit %d", Code)).Run()
		m.Update(ivDiffDoneMsg{Index: ivIndexOf(m, "b_differs.txt"), Err: Err})
		if m.Message != Want {
			t.Fatalf("exit code %d: got message %q, want %q", Code, m.Message, Want)
		}
		m.Message = ""
	}
}

func TestInteractiveRescan(t *testing.T) {
	m, L, _ := ivOpen(t, "navigation", 80, 40)
	m.jumpTo(ivIndexOf(m, "folder_with_diffs/same.txt")) // opens folder_with_diffs/
	m.moveCursorTo(ivIndexOf(m, "folder_with_diffs/sub/"))

	os.WriteFile(L+"new.txt", []byte("x"), 0o644) // new left orphan
	os.Remove(L + "b_differs.txt")                // becomes a right orphan
	os.RemoveAll(L + "only_left_folder")          // disappears

	ivKeys(m, "r")
	if !ivHasRow(m, "new.txt") || ivHasRow(m, "only_left_folder/") {
		t.Fatalf("rescan should show new.txt and no only_left_folder/: %v", ivRowNames(m))
	}
	if !ivEntry(m, "b_differs.txt").IsOrphan["right"] {
		t.Fatalf("b_differs.txt should be a right orphan after the rescan")
	}
	if !ivHasRow(m, "folder_with_diffs/same.txt") || ivCurrentName(m) != "folder_with_diffs/sub/" {
		t.Fatalf("folder_with_diffs/ should stay open and the cursor on sub/, cursor %q", ivCurrentName(m))
	}
	if m.Message != "rescanned" {
		t.Fatalf("expected a message")
	}
}
// >>>

// marks <<<

func TestInteractiveMarkAndUnmark(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 100, 30)
	m.moveCursorTo(ivIndexOf(m, "b_differs.txt"))
	ivKeys(m, "space")
	if !m.isMarked(ivIndexOf(m, "b_differs.txt"), "left") || m.isMarked(ivIndexOf(m, "b_differs.txt"), "right") {
		t.Fatalf("space should mark on the active (left) side only")
	}
	if ivCurrentName(m) != "c_only_left.txt" {
		t.Fatalf("space should move down, cursor on %q", ivCurrentName(m))
	}
	m.moveCursorTo(ivIndexOf(m, "d_only_right.txt")) // missing on the left: nothing to mark, the cursor stays
	ivKeys(m, "space")
	if m.Message != "nothing to mark on the left" || ivCurrentName(m) != "d_only_right.txt" {
		t.Fatalf("got %q, cursor %q", m.Message, ivCurrentName(m))
	}
	if Line := ivScreen(m)[2]; !strings.HasPrefix(Line, "├── ● b_differs.txt") {
		t.Fatalf("expected the mark symbol: %q", Line)
	}
	m.moveCursorTo(ivIndexOf(m, "b_differs.txt"))
	if Line := ivCursorLine(m); !strings.HasPrefix(Line, "├── ● b_differs.txt") {
		t.Fatalf("expected the mark symbol on the cursor line: %q", Line)
	}
	if !strings.Contains(ivFlagsLine(m), "1 marked") {
		t.Fatalf("the flags line should show the number of marks: %q", ivFlagsLine(m))
	}
	ivKeys(m, "space")
	if len(m.Marks) != 0 {
		t.Fatalf("space again should unmark")
	}
}

func TestInteractiveMarkColor(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 100, 30)
	ivKeys(m, "C") // colors on
	Differs := ivIndexOf(m, "b_differs.txt")
	m.moveCursorTo(Differs)
	ivKeys(m, "space")
	Want := StyleMark.Render(ivMarkSymbol) + StyleDiff.Render("b_differs.txt")
	if Cell := m.renderCell(ivRow{Index: Differs}, "left", false, false, 50); !strings.Contains(Cell, Want) {
		t.Fatalf("a marked entry should have a red dot and keep its color: %q", Cell)
	}
}

func TestInteractiveMarksSurviveAndClear(t *testing.T) {
	m, _, _ := ivOpen(t, "navigation", 100, 30)
	m.moveCursorTo(ivIndexOf(m, "b_differs.txt"))
	ivKeys(m, "space", "tab")
	m.moveCursorTo(ivIndexOf(m, "d_only_right.txt"))
	ivKeys(m, "space")
	ivKeys(m, "x", "d", "m", "0", "r") // swap, filters, reset, rescan
	if len(m.Marks) != 2 || !m.isMarked(ivIndexOf(m, "b_differs.txt"), "left") || !m.isMarked(ivIndexOf(m, "d_only_right.txt"), "right") {
		t.Fatalf("marks should survive swap, filters and rescan: %v", m.Marks)
	}
	ivKeys(m, "backspace")
	if len(m.Marks) != 0 || m.Message != "2 marks removed" {
		t.Fatalf("backspace should remove all marks: %q", m.Message)
	}
	ivKeys(m, "backspace")
	if m.Message != "no marks" {
		t.Fatalf("got %q", m.Message)
	}
}
// >>>

// delete <<<

func TestInteractiveDeleteFile(t *testing.T) {
	m, L, R := ivOpen(t, "fileops", 120, 30)
	m.moveCursorTo(ivIndexOf(m, "differs.txt"))
	ivKeys(m, "D")
	if m.Confirm == nil || !strings.Contains(ivStatus(m), "delete 'differs.txt' on the left? y yes") {
		t.Fatalf("D should ask first: %q", ivStatus(m))
	}
	ivKeys(m, "q") // cancels, does not quit
	if !exists(L+"differs.txt") || m.Message != "cancelled" {
		t.Fatalf("q should only cancel")
	}
	ivKeys(m, "D", "y")
	if exists(L+"differs.txt") || !exists(R+"differs.txt") {
		t.Fatalf("only the left differs.txt should be deleted")
	}
	if !ivEntry(m, "differs.txt").IsOrphan["right"] || ivCurrentName(m) != "differs.txt" || m.Message != "deleted 'differs.txt' on the left" {
		t.Fatalf("differs.txt should be a right orphan now, cursor on it, with a message: %q", m.Message)
	}
	ivKeys(m, "D") // the left side is missing now
	if m.Confirm != nil || m.Message != "nothing to delete on the left" {
		t.Fatalf("expected the nothing to delete message, got %q", m.Message)
	}
	ivKeys(m, "tab", "D", "y") // the orphan itself: the entry disappears
	if exists(R+"differs.txt") || ivHasRow(m, "differs.txt") {
		t.Fatalf("the right differs.txt should be deleted and gone from the tree")
	}
}

func TestInteractiveDeleteFolder(t *testing.T) {
	m, L, R := ivOpen(t, "fileops", 200, 30)
	os.WriteFile(L+"folder_both/.hidden", nil, 0o644) // not shown without -a, but counted and deleted
	m.moveCursorTo(ivIndexOf(m, "folder_both/"))
	ivKeys(m, "D")
	if Want := "delete folder 'folder_both/' on the left and everything in it (3 files, 0 folders)?"; !strings.Contains(ivStatus(m), Want) {
		t.Fatalf("want %q in %q", Want, ivStatus(m))
	}
	ivKeys(m, "n") // cancel
	ivKeys(m, "D", "y")
	if exists(L+"folder_both") || !exists(R+"folder_both/only_right.txt") {
		t.Fatalf("only the left folder_both should be deleted")
	}
	if !ivEntry(m, "folder_both/").IsOrphan["right"] || ivCurrentName(m) != "folder_both/" {
		t.Fatalf("folder_both/ should be a right orphan after the rescan, cursor on it")
	}
}

func TestInteractiveDeleteSymlinkFolderKeepsTarget(t *testing.T) {
	// links to folders are not supported yet (see TODO.md), they show up as missing on both sides,
	// D must not touch them, and never the target of the link
	m, L, _ := ivOpen(t, "symlinks", 200, 30)
	m.moveCursorTo(ivIndexOf(m, "link_to_folder"))
	ivKeys(m, "D")
	if m.Confirm != nil || m.Message != "nothing to delete on the left" {
		t.Fatalf("expected nothing to delete, got %q", m.Message)
	}
	if !exists(L + "folder/inside.txt") {
		t.Fatalf("the target of the link must not be touched")
	}
}

func TestInteractiveDeleteMarked(t *testing.T) {
	m, L, R := ivOpen(t, "fileops", 300, 30)
	m.jumpTo(ivIndexOf(m, "only_left_folder/inside.txt"))
	// left: only_left_folder/ and its inside.txt (deleted once, with the folder), right: only_right.txt
	for _, p := range []string{"only_left_folder/", "only_left_folder/inside.txt"} {
		m.moveCursorTo(ivIndexOf(m, p))
		ivKeys(m, "space")
	}
	ivKeys(m, "tab")
	m.moveCursorTo(ivIndexOf(m, "only_right.txt"))
	ivKeys(m, "space", "d") // d hides same.txt, which is not marked
	ivKeys(m, "D")
	if Want := "delete 2 marked entries (1 left, 1 right, folders with 2 files and 0 folders inside)? y yes"; !strings.Contains(ivStatus(m), Want) || strings.Contains(ivStatus(m), "WARNING") {
		t.Fatalf("want %q in %q", Want, ivStatus(m))
	}
	ivKeys(m, "n")
	if !exists(L+"only_left_folder") || len(m.Marks) != 3 {
		t.Fatalf("cancel should delete nothing and keep the marks")
	}
	ivKeys(m, "D", "y")
	if exists(L+"only_left_folder") || exists(R+"only_right.txt") || !exists(L+"only_left.txt") {
		t.Fatalf("exactly the marked entries should be deleted")
	}
	if len(m.Marks) != 0 || m.Message != "deleted 2 entries" {
		t.Fatalf("marks of deleted entries should be gone: %v %q", m.Marks, m.Message)
	}
}

func TestInteractiveDeleteMarkedHiddenWarning(t *testing.T) {
	m, L, _ := ivOpen(t, "fileops", 300, 30)
	m.moveCursorTo(ivIndexOf(m, "same.txt"))
	ivKeys(m, "space", "d") // same.txt is hidden now
	if ivHasRow(m, "same.txt") {
		t.Fatalf("same.txt should be hidden with d")
	}
	ivKeys(m, "D")
	if !strings.HasPrefix(ivStatus(m), "WARNING: 1 of them not visible with the current filters!") {
		t.Fatalf("the warning should come first: %q", ivStatus(m))
	}
	ivKeys(m, "y")
	if exists(L + "same.txt") {
		t.Fatalf("the hidden marked file should be deleted after the warning")
	}
}
// >>>

// copy <<<

func TestInteractiveCopyFileOverwrites(t *testing.T) {
	m, L, R := ivOpen(t, "fileops", 300, 30)
	m.moveCursorTo(ivIndexOf(m, "differs.txt"))
	ivKeys(m, "tab") // the active side does not matter for copying
	ivKeys(m, ">")
	if !strings.Contains(ivStatus(m), "copy 'differs.txt' from left to right (1 file, 1 overwritten)? y yes") {
		t.Fatalf("unexpected question: %q", ivStatus(m))
	}
	ivKeys(m, "q") // cancel
	if ivRead(t, R+"differs.txt") != "right\n" {
		t.Fatalf("cancel should not copy")
	}
	os.Chmod(L+"differs.txt", 0o600)
	ivKeys(m, ">", "y")
	if ivRead(t, R+"differs.txt") != "left\n" {
		t.Fatalf("the right differs.txt should have the left content now")
	}
	Li, _ := os.Stat(L + "differs.txt")
	Ri, _ := os.Stat(R + "differs.txt")
	if !Li.ModTime().Equal(Ri.ModTime()) || Ri.Mode() != 0o600 {
		t.Fatalf("modification time and mode should be kept: %v", Ri.Mode())
	}
	if ivEntry(m, "differs.txt").Differs || m.Message != "copied 1 entry to the right" {
		t.Fatalf("differs.txt should be the same now: %q", m.Message)
	}
}

func TestInteractiveCopyIntoMissingFolder(t *testing.T) {
	m, _, R := ivOpen(t, "fileops", 300, 30)
	m.jumpTo(ivIndexOf(m, "only_left_folder/inside.txt")) // only_left_folder/ only exists on the left
	ivKeys(m, ">", "y")
	if ivRead(t, R+"only_left_folder/inside.txt") != "left\n" {
		t.Fatalf("the file should be copied with its folder: %q", m.Message)
	}
	if exists(R + "only_left_folder/second.txt") {
		t.Fatalf("only inside.txt should be copied")
	}
}

func TestInteractiveCopyFolderMerges(t *testing.T) {
	m, L, _ := ivOpen(t, "fileops", 300, 30)
	m.moveCursorTo(ivIndexOf(m, "folder_both/"))
	ivKeys(m, "<")
	if !strings.Contains(ivStatus(m), "copy 'folder_both/' from right to left (2 files, 1 folder, 1 overwritten)?") {
		t.Fatalf("unexpected question: %q", ivStatus(m))
	}
	ivKeys(m, "y")
	if ivRead(t, L+"folder_both/only_right.txt") != "right\n" || ivRead(t, L+"folder_both/differs.txt") != "right\n" {
		t.Fatalf("the files should be copied into the existing folder")
	}
	if !exists(L + "folder_both/only_left.txt") {
		t.Fatalf("files only on the left must stay (merge, not mirror)")
	}
}

func TestInteractiveCopyKeepsDestinationName(t *testing.T) {
	m, L, _ := ivOpen(t, "fileops", 300, 30)
	m.moveCursorTo(ivIndexOf(m, "name.txt")) // NAME.txt on the right
	ivKeys(m, "<", "y")
	Names, _ := os.ReadDir(L)
	var Found []string
	for _, n := range Names {
		if strings.EqualFold(n.Name(), "name.txt") {
			Found = append(Found, n.Name())
		}
	}
	if len(Found) != 1 || Found[0] != "name.txt" || ivRead(t, L+"name.txt") != "right\n" {
		t.Fatalf("the left file should keep its name and get the content: %v", Found)
	}
}

func TestInteractiveCopyDirectionFollowsScreen(t *testing.T) {
	m, L, _ := ivOpen(t, "fileops", 300, 30)
	ivKeys(m, "x") // the right folder is on the left of the screen now
	m.moveCursorTo(ivIndexOf(m, "differs.txt"))
	ivKeys(m, ">", "y") // from the screen left (right folder) to the screen right (left folder)
	if ivRead(t, L+"differs.txt") != "right\n" {
		t.Fatalf("after swapping > should copy from the right folder to the left folder")
	}
}

func TestInteractiveCopyNothing(t *testing.T) {
	m, _, _ := ivOpen(t, "fileops", 300, 30)
	m.moveCursorTo(ivIndexOf(m, "only_right.txt"))
	ivKeys(m, ">")
	if m.Confirm != nil || m.Message != "nothing to copy on the left" {
		t.Fatalf("got %q", m.Message)
	}
	m.moveCursorTo(ivIndexOf(m, "differs.txt")) // marks only on the left, copying from the right
	ivKeys(m, "space", "<")
	if m.Confirm != nil || m.Message != "nothing marked on the right (the marks are on the left)" {
		t.Fatalf("got %q", m.Message)
	}
}

func TestInteractiveCopyMarked(t *testing.T) {
	m, _, R := ivOpen(t, "fileops", 300, 30)
	for _, p := range []string{"differs.txt", "same.txt"} {
		m.moveCursorTo(ivIndexOf(m, p))
		ivKeys(m, "space")
	}
	ivKeys(m, "d") // same.txt is hidden now
	m.moveCursorTo(ivIndexOf(m, "only_left.txt")) // the cursor entry is not copied when there are marks
	ivKeys(m, ">")
	if !strings.HasPrefix(ivStatus(m), "WARNING: 1 of them not visible with the current filters!   copy 2 marked entries from left to right (2 files, 2 overwritten)?") {
		t.Fatalf("unexpected question: %q", ivStatus(m))
	}
	ivKeys(m, "y")
	if ivRead(t, R+"differs.txt") != "left\n" || exists(R+"only_left.txt") {
		t.Fatalf("only the marked entries should be copied")
	}
	if len(m.Marks) != 0 || m.Message != "copied 2 entries to the right" {
		t.Fatalf("copied entries should be unmarked: %v %q", m.Marks, m.Message)
	}
}

func TestCopyEntrySymlinkAsLink(t *testing.T) {
	Tree := testTree(t)
	if Err := copyEntry(Tree+"a/symlinks", Tree+"copy"); Err != nil {
		t.Fatal(Err)
	}
	for Link, Target := range map[string]string{"link_to_file": "target.txt", "link_to_folder": "folder"} {
		Info, Err := os.Lstat(Tree + "copy/" + Link)
		if Err != nil || Info.Mode()&fs.ModeSymlink == 0 {
			t.Fatalf("%s should be copied as link", Link)
		}
		if Got, _ := os.Readlink(Tree + "copy/" + Link); Got != Target {
			t.Fatalf("%s: got link target %q", Link, Got)
		}
	}
}

func TestCopyEntryNotIntoItself(t *testing.T) {
	Tree := testTree(t)
	if Err := copyEntry(Tree+"a/depth", Tree+"a/depth/one/depth"); Err == nil {
		t.Fatalf("copying a folder into itself should fail")
	}
}
// >>>

// vim: fdm=marker fmr=<<<,>>>
