package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ivSetup runs the same pipeline as main() on testdir/a and testdir/b
// and returns an interactive model with the given screen size.
func ivSetup(t *testing.T, width, height int) *ivModel {
	t.Helper()
	return ivSetupDirs(t, "testdir/a/", "testdir/b/", width, height)
}

func ivSetupDirs(t *testing.T, left, right string, width, height int) *ivModel {
	t.Helper()
	t.Cleanup(func() { applySettings(ivSettings{}); Arg_Interactive = false }) // all settings off for the next test
	setNoColor()
	Arg_Interactive = true
	var Paths   []PathPair
	var Entries []Entry
	getUnionSetOfDirContents(left, right, &Paths)
	getDirContentInformation(left, right, &Paths, &Entries)
	selectEntries(&Entries)
	m := newIvModel(&Entries)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return m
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
	ivKeys(m, "}")
	if m.Cursor != 2 {
		t.Fatalf("} should move half a page down (2), got %d", m.Cursor)
	}
	ivKeys(m, "{")
	if m.Cursor != 0 {
		t.Fatalf("{ should move half a page up (0), got %d", m.Cursor)
	}
	ivKeys(m, "}")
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
	ivKeys(m, "o", "[")
	if Arg_Orphans || !Arg_LeftOrphans {
		t.Fatalf("[ should replace o")
	}
	ivExpect(t, ivRowNames(m), []string{"one/", "potato/", "trouper"})
	ivKeys(m, "]")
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

// ivCopyTestdir copies testdir into a temporary folder, for tests that change files
func ivCopyTestdir(t *testing.T) string {
	t.Helper()
	Dst := t.TempDir()
	Err := filepath.WalkDir("testdir", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		Target := filepath.Join(Dst, p)
		if d.IsDir() {
			return os.MkdirAll(Target, 0o755)
		}
		Data, Err := os.ReadFile(p)
		if Err != nil {
			return Err
		}
		return os.WriteFile(Target, Data, 0o644)
	})
	if Err != nil {
		t.Fatal(Err)
	}
	return filepath.Join(Dst, "testdir") + "/"
}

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
	m := ivSetup(t, 80, 30)
	Line, _ := m.diffCommandLine(ivIndexOf(m, "bar"))
	if Line != "mytool 'testdir/a/bar' 'testdir/b/bar' | less -R" {
		t.Fatalf("got %q", Line)
	}
	// a missing side gets the path where the file would be
	Line, _ = m.diffCommandLine(ivIndexOf(m, "blub"))
	if Line != "mytool 'testdir/a/blub' 'testdir/b/blub' | less -R" {
		t.Fatalf("got %q", Line)
	}
	// swapped: {left} is what is shown on the left
	ivKeys(m, "x")
	Line, _ = m.diffCommandLine(ivIndexOf(m, "bar"))
	if Line != "mytool 'testdir/b/bar' 'testdir/a/bar' | less -R" {
		t.Fatalf("got %q", Line)
	}
	// with case-insensitive pairing the real names are used
	Line, _ = m.diffCommandLine(ivIndexOf(m, "myfile.txt"))
	if Line != "mytool 'testdir/b/MyFile.txt' 'testdir/a/myfile.txt' | less -R" {
		t.Fatalf("got %q", Line)
	}
}

func TestInteractiveEnterOnlyOnFiles(t *testing.T) {
	t.Setenv("DIFFEE_DIFFCMD", "true")
	m := ivSetup(t, 80, 30)
	m.moveCursorTo(ivIndexOf(m, "one/"))
	if _, Cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); Cmd != nil || m.Expanded[ivIndexOf(m, "one/")] {
		t.Fatalf("enter on a folder should do nothing")
	}
	m.moveCursorTo(ivIndexOf(m, "bar"))
	if _, Cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); Cmd == nil {
		t.Fatalf("enter on a file should start the diff tool")
	}
}

func TestInteractiveRereadAfterDiffTool(t *testing.T) {
	Dir := ivCopyTestdir(t)
	m := ivSetupDirs(t, Dir+"a/", Dir+"b/", 80, 30)
	Blub := ivIndexOf(m, "blub")
	if !(*m.Contents)[Blub].IsOrphan["right"] {
		t.Fatalf("blub should be a right orphan at the start")
	}
	// as if the user created the missing file in the diff tool, with the same (empty) content
	if Err := os.WriteFile(Dir+"a/blub", nil, 0o644); Err != nil {
		t.Fatal(Err)
	}
	m.Update(ivDiffDoneMsg{Index: Blub})
	E := &(*m.Contents)[Blub]
	if E.IsOrphan["right"] || E.IsMissing["left"] || E.Differs {
		t.Fatalf("blub should now exist on both sides and be the same")
	}
	// changed content is detected too
	os.WriteFile(Dir+"a/bar", []byte("changed"), 0o644)
	m.Update(ivDiffDoneMsg{Index: ivIndexOf(m, "bar")})
	if !(*m.Contents)[ivIndexOf(m, "bar")].Differs {
		t.Fatalf("bar should differ")
	}
	os.WriteFile(Dir+"a/bar", []byte("hello world\n"), 0o644) // same as b/bar
	m.Update(ivDiffDoneMsg{Index: ivIndexOf(m, "bar")})
	if (*m.Contents)[ivIndexOf(m, "bar")].Differs {
		t.Fatalf("bar should be the same now")
	}
}

func TestInteractiveDiffToolExitCodes(t *testing.T) {
	m := ivSetup(t, 80, 30)
	Bar := ivIndexOf(m, "bar")
	for Code, Want := range map[int]string{0: "", 1: "", 2: "diff tool exited with code 2"} {
		Err := exec.Command("sh", "-c", fmt.Sprintf("exit %d", Code)).Run()
		m.Update(ivDiffDoneMsg{Index: Bar, Err: Err})
		if m.Message != Want {
			t.Fatalf("exit code %d: got message %q, want %q", Code, m.Message, Want)
		}
		m.Message = ""
	}
}

func TestInteractiveRescan(t *testing.T) {
	Dir := ivCopyTestdir(t)
	m := ivSetupDirs(t, Dir+"a/", Dir+"b/", 80, 30)
	m.jumpTo(ivIndexOf(m, "one/somefile")) // opens one/
	m.moveCursorTo(ivIndexOf(m, "one/two/"))

	os.WriteFile(Dir+"a/new.txt", []byte("x"), 0o644) // new left orphan
	os.Remove(Dir+"a/bar")                            // bar becomes a right orphan
	os.RemoveAll(Dir+"a/potato")                      // a left orphan folder disappears

	ivKeys(m, "r")
	if !ivHasRow(m, "new.txt") || ivHasRow(m, "potato/") {
		t.Fatalf("rescan should show new.txt and no potato/: %v", ivRowNames(m))
	}
	if !(*m.Contents)[ivIndexOf(m, "bar")].IsOrphan["right"] {
		t.Fatalf("bar should be a right orphan after the rescan")
	}
	if !ivHasRow(m, "one/somefile") || ivCurrentName(m) != "one/two/" {
		t.Fatalf("one/ should stay open and the cursor on one/two/, cursor %q", ivCurrentName(m))
	}
	if m.Message != "rescanned" {
		t.Fatalf("expected a message")
	}
}

func ivStatus(m *ivModel) string {
	Screen := ivScreen(m)
	return strings.TrimSpace(Screen[len(Screen)-1])
}

func TestInteractiveCursorLineShowsInfo(t *testing.T) {
	Arg_Info = true
	m := ivSetup(t, 100, 30)
	m.moveCursorTo(ivIndexOf(m, "bar"))
	Line := ivScreen(m)[1]
	if !strings.Contains(Line, "bar (differs at byte 1)") {
		t.Fatalf("the cursor line should show the info: %q", Line)
	}
}

func TestInteractiveStatusDetails(t *testing.T) {
	m := ivSetup(t, 160, 30)
	for _, c := range []struct{ Path, Want string }{
		{"bar", "differs at byte 1"},
		{"hello.txt", "same content"},
		{"blub", "only right"},
		{"one/", "one/   1 difference inside"},
		{"potato/", "potato/   only left"},
		{"myfile.txt", "myfile.txt   L: "},
	} {
		m.jumpTo(ivIndexOf(m, c.Path))
		m.Update(nil) // runs the offset loader like after a key
		t.Logf("%-12s %s", c.Path, ivStatus(m))
		if !strings.Contains(ivStatus(m), c.Want) {
			t.Errorf("%s: status should contain %q: %q", c.Path, c.Want, ivStatus(m))
		}
	}
	// the offset was only loaded for the file under the cursor
	if (*m.Contents)[ivIndexOf(m, "foo")].DiffOffset != 0 && !m.OffsetTried[ivIndexOf(m, "foo")] {
		t.Errorf("foo was never under the cursor")
	}
}

func TestInteractiveStatusSizeModeNoContent(t *testing.T) {
	Arg_Size = true
	m := ivSetup(t, 160, 30)
	m.moveCursorTo(ivIndexOf(m, "bar"))
	m.Update(nil)
	if S := ivStatus(m); strings.Contains(S, "content") || strings.Contains(S, "differs at") {
		t.Fatalf("with -s the content is not known and should not be shown: %q", S)
	}
}

func TestInteractiveStatusFolderCount(t *testing.T) {
	m := ivSetup(t, 160, 30)
	One := ivIndexOf(m, "one/")
	N := 0
	for _, tg := range m.Targets {
		for P := m.Parent[tg]; P != 0; P = m.Parent[P] {
			if P == One {
				N++
			}
		}
	}
	m.moveCursorTo(One)
	if Want := fmt.Sprintf("%d difference", N); N == 0 || !strings.Contains(ivStatus(m), Want) {
		t.Fatalf("want %q in %q", Want, ivStatus(m))
	}
}

func TestInteractiveFolderWithDiffsColored(t *testing.T) {
	m := ivSetup(t, 100, 30)
	ivKeys(m, "C") // colors on
	One, Potato := ivIndexOf(m, "one/"), ivIndexOf(m, "potato/")
	Diff := StyleDiff.Render("one/")
	for _, open := range []bool{false, true} {
		m.Expanded[One] = open
		m.buildRows()
		m.moveCursorTo(Potato) // cursor somewhere else, the cursor line is not colored
		if !strings.Contains(m.View().Content, Diff) {
			t.Fatalf("one/ should be colored like a difference (open=%v)", open)
		}
	}
	// orphan folders keep the orphan color
	if !strings.Contains(m.renderCell(ivRow{Index: Potato}, "left", false, false, 50), StyleOrphan.Render("potato/")) {
		t.Fatalf("potato/ should keep the orphan color")
	}
	// with "only same" there is nothing different inside one/
	ivKeys(m, "m")
	m.moveCursorTo(Potato)
	if strings.Contains(m.View().Content, Diff) {
		t.Fatalf("with m one/ should not be colored")
	}
}

func ivKeyTab(m *ivModel) { m.Update(tea.KeyPressMsg{Code: tea.KeyTab}) }

func TestInteractiveActiveSide(t *testing.T) {
	m := ivSetup(t, 80, 30)
	ivKeys(m, "C") // colors on, to see the styles
	Line := strings.Split(m.View().Content, "\n")[1]
	Halves := strings.Split(Line, ivDivider)
	if !strings.Contains(Halves[0], "\x1b[7m") || strings.Contains(Halves[1], "\x1b[7m") {
		t.Fatalf("left half should be reversed, right not: %q", Line)
	}
	ivKeyTab(m)
	Halves = strings.Split(strings.Split(m.View().Content, "\n")[1], ivDivider)
	if strings.Contains(Halves[0], "\x1b[7m") || !strings.Contains(Halves[1], "\x1b[7m") {
		t.Fatalf("after tab the right half should be reversed: %q", Halves)
	}
	// the active side does not change by itself: moving, n/N, swapping
	ivKeys(m, "j", "n", "N", "x", "G")
	if !m.ActiveRight {
		t.Fatalf("the active side changed by itself")
	}
	if Side, Screen := m.activeSide(); Side != "left" || Screen != "right" {
		t.Fatalf("swapped: the right screen side shows the left data, got %s %s", Side, Screen)
	}
}

func TestInteractiveDeleteFile(t *testing.T) {
	Dir := ivCopyTestdir(t)
	m := ivSetupDirs(t, Dir+"a/", Dir+"b/", 120, 30)
	m.moveCursorTo(ivIndexOf(m, "bar"))
	ivKeys(m, "D")
	if m.Confirm == nil || !strings.Contains(ivStatus(m), "delete 'bar' on the left? y yes") {
		t.Fatalf("D should ask first: %q", ivStatus(m))
	}
	ivKeys(m, "q") // cancels, does not quit
	if _, Err := os.Stat(Dir + "a/bar"); Err != nil || m.Message != "cancelled" {
		t.Fatalf("q should only cancel")
	}
	ivKeys(m, "D", "y")
	if _, Err := os.Stat(Dir + "a/bar"); Err == nil {
		t.Fatalf("a/bar should be deleted")
	}
	if _, Err := os.Stat(Dir + "b/bar"); Err != nil {
		t.Fatalf("b/bar must not be touched")
	}
	E := &(*m.Contents)[ivIndexOf(m, "bar")]
	if !E.IsOrphan["right"] || ivCurrentName(m) != "bar" || !strings.Contains(m.Message, "deleted 'bar' on the left") {
		t.Fatalf("bar should be a right orphan now, cursor on it, with a message: %q", m.Message)
	}
	// the left side is missing now: nothing to delete, no question
	ivKeys(m, "D")
	if m.Confirm != nil || m.Message != "nothing to delete on the left" {
		t.Fatalf("expected the nothing to delete message, got %q", m.Message)
	}
	// tab, then the orphan itself: the entry disappears
	ivKeyTab(m)
	ivKeys(m, "D", "y")
	if _, Err := os.Stat(Dir + "b/bar"); Err == nil || ivHasRow(m, "bar") {
		t.Fatalf("b/bar should be deleted and gone from the tree")
	}
}

func TestInteractiveDeleteFolder(t *testing.T) {
	Dir := ivCopyTestdir(t)
	os.WriteFile(Dir+"a/one/.hidden", nil, 0o644) // not shown without -a, but counted and deleted
	m := ivSetupDirs(t, Dir+"a/", Dir+"b/", 200, 30)
	m.jumpTo(ivIndexOf(m, "one/somefile"))
	m.moveCursorTo(ivIndexOf(m, "one/"))
	Files, Folders, _ := countFolderContents(Dir + "a/one")
	ivKeys(m, "D")
	Want := fmt.Sprintf("delete folder 'one/' on the left and everything in it (%s, %s)?", plural(Files, "file"), plural(Folders, "folder"))
	if !strings.Contains(ivStatus(m), Want) {
		t.Fatalf("want %q in %q", Want, ivStatus(m))
	}
	ivKeys(m, "n") // cancel
	ivKeys(m, "D", "y")
	if _, Err := os.Stat(Dir + "a/one"); Err == nil {
		t.Fatalf("a/one should be deleted")
	}
	if E := &(*m.Contents)[ivIndexOf(m, "one/")]; !E.IsOrphan["right"] || ivCurrentName(m) != "one/" {
		t.Fatalf("one/ should be a right orphan after the rescan, cursor on it")
	}
}

func TestInteractiveDeleteSymlinkFolderKeepsTarget(t *testing.T) {
	// symlinks to folders are not supported yet (see TODO.md), they show up as missing on both sides,
	// D must not touch them, and never the target of the link
	Dir := ivCopyTestdir(t)
	Target := t.TempDir()
	os.WriteFile(Target+"/keep.txt", []byte("x"), 0o644)
	if Err := os.Symlink(Target, Dir+"a/link"); Err != nil {
		t.Skip(Err)
	}
	m := ivSetupDirs(t, Dir+"a/", Dir+"b/", 200, 30)
	m.moveCursorTo(ivIndexOf(m, "link"))
	ivKeys(m, "D")
	if m.Confirm != nil || m.Message != "nothing to delete on the left" {
		t.Fatalf("expected nothing to delete, got %q", m.Message)
	}
	if _, Err := os.Stat(Target + "/keep.txt"); Err != nil {
		t.Fatalf("the target of the link must not be touched")
	}
}

func TestInteractiveMarkAndUnmark(t *testing.T) {
	m := ivSetup(t, 100, 30)
	m.moveCursorTo(ivIndexOf(m, "bar"))
	ivKeys(m, "space")
	if !m.isMarked(ivIndexOf(m, "bar"), "left") || m.isMarked(ivIndexOf(m, "bar"), "right") {
		t.Fatalf("space should mark bar on the active (left) side only")
	}
	if ivCurrentName(m) != "blub" {
		t.Fatalf("space should move down, cursor on %q", ivCurrentName(m))
	}
	// blub is missing on the left: nothing to mark, the cursor stays
	ivKeys(m, "space")
	if m.Message != "nothing to mark on the left" || ivCurrentName(m) != "blub" {
		t.Fatalf("got %q, cursor %q", m.Message, ivCurrentName(m))
	}
	// the marker is visible without colors, also on the cursor line
	if Line := ivScreen(m)[1]; !strings.HasPrefix(Line, "├── ● bar") {
		t.Fatalf("expected the mark symbol: %q", Line)
	}
	m.moveCursorTo(ivIndexOf(m, "bar"))
	if Line := ivScreen(m)[1]; !strings.HasPrefix(Line, "├── ● bar") {
		t.Fatalf("expected the mark symbol on the cursor line: %q", Line)
	}
	Screen := ivScreen(m)
	if !strings.Contains(Screen[len(Screen)-2], "1 marked") {
		t.Fatalf("the flags line should show the number of marks: %q", Screen[len(Screen)-2])
	}
	ivKeys(m, "space") // unmark
	if len(m.Marks) != 0 {
		t.Fatalf("space again should unmark")
	}
}

func TestInteractiveMarkColorKeepsForeground(t *testing.T) {
	m := ivSetup(t, 100, 30)
	ivKeys(m, "C") // colors on
	Bar := ivIndexOf(m, "bar")
	m.moveCursorTo(Bar)
	ivKeys(m, "space")
	Want := StyleMark.Render(ivMarkSymbol) + StyleDiff.Render("bar")
	if Cell := m.renderCell(ivRow{Index: Bar}, "left", false, false, 50); !strings.Contains(Cell, Want) {
		t.Fatalf("marked bar should have a red dot and keep its differs color: %q", Cell)
	}
}

func TestInteractiveMarksSurviveAndClear(t *testing.T) {
	m := ivSetup(t, 100, 30)
	m.moveCursorTo(ivIndexOf(m, "bar"))
	ivKeys(m, "space", "tab")
	m.moveCursorTo(ivIndexOf(m, "blub"))
	ivKeys(m, "space")
	ivKeys(m, "x", "d", "m", "0", "r") // swap, filters, reset, rescan
	if len(m.Marks) != 2 || !m.isMarked(ivIndexOf(m, "bar"), "left") || !m.isMarked(ivIndexOf(m, "blub"), "right") {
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

func TestInteractiveDeleteMarked(t *testing.T) {
	Dir := ivCopyTestdir(t)
	m := ivSetupDirs(t, Dir+"a/", Dir+"b/", 300, 30)
	m.jumpTo(ivIndexOf(m, "one/somefile"))
	// left: one/ and one/somefile (inside the marked folder, deleted once), right: blub
	for _, p := range []string{"one/", "one/somefile"} {
		m.moveCursorTo(ivIndexOf(m, p))
		ivKeys(m, "space")
	}
	ivKeys(m, "tab")
	m.moveCursorTo(ivIndexOf(m, "blub"))
	ivKeys(m, "space")
	ivKeys(m, "d") // only differences: hello.txt etc. hidden, but none of them is marked
	ivKeys(m, "D")
	Files, Folders, _ := countFolderContents(Dir + "a/one")
	Want := fmt.Sprintf("delete 2 marked entries (1 left, 1 right, folders with %s and %s inside)? y yes", plural(Files, "file"), plural(Folders, "folder"))
	if !strings.Contains(ivStatus(m), Want) || strings.Contains(ivStatus(m), "WARNING") {
		t.Fatalf("want %q in %q", Want, ivStatus(m))
	}
	ivKeys(m, "n")
	if _, Err := os.Stat(Dir + "a/one"); Err != nil || len(m.Marks) != 3 {
		t.Fatalf("cancel should delete nothing and keep the marks")
	}
	ivKeys(m, "D", "y")
	for _, p := range []string{"a/one", "b/blub"} {
		if _, Err := os.Stat(Dir + p); Err == nil {
			t.Fatalf("%s should be deleted", p)
		}
	}
	if _, Err := os.Stat(Dir + "b/one"); Err != nil {
		t.Fatalf("b/one must not be touched")
	}
	if len(m.Marks) != 0 || m.Message != "deleted 2 entries" {
		t.Fatalf("marks of deleted entries should be gone: %v %q", m.Marks, m.Message)
	}
}

func TestInteractiveDeleteMarkedHiddenWarning(t *testing.T) {
	Dir := ivCopyTestdir(t)
	m := ivSetupDirs(t, Dir+"a/", Dir+"b/", 300, 30)
	m.moveCursorTo(ivIndexOf(m, "hello.txt")) // same on both sides
	ivKeys(m, "space")
	ivKeys(m, "d") // hello.txt is hidden now
	if ivHasRow(m, "hello.txt") {
		t.Fatalf("hello.txt should be hidden with d")
	}
	ivKeys(m, "D")
	if !strings.HasPrefix(ivStatus(m), "WARNING: 1 of them not visible with the current filters!") {
		t.Fatalf("the warning should come first: %q", ivStatus(m))
	}
	ivKeys(m, "y")
	if _, Err := os.Stat(Dir + "a/hello.txt"); Err == nil {
		t.Fatalf("the hidden marked file should be deleted after the warning")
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

func TestInteractiveCopyFileOverwrites(t *testing.T) {
	Dir := ivCopyTestdir(t)
	m := ivSetupDirs(t, Dir+"a/", Dir+"b/", 300, 30)
	m.moveCursorTo(ivIndexOf(m, "bar"))
	ivKeys(m, "tab") // the active side does not matter for copying
	ivKeys(m, ">")
	if !strings.Contains(ivStatus(m), "copy 'bar' from left to right (1 file, 1 overwritten)? y yes") {
		t.Fatalf("unexpected question: %q", ivStatus(m))
	}
	ivKeys(m, "q") // cancel
	if ivRead(t, Dir+"b/bar") == ivRead(t, Dir+"a/bar") {
		t.Fatalf("cancel should not copy")
	}
	ivKeys(m, ">", "y")
	if ivRead(t, Dir+"b/bar") != ivRead(t, Dir+"a/bar") {
		t.Fatalf("b/bar should have the content of a/bar now")
	}
	L, _ := os.Stat(Dir + "a/bar")
	R, _ := os.Stat(Dir + "b/bar")
	if !L.ModTime().Equal(R.ModTime()) || L.Mode() != R.Mode() {
		t.Fatalf("modification time and mode should be kept")
	}
	if E := &(*m.Contents)[ivIndexOf(m, "bar")]; E.Differs || m.Message != "copied 1 entry to the right" {
		t.Fatalf("bar should be the same now: %q", m.Message)
	}
}

func TestInteractiveCopyIntoMissingFolder(t *testing.T) {
	Dir := ivCopyTestdir(t)
	m := ivSetupDirs(t, Dir+"a/", Dir+"b/", 300, 30)
	m.jumpTo(ivIndexOf(m, "potato/trouper")) // potato/ only exists on the left
	if ivCurrentName(m) != "potato/trouper" {
		t.Fatalf("cursor on %q", ivCurrentName(m))
	}
	ivKeys(m, ">", "y")
	if !exists(Dir + "b/potato/trouper") {
		t.Fatalf("b/potato/trouper should be created with its folder: %q", m.Message)
	}
	if exists(Dir + "b/potato/magic") {
		t.Fatalf("only trouper should be copied")
	}
}

func TestInteractiveCopyFolderMerges(t *testing.T) {
	Dir := ivCopyTestdir(t)
	os.WriteFile(Dir+"b/one/two/new.txt", []byte("new"), 0o644)
	m := ivSetupDirs(t, Dir+"a/", Dir+"b/", 300, 30)
	m.moveCursorTo(ivIndexOf(m, "one/"))
	ivKeys(m, "<")
	if !strings.Contains(ivStatus(m), "copy 'one/' from right to left (") {
		t.Fatalf("unexpected question: %q", ivStatus(m))
	}
	ivKeys(m, "y")
	if ivRead(t, Dir+"a/one/two/new.txt") != "new" {
		t.Fatalf("new.txt should be copied into the existing folder")
	}
	if !exists(Dir + "a/one/somefile") {
		t.Fatalf("files only on the left must stay (merge, not mirror)")
	}
}

func TestInteractiveCopyKeepsDestinationName(t *testing.T) {
	Dir := ivCopyTestdir(t)
	os.WriteFile(Dir+"b/MyFile.txt", []byte("from the right"), 0o644)
	m := ivSetupDirs(t, Dir+"a/", Dir+"b/", 300, 30)
	m.moveCursorTo(ivIndexOf(m, "myfile.txt"))
	ivKeys(m, "<", "y")
	Names, _ := os.ReadDir(Dir + "a")
	var Found []string
	for _, n := range Names {
		if strings.EqualFold(n.Name(), "myfile.txt") {
			Found = append(Found, n.Name())
		}
	}
	if len(Found) != 1 || Found[0] != "myfile.txt" || ivRead(t, Dir+"a/myfile.txt") != "from the right" {
		t.Fatalf("the left file should keep its name and get the content: %v", Found)
	}
}

func TestInteractiveCopyDirectionFollowsScreen(t *testing.T) {
	Dir := ivCopyTestdir(t)
	m := ivSetupDirs(t, Dir+"a/", Dir+"b/", 300, 30)
	ivKeys(m, "x") // b is on the left of the screen now
	m.moveCursorTo(ivIndexOf(m, "bar"))
	ivKeys(m, ">", "y") // screen left (b) to screen right (a)
	if ivRead(t, Dir+"a/bar") != ivRead(t, Dir+"b/bar") || ivRead(t, Dir+"a/bar") != "hello world\n" {
		t.Fatalf("after swapping > should copy b/bar to a/bar")
	}
}

func TestInteractiveCopyNothing(t *testing.T) {
	m := ivSetup(t, 300, 30)
	m.moveCursorTo(ivIndexOf(m, "blub")) // only on the right
	ivKeys(m, ">")
	if m.Confirm != nil || m.Message != "nothing to copy on the left" {
		t.Fatalf("got %q", m.Message)
	}
	// marks only on the left, copying from the right
	m.moveCursorTo(ivIndexOf(m, "bar"))
	ivKeys(m, "space", "<")
	if m.Confirm != nil || m.Message != "nothing marked on the right (the marks are on the left)" {
		t.Fatalf("got %q", m.Message)
	}
}

func TestInteractiveCopyMarked(t *testing.T) {
	Dir := ivCopyTestdir(t)
	m := ivSetupDirs(t, Dir+"a/", Dir+"b/", 300, 30)
	for _, p := range []string{"bar", "hello.txt"} {
		m.moveCursorTo(ivIndexOf(m, p))
		ivKeys(m, "space")
	}
	ivKeys(m, "d") // hello.txt is the same on both sides: hidden now
	m.moveCursorTo(ivIndexOf(m, "foo")) // the cursor entry is not copied when there are marks
	ivKeys(m, ">")
	if !strings.HasPrefix(ivStatus(m), "WARNING: 1 of them not visible with the current filters!   copy 2 marked entries from left to right (2 files, 2 overwritten)?") {
		t.Fatalf("unexpected question: %q", ivStatus(m))
	}
	FooBefore := ivRead(t, Dir+"b/foo")
	ivKeys(m, "y")
	if ivRead(t, Dir+"b/bar") != ivRead(t, Dir+"a/bar") || ivRead(t, Dir+"b/foo") != FooBefore {
		t.Fatalf("only the marked entries should be copied")
	}
	if len(m.Marks) != 0 || m.Message != "copied 2 entries to the right" {
		t.Fatalf("copied entries should be unmarked: %v %q", m.Marks, m.Message)
	}
}

func TestCopyEntrySymlinkAsLink(t *testing.T) {
	Dir := t.TempDir()
	os.Mkdir(Dir+"/target", 0o755)
	os.WriteFile(Dir+"/target/f", []byte("x"), 0o644)
	os.Mkdir(Dir+"/src", 0o755)
	if Err := os.Symlink("../target", Dir+"/src/link"); Err != nil {
		t.Skip(Err)
	}
	if Err := copyEntry(Dir+"/src", Dir+"/dst"); Err != nil {
		t.Fatal(Err)
	}
	Info, Err := os.Lstat(Dir + "/dst/link")
	if Err != nil || Info.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("the link should be copied as link")
	}
	if Target, _ := os.Readlink(Dir + "/dst/link"); Target != "../target" {
		t.Fatalf("got link target %q", Target)
	}
}

func TestCopyEntryNotIntoItself(t *testing.T) {
	Dir := t.TempDir()
	os.MkdirAll(Dir+"/a/b", 0o755)
	if Err := copyEntry(Dir+"/a", Dir+"/a/b/a"); Err == nil {
		t.Fatalf("copying a folder into itself should fail")
	}
}
