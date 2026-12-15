package main

// imports <<<
import (
	"errors"
	"fmt"
	"os"
	"io/fs"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/term"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
) // >>>

// The interactive mode shows both trees side by side with one shared cursor line.
// It works on the same []Entry as the static output: scanning, comparing and
// selecting (selectEntries) happen before. Filters are toggled by setting the same
// Arg_* variables as the command line options and running selectEntries again,
// so the screen always shows what the static output would show with these flags.

// types <<<
type ivRow struct {
	Index  int    // index into the contents slice
	Prefix string // tree drawing characters in front of the name, e.g. "│   ├── "
}

// ivDiffDoneMsg is sent when the external diff tool has finished
type ivDiffDoneMsg struct {
	Index int   // entry that was opened
	Err   error // error of the command, nil if it exited with 0
}

// ivMark is a marked entry on one side ("left"/"right" of the data, not of the screen)
type ivMark struct {
	Side string
	Path string // NormPath
}

// ivConfirm is a question that waits for y
type ivConfirm struct {
	Question string
	Action   func()
}

// ivSettings holds everything that can be toggled by key, see captureSettings/applySettings
type ivSettings struct {
	Diff, Same, Files, Folders                       bool
	HideEmptyFolders, IgnoreEmptyFiles, IgnoreEmptyFolders bool
	Orphans, NoOrphans, LeftOrphans, RightOrphans    bool
	LeftYounger, RightYounger, LeftBigger, RightBigger bool
	Size, Time, Content                              bool
	Swap, Info, Color                                bool
	All, AllWithGit                                  bool // decided by the scan, changing them rescans
}

type ivModel struct {
	Contents *[]Entry
	Children map[int][]int // entry index -> indices of its visible children, 0 is the root
	Parent   map[int]int   // entry index -> index of its parent folder, 0 is the root
	Expanded map[int]bool  // folder index -> folder is open
	Rows     []ivRow       // the currently visible lines of the tree, rebuilt when folders open/close
	Cursor   int           // index into Rows
	Offset   int           // index of the first row on screen
	Width    int
	Height   int
	TreePos  map[int]int   // entry index -> position in the fully opened tree (depth first), used by n/N
	Targets  []int         // entry indices to jump to with n/N, in tree order, see isJumpTarget()
	DiffsIn  map[int]int   // folder index -> number of jump targets below it, shown in the status line
	OffsetTried map[int]bool // files whose first difference was looked up for the status line
	Message  string        // shown in the status line until the next key
	ShowHelp bool          // the help screen is shown instead of the trees
	ActiveRight bool       // the right half of the cursor line is active (screen side, not swapped), changed only with tab
	Confirm  *ivConfirm    // a question in the status line, y runs the action, any other key cancels
	Marks    map[ivMark]bool // marked entries, by data side and path, so they survive swapping, filters and rescans

	StartInclude, StartExclude RegExes // -I/-E of the command line, U goes back to them

	Start          ivSettings // settings at the start, restored with the 0 key
	ContentLevel   int        // file contents compared: 0 not yet, 1 differs or not, 2 also the position of the first difference
	EmptyFoldersOK bool       // Entry.IsEmpty is known for folders (only read with --ignore-empty-folders)
}
// >>>

// layout <<<
const (
	ivHeaderLines = 1 // root folder names
	ivFooterLines = 2 // flags line and status line
	ivDivider     = " │ "
)

var (
	StyleCursor         = lipgloss.NewStyle().Reverse(true)   // active half of the cursor line
	StyleCursorInactive = lipgloss.NewStyle().Underline(true) // other half
	StyleStatus         = lipgloss.NewStyle().Reverse(true)
	StyleMark           = lipgloss.NewStyle().Foreground(lipgloss.Color("9")) // the dot in front of marked names
)

const ivMarkSymbol = "● " // in front of marked names, also visible without colors and on the cursor line

var ivHelpText = []string{
	"navigation",
	"  j / k         down / up",
	"  l / h         open folder, go into open folder / close folder, go to parent",
	"  L / H         open / close folder and everything below it",
	"  + / -         open / close all folders",
	"  g / G         top / bottom",
	"  { / }         half page up / down",
	"  n / N         next / previous difference",
	"  enter         open the file pair in the diff tool, DIFFEE_DIFFCMD, default: vimdiff {left} {right}",
	"  r             rescan both folders",
	"  tab           switch the active side of the cursor line",
	"",
	"file actions (always ask first, y confirms, any other key cancels)",
	"  space         mark / unmark the entry on the active side and move down",
	"  backspace     remove all marks",
	"  < / >         copy to the left / to the right, the marked entries of the source side,",
	"                without marks the entry under the cursor (folders are merged, files overwritten)",
	"  D             delete the marked entries, without marks the entry on the active side",
	"                (folders with everything in them)",
	"",
	"filters (toggle, same letters as the command line options)",
	"  d / m         only different / only same",
	"  f / F         only files / only folders",
	"  o / O         only orphans / no orphans",
	"  [ / ]         only left / only right orphans          (-l / -r)",
	"  y / Y         only younger left / right",
	"  b / B         only bigger left / right",
	"  e             hide folders that appear empty after filtering",
	"  I / E         include / exclude the entry, on both sides   (-I / -E, rescans)",
	"                I on an included entry removes the include",
	"  U             back to the -I/-E of the command line, again: remove all",
	"  a / A         show dotfiles / also .git                (rescans)",
	"  z / Z         ignore empty files / folders",
	"  0             back to the settings at the start",
	"",
	"comparison and display",
	"  c / s / t     compare content / size / time",
	"  x             swap sides",
	"  i             show info                                (-n)",
	"  C             colors on / off",
	"",
	"  ?             close this help",
	"  q             quit",
}
// >>>

func captureSettings() ivSettings {// <<<
	return ivSettings{
		Diff: Arg_Diff, Same: Arg_Same, Files: Arg_Files, Folders: Arg_Folders,
		HideEmptyFolders: Arg_HideEmptyFolders, IgnoreEmptyFiles: Arg_IgnoreEmptyFiles, IgnoreEmptyFolders: Arg_IgnoreEmptyFolders,
		Orphans: Arg_Orphans, NoOrphans: Arg_NoOrphans, LeftOrphans: Arg_LeftOrphans, RightOrphans: Arg_RightOrphans,
		LeftYounger: Arg_LeftYounger, RightYounger: Arg_RightYounger, LeftBigger: Arg_LeftBigger, RightBigger: Arg_RightBigger,
		Size: Arg_Size, Time: Arg_Time, Content: Arg_Content,
		Swap: Arg_Swap, Info: Arg_Info, Color: ColorOn,
		All: Arg_All, AllWithGit: Arg_AllWithGit,
	}
}// >>>

func applySettings(s ivSettings) {// <<<
	Arg_Diff, Arg_Same, Arg_Files, Arg_Folders = s.Diff, s.Same, s.Files, s.Folders
	Arg_HideEmptyFolders, Arg_IgnoreEmptyFiles, Arg_IgnoreEmptyFolders = s.HideEmptyFolders, s.IgnoreEmptyFiles, s.IgnoreEmptyFolders
	Arg_Orphans, Arg_NoOrphans, Arg_LeftOrphans, Arg_RightOrphans = s.Orphans, s.NoOrphans, s.LeftOrphans, s.RightOrphans
	Arg_LeftYounger, Arg_RightYounger, Arg_LeftBigger, Arg_RightBigger = s.LeftYounger, s.RightYounger, s.LeftBigger, s.RightBigger
	Arg_Size, Arg_Time, Arg_Content = s.Size, s.Time, s.Content
	Arg_Swap, Arg_Info = s.Swap, s.Info
	Arg_All, Arg_AllWithGit = s.All, s.AllWithGit
	if s.Color {
		setColor()
	} else {
		setNoColor()
	}
}// >>>

func newIvModel(contents *[]Entry) *ivModel {// <<<
	m := &ivModel{
		Contents:       contents,
		Expanded:       make(map[int]bool), // all folders closed at the start
		Start:          captureSettings(),
		StartInclude:   append(RegExes(nil), Arg_Include...),
		StartExclude:   append(RegExes(nil), Arg_Exclude...),
		EmptyFoldersOK: Arg_IgnoreEmptyFolders,
	}

	// what getDirContentInformation already compared, see needContentCompare/showContentDiff
	if !Arg_Size && !Arg_Time {
		m.ContentLevel = 1
		if Arg_Info {
			m.ContentLevel = 2
		}
	}

	m.buildTree()
	m.findTargets()
	m.buildRows()
	return m
}// >>>

func (m *ivModel) buildTree() {// <<<
// parent/children relations of the visible entries
	m.Children = make(map[int][]int)
	m.Parent   = make(map[int]int)

	// the contents are sorted, so a parent folder is always found before its children
	IndexOf := map[string]int{"": 0}
	for i := 1; i < len(*m.Contents); i++ {
		E := &(*m.Contents)[i]
		IndexOf[E.NormPath] = i
		if !E.Visible {
			continue
		}
		P := IndexOf[parentPath(E.NormPath)]
		m.Parent[i] = P
		m.Children[P] = append(m.Children[P], i)
	}
}// >>>

func (m *ivModel) loadMissingData() {// <<<
// loads data that a toggled setting needs but that was not loaded at the start
	if !Arg_Size && !Arg_Time { // content mode
		Need := 1
		if Arg_Info {
			Need = 2
		}
		if m.ContentLevel < Need {
			for i := 1; i < len(*m.Contents); i++ {
				E := &(*m.Contents)[i]
				if E.IsDir || E.IsMissing["left"] || E.IsMissing["right"] {
					continue
				}
				E.IsDiff, E.DiffOffset = compareFiles(E.Path["left"], E.Path["right"], E.Size["left"], E.Size["right"], Need == 2)
			}
			m.ContentLevel = Need
		}
	}

	if Arg_IgnoreEmptyFolders && !m.EmptyFoldersOK {
		for i := 1; i < len(*m.Contents); i++ {
			E := &(*m.Contents)[i]
			if E.IsDir {
				E.IsEmpty = (E.IsMissing["left"]  || isEmptyFolder(E.Path["left"])) &&
				            (E.IsMissing["right"] || isEmptyFolder(E.Path["right"]))
			}
		}
		m.EmptyFoldersOK = true
	}
}// >>>

func (m *ivModel) refresh() {// <<<
// after a setting changed: select again and rebuild everything that depends on it
	m.loadMissingData()
	m.pruneMarks()
	selectEntries(m.Contents)
	m.buildTree()
	m.findTargets()
	m.buildRows()
}// >>>

func toggle(setting *bool, others ...*bool) {// <<<
// flips a setting, switching it on turns the settings off that can not be combined with it
	*setting = !*setting
	if *setting {
		for _, o := range others {
			*o = false
		}
	}
}// >>>

func isJumpTarget(E *Entry) bool {// <<<
// an entry n/N jumps to: a file that differs (content, size or time, orphan, casing with -k),
// or a folder that differs by itself (orphan, casing with -k). Folders that only differ
// because of their contents are not targets, the differing entries inside are.
	if !E.IsDir {
		return E.Differs
	}
	return E.IsOrphan["left"] || E.IsOrphan["right"] || (Arg_CaseSensitive && E.IsCaseDiff)
}// >>>

func (m *ivModel) findTargets() {// <<<
// walks the fully opened tree once and collects the jump targets in display order.
// The contents of an orphan folder are not visited, the folder itself is the target.
	m.TreePos = make(map[int]int)
	m.Targets = m.Targets[:0]
	m.DiffsIn = make(map[int]int)

	var walk func(idx int)
	walk = func(idx int) {
		for _, c := range m.Children[idx] {
			m.TreePos[c] = len(m.TreePos)
			E := &(*m.Contents)[c]
			if isJumpTarget(E) {
				m.Targets = append(m.Targets, c)
				for P := m.Parent[c]; P != 0; P = m.Parent[P] {
					m.DiffsIn[P]++
				}
			}
			if !(E.IsDir && (E.IsOrphan["left"] || E.IsOrphan["right"])) {
				walk(c)
			}
		}
	}
	walk(0)
}// >>>

func (m *ivModel) moveCursorTo(idx int) {// <<<
	for r, row := range m.Rows {
		if row.Index == idx {
			m.Cursor = r
			return
		}
	}
}// >>>

func (m *ivModel) jumpTo(idx int) {// <<<
// opens all parent folders of the entry and moves the cursor onto it
	for P := m.Parent[idx]; P != 0; P = m.Parent[P] {
		m.Expanded[P] = true
	}
	m.buildRows()
	m.moveCursorTo(idx)
}// >>>

func (m *ivModel) jumpDiff(forward bool) {// <<<
// n/N: jumps to the next/previous difference, wraps around at the end like a vim search.
// Entries inside an orphan folder are not in TreePos, they jump relative to the orphan folder.
	if len(m.Targets) == 0 {
		m.Message = "no differences"
		return
	}

	Current := m.Rows[m.Cursor].Index
	Pos, Known := m.TreePos[Current]
	for !Known { // inside an orphan folder: use the position of the orphan folder
		Current = m.Parent[Current]
		Pos, Known = m.TreePos[Current]
	}

	if forward {
		for _, t := range m.Targets {
			if m.TreePos[t] > Pos {
				m.jumpTo(t)
				return
			}
		}
		m.jumpTo(m.Targets[0])
		m.Message = "continued at top"
	} else {
		for i := len(m.Targets) - 1; i >= 0; i-- {
			if m.TreePos[m.Targets[i]] < Pos {
				m.jumpTo(m.Targets[i])
				return
			}
		}
		m.jumpTo(m.Targets[len(m.Targets)-1])
		m.Message = "continued at bottom"
	}
}// >>>

func (m *ivModel) setExpandedRecursive(idx int, open bool) {// <<<
// opens/closes the folder and all folders below it
	if m.hasChildren(idx) {
		m.Expanded[idx] = open
	}
	for _, c := range m.Children[idx] {
		m.setExpandedRecursive(c, open)
	}
}// >>>

func (m *ivModel) buildRows() {// <<<
// buildRows flattens the tree into lines, only descending into open folders.
// The cursor stays on the same entry if it is still visible, otherwise it goes to
// the nearest entry above it (the contents are sorted in display order).

	var CursorEntry int = -1
	if m.Cursor < len(m.Rows) {
		CursorEntry = m.Rows[m.Cursor].Index
	}

	m.Rows = m.Rows[:0]

	var walk func(idx int, prefix string)
	walk = func(idx int, prefix string) {
		Kids := m.Children[idx]
		for k, c := range Kids {
			Branch, Next := "├── ", "│   "
			if k == len(Kids)-1 {
				Branch, Next = "└── ", "    "
			}
			m.Rows = append(m.Rows, ivRow{Index: c, Prefix: prefix + Branch})
			if m.Expanded[c] {
				walk(c, prefix+Next)
			}
		}
	}
	walk(0, "")

	m.Cursor = 0
	for r, row := range m.Rows {
		if row.Index > CursorEntry {
			break
		}
		m.Cursor = r // the last row up to the old entry
	}
	m.clampCursor()
}// >>>

func (m *ivModel) treeHeight() int {// <<<
	H := m.Height - ivHeaderLines - ivFooterLines
	if H < 1 {
		H = 1
	}
	return H
}// >>>

func (m *ivModel) clampCursor() {// <<<
// keeps the cursor inside the rows and scrolls so that it is on screen
	if m.Cursor >= len(m.Rows) {
		m.Cursor = len(m.Rows) - 1
	}
	if m.Cursor < 0 {
		m.Cursor = 0
	}
	H := m.treeHeight()
	if m.Cursor < m.Offset {
		m.Offset = m.Cursor
	}
	if m.Cursor >= m.Offset+H {
		m.Offset = m.Cursor - H + 1
	}
	if MaxOffset := len(m.Rows) - H; m.Offset > MaxOffset { // no empty space at the bottom when the tree is long enough
		m.Offset = max(MaxOffset, 0)
	}
	if m.Offset < 0 {
		m.Offset = 0
	}
}// >>>

func (m *ivModel) hasChildren(idx int) bool {// <<<
	return len(m.Children[idx]) > 0
}// >>>

func (m *ivModel) Init() tea.Cmd {// <<<
	return nil
}// >>>

func (m *ivModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {// <<<
	Cmd := m.update(msg)
	m.loadCursorOffset() // after every change, the cursor may be on another file now
	return m, Cmd
}// >>>

func (m *ivModel) update(msg tea.Msg) tea.Cmd {// <<<
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.Width, m.Height = msg.Width, msg.Height
		m.clampCursor()

	case ivDiffDoneMsg:
		m.rereadEntry(msg.Index) // the file may have been changed or created in the diff tool
		var ExitErr *exec.ExitError
		if errors.As(msg.Err, &ExitErr) {
			if ExitErr.ExitCode() > 1 { // 1 usually means "files differ" for diff tools
				m.Message = fmt.Sprintf("diff tool exited with code %d", ExitErr.ExitCode())
			}
		} else if msg.Err != nil {
			m.Message = fmt.Sprintf("diff tool failed: %v", msg.Err)
		}

	case tea.KeyPressMsg:
		m.Message = ""
		Key := msg.String()

		if m.Confirm != nil { // y runs the action, every other key (also q) only cancels
			Action := m.Confirm.Action
			m.Confirm = nil
			if Key == "y" {
				Action()
			} else {
				m.Message = "cancelled"
			}
			m.clampCursor()
			return nil
		}
		if Key == "q" || Key == "ctrl+c" {
			return tea.Quit
		}
		if m.ShowHelp { // any key closes the help
			m.ShowHelp = false
			return nil
		}
		if Key == "?" {
			m.ShowHelp = true
			return nil
		}
		if m.handleSettingKey(Key) {
			return nil
		}
		if len(m.Rows) == 0 {
			return nil
		}

		Half := max(m.treeHeight()/2, 1)
		Current := m.Rows[m.Cursor].Index

		switch Key {
		case "j", "down":
			m.Cursor++
		case "k", "up":
			m.Cursor--
		case "g", "home":
			m.Cursor = 0
		case "G", "end":
			m.Cursor = len(m.Rows) - 1
		case "}", "pgdown":
			m.Cursor += Half
		case "{", "pgup":
			m.Cursor -= Half
		case "n":
			m.jumpDiff(true)
		case "N":
			m.jumpDiff(false)
		case "enter": // open the file pair in the diff tool, nothing on folders for now
			if !(*m.Contents)[Current].IsDir {
				return m.openDiff(Current)
			}
		case "r":
			m.rescan()
			m.Message = "rescanned"
		case "tab":
			m.ActiveRight = !m.ActiveRight
		case "I":
			m.includeExclude(Current, true)
		case "E":
			m.includeExclude(Current, false)
		case "U":
			m.undoIncludeExclude()
		case "D":
			if len(m.Marks) > 0 {
				m.askDeleteMarked()
			} else {
				m.askDelete(Current)
			}
		case "<":
			m.askCopy(Current, "right", "left")
		case ">":
			m.askCopy(Current, "left", "right")
		case "space":
			m.toggleMark(Current)
		case "backspace":
			switch N := len(m.Marks); N {
			case 0:
				m.Message = "no marks"
			default:
				m.Marks = nil
				m.Message = plural(N, "mark") + " removed"
			}
		case "l", "right": // open a folder, or go to the first child of an open folder
			if m.hasChildren(Current) {
				if !m.Expanded[Current] {
					m.Expanded[Current] = true
					m.buildRows()
				} else {
					m.Cursor++
				}
			}
		case "h", "left": // close an open folder, or go to the parent folder
			if m.Expanded[Current] {
				m.Expanded[Current] = false
				m.buildRows()
			} else if P := m.Parent[Current]; P != 0 {
				m.moveCursorTo(P)
			}
		case "L": // open the folder and everything below it
			m.setExpandedRecursive(Current, true)
			m.buildRows()
		case "H": // close the folder and everything below it, on a file: the parent folder
			Target := Current
			if !m.hasChildren(Current) && m.Parent[Current] != 0 {
				Target = m.Parent[Current]
			}
			m.setExpandedRecursive(Target, false)
			m.buildRows()
			m.moveCursorTo(Target)
		case "+":
			m.setExpandedRecursive(0, true)
			m.buildRows()
		case "-":
			m.setExpandedRecursive(0, false)
			m.buildRows()
		}
		m.clampCursor()
	}

	return nil
}// >>>

func (m *ivModel) loadCursorOffset() {// <<<
// the position of the first difference of the file under the cursor, for the status line.
// Only when the contents were compared, it reads one file pair up to the first difference.
	if len(m.Rows) == 0 || m.ContentLevel == 0 {
		return
	}
	idx := m.Rows[m.Cursor].Index
	E := &(*m.Contents)[idx]
	if E.IsDir || !E.IsDiff || E.DiffOffset > 0 || E.IsMissing["left"] || E.IsMissing["right"] || m.OffsetTried[idx] {
		return
	}
	if m.OffsetTried == nil {
		m.OffsetTried = make(map[int]bool)
	}
	m.OffsetTried[idx] = true // not again, e.g. if a file can not be read
	_, E.DiffOffset = compareFiles(E.Path["left"], E.Path["right"], E.Size["left"], E.Size["right"], true)
}// >>>

func (m *ivModel) cursorDetails() string {// <<<
// details of the entry under the cursor for the status line, both sides as shown on the screen
	if len(m.Rows) == 0 {
		return ""
	}
	E := &(*m.Contents)[m.Rows[m.Cursor].Index]
	LeftSide, RightSide := "left", "right"
	if Arg_Swap {
		LeftSide, RightSide = RightSide, LeftSide
	}
	Short := map[string]string{LeftSide: "L", RightSide: "R"}

	Name := E.RealName[LeftSide] // as on disk, both names are on the screen anyway if they differ in case
	if E.IsMissing[LeftSide] {
		Name = E.RealName[RightSide]
	}
	var Parts []string

	if E.IsDir {
		switch {
		case E.IsOrphan[LeftSide]:
			Parts = append(Parts, "only left")
		case E.IsOrphan[RightSide]:
			Parts = append(Parts, "only right")
		default:
			if Arg_CaseSensitive && E.IsCaseDiff {
				Parts = append(Parts, "name differs in case")
			}
			switch N := m.DiffsIn[m.Rows[m.Cursor].Index]; N {
			case 0:
				Parts = append(Parts, "no differences inside")
			case 1:
				Parts = append(Parts, "1 difference inside")
			default:
				Parts = append(Parts, fmt.Sprintf("%d differences inside", N))
			}
		}
		return Name + "   " + strings.Join(Parts, "   ")
	}

	fileInfo := func(side string) string {
		return fmt.Sprintf("%d B  %s", E.Size[side], E.ModTime[side].Format("2006-01-02 15:04:05"))
	}
	switch {
	case E.IsOrphan[LeftSide]:
		Parts = append(Parts, "only left", fileInfo(LeftSide))
	case E.IsOrphan[RightSide]:
		Parts = append(Parts, "only right", fileInfo(RightSide))
	default:
		Parts = append(Parts, Short[LeftSide]+": "+fileInfo(LeftSide), Short[RightSide]+": "+fileInfo(RightSide))
		if Arg_CaseSensitive && E.IsCaseDiff {
			Parts = append(Parts, "name differs in case")
		}
		if m.ContentLevel > 0 { // content known
			switch {
			case !E.IsDiff:
				Parts = append(Parts, "same content")
			case E.DiffOffset > 0:
				Parts = append(Parts, fmt.Sprintf("differs at byte %d", E.DiffOffset))
			default:
				Parts = append(Parts, "content differs")
			}
		}
	}
	return Name + "   " + strings.Join(Parts, "   ")
}// >>>

func (m *ivModel) handleSettingKey(key string) bool {// <<<
// toggles a setting, returns false if the key is not a setting key
	All, AllWithGit := Arg_All, Arg_AllWithGit
	switch key {
	case "a": toggle(&Arg_All, &Arg_AllWithGit)
	case "A": toggle(&Arg_AllWithGit, &Arg_All)
	case "d": toggle(&Arg_Diff, &Arg_Same)
	case "m": toggle(&Arg_Same, &Arg_Diff)
	case "f": toggle(&Arg_Files, &Arg_Folders)
	case "F": toggle(&Arg_Folders, &Arg_Files)
	case "o": toggle(&Arg_Orphans,      &Arg_NoOrphans, &Arg_LeftOrphans, &Arg_RightOrphans)
	case "O": toggle(&Arg_NoOrphans,    &Arg_Orphans,   &Arg_LeftOrphans, &Arg_RightOrphans)
	case "[": toggle(&Arg_LeftOrphans,  &Arg_Orphans,   &Arg_NoOrphans,   &Arg_RightOrphans)
	case "]": toggle(&Arg_RightOrphans, &Arg_Orphans,   &Arg_NoOrphans,   &Arg_LeftOrphans)
	case "y": toggle(&Arg_LeftYounger,  &Arg_RightYounger)
	case "Y": toggle(&Arg_RightYounger, &Arg_LeftYounger)
	case "b": toggle(&Arg_LeftBigger,   &Arg_RightBigger)
	case "B": toggle(&Arg_RightBigger,  &Arg_LeftBigger)
	case "e": toggle(&Arg_HideEmptyFolders)
	case "z": toggle(&Arg_IgnoreEmptyFiles)
	case "Z": toggle(&Arg_IgnoreEmptyFolders)
	case "c": Arg_Content, Arg_Size, Arg_Time = true, false, false
	case "s": Arg_Content, Arg_Size, Arg_Time = false, true, false
	case "t": Arg_Content, Arg_Size, Arg_Time = false, false, true
	case "x": toggle(&Arg_Swap)
	case "i": toggle(&Arg_Info)
	case "C":
		if ColorOn {
			setNoColor()
		} else {
			setColor()
		}
	case "0":
		applySettings(m.Start)
		m.Message = "back to the settings at the start"
	default:
		return false
	}
	if Arg_All != All || Arg_AllWithGit != AllWithGit {
		m.rescan() // dotfiles are decided by the scan
	} else {
		m.refresh()
	}
	return true
}// >>>

func (m *ivModel) currentFlags() string {// <<<
// the current settings as command line flags, so they can be reused e.g. with -p
	var F []string
	add := func(on bool, flag string) {
		if on {
			F = append(F, flag)
		}
	}
	// input, not toggleable
	add(Arg_All && !Arg_AllWithGit, "-a")
	add(Arg_AllWithGit, "-A")
	add(Arg_Depth != 0, fmt.Sprintf("-D %d", Arg_Depth))
	for _, r := range Arg_Include {
		F = append(F, "-I "+shellQuote(r.String()))
	}
	for _, r := range Arg_Exclude {
		F = append(F, "-E "+shellQuote(r.String()))
	}
	add(Arg_CaseSensitive, "-k")
	add(Arg_StrictCase, "-K")
	// comparison
	add(Arg_Size, "-s")
	add(Arg_Time, "-t")
	add(Arg_Content, "-c")
	// filters
	add(Arg_Diff, "-d")
	add(Arg_Same, "-m")
	add(Arg_Files, "-f")
	add(Arg_Folders, "-F")
	add(Arg_Orphans, "-o")
	add(Arg_NoOrphans, "-O")
	add(Arg_LeftOrphans, "-l")
	add(Arg_RightOrphans, "-r")
	add(Arg_LeftYounger, "-y")
	add(Arg_RightYounger, "-Y")
	add(Arg_LeftBigger, "-b")
	add(Arg_RightBigger, "-B")
	add(Arg_HideEmptyFolders, "-e")
	add(Arg_IgnoreEmptyFiles, "-z")
	add(Arg_IgnoreEmptyFolders, "-Z")
	// display
	add(Arg_Swap, "-x")
	add(Arg_Info, "-n")
	add(!ColorOn, "-C")
	if len(F) == 0 {
		return "none"
	}
	return strings.Join(F, " ")
}// >>>

func compareModeName() string {// <<<
	if Arg_Size {
		return "size"
	}
	if Arg_Time {
		return "time"
	}
	return "content"
}// >>>

func (m *ivModel) columnWidths() (int, int) {// <<<
// left and right column width, the right column gets the odd column
	Usable := m.Width - ansi.StringWidth(ivDivider)
	Left   := max(Usable/2, 1)
	Right  := max(Usable-Left, 1)
	return Left, Right
}// >>>

func fitWidth(s string, width int) string {// <<<
// cuts a (possibly colored) string to the given width and pads it with spaces
	s = ansi.Truncate(s, width, "…")
	if Pad := width - ansi.StringWidth(s); Pad > 0 {
		s += strings.Repeat(" ", Pad)
	}
	return s
}// >>>

func (m *ivModel) folderMarker(idx int) string {// <<<
	E := &(*m.Contents)[idx]
	if !E.IsDir {
		return ""
	}
	if !m.hasChildren(idx) { // nothing to open
		return ""
	}
	if m.Expanded[idx] {
		return "▼ "
	}
	return "▶ "
}// >>>

func (m *ivModel) renderCell(row ivRow, side string, selected bool, active bool, W int) string {// <<<
	E := &(*m.Contents)[row.Index]
	Marker := m.folderMarker(row.Index)

	if selected { // plain text, so the highlighting is not interrupted by color codes
		Name := E.RealName[side]
		if E.IsMissing[side] {
			Name = strings.Repeat("░", len(E.Name))
		}
		if m.isMarked(row.Index, side) {
			Name = ivMarkSymbol + Name
		}
		Text := fitWidth(row.Prefix+Marker+Name+infoText(E, side), W)
		if active {
			return StyleCursor.Render(Text)
		}
		return StyleCursorInactive.Render(Text)
	}
	if E.IsMissing[side] {
		return fitWidth(row.Prefix+Marker+decorateText(E, side), W)
	}

	Style := entryStyle(E, side)
	if E.IsDir && !E.IsOrphan["left"] && !E.IsOrphan["right"] && m.DiffsIn[row.Index] > 0 {
		// differences inside (what n/N jumps to with the current filters): the "differs" color,
		// open or closed, it wins over the case color, orphan folders keep their own color
		Style = StyleDiff
	}
	Mark := ""
	if m.isMarked(row.Index, side) {
		Mark = ivMarkSymbol
		if ColorOn {
			Mark = StyleMark.Render(ivMarkSymbol)
		}
	}
	return fitWidth(row.Prefix+Marker+Mark+Style.Render(E.RealName[side])+infoText(E, side), W)
}// >>>

func (m *ivModel) View() tea.View {// <<<
	if m.Width == 0 { // size not known yet
		return tea.NewView("")
	}

	LW, RW := m.columnWidths()
	var Lines []string

	LeftSide, RightSide := "left", "right"
	if Arg_Swap {
		LeftSide, RightSide = RightSide, LeftSide
	}

	// header: root folder names
	LeftTitle, RightTitle := rootDisplayNames(m.Contents)
	if Arg_Swap {
		LeftTitle, RightTitle = RightTitle, LeftTitle
	}
	LeftTitle, _  = shortenPath(LeftTitle, "", LW)
	_, RightTitle = shortenPath("", RightTitle, RW)
	Lines = append(Lines, fitWidth(StyleRoot.Render(LeftTitle), LW)+ivDivider+fitWidth(StyleRoot.Render(RightTitle), RW))

	// tree, or the help
	H := m.treeHeight()
	if m.ShowHelp {
		for r := 0; r < H; r++ {
			Line := ""
			if r < len(ivHelpText) {
				Line = "  " + ivHelpText[r]
			}
			Lines = append(Lines, fitWidth(Line, m.Width))
		}
	} else {
		for r := m.Offset; r < m.Offset+H; r++ {
			if r >= len(m.Rows) {
				Lines = append(Lines, fitWidth("", LW)+ivDivider+fitWidth("", RW))
				continue
			}
			Selected := (r == m.Cursor)
			Lines = append(Lines, m.renderCell(m.Rows[r], LeftSide, Selected, !m.ActiveRight, LW)+ivDivider+m.renderCell(m.Rows[r], RightSide, Selected, m.ActiveRight, RW))
		}
	}

	// flags line: current settings
	Compare := "compare: " + compareModeName() + " "
	if N := len(m.Marks); N > 0 {
		Compare = fmt.Sprintf("%d marked   ", N) + Compare
	}
	Flags   := " flags: " + m.currentFlags()
	Flags    = fitWidth(Flags, max(m.Width-ansi.StringWidth(Compare), 0))
	Lines = append(Lines, fitWidth(Flags+Compare, m.Width))

	// status line: position, hints or message
	Position := "0/0"
	if len(m.Rows) > 0 {
		Position = fmt.Sprintf("%d/%d", m.Cursor+1, len(m.Rows))
	}
	Status := fmt.Sprintf(" %s   %s", Position, m.cursorDetails())
	if m.ShowHelp {
		Status = " any key closes the help"
	} else if m.Confirm != nil {
		Status = " " + m.Confirm.Question
	} else if m.Message != "" {
		Status = fmt.Sprintf(" %s   %s", Position, m.Message)
	}
	Help  := "? help "
	Status = fitWidth(Status, max(m.Width-ansi.StringWidth(Help), 0))
	Lines = append(Lines, StyleStatus.Render(fitWidth(Status+Help, m.Width)))

	View := tea.NewView(strings.Join(Lines, "\n"))
	View.AltScreen = true // own screen, the terminal content is restored on exit
	return View
}// >>>

func diffCommand() (string, bool) {// <<<
// the configured diff tool command, or vimdiff if it is installed
	if Cmd := os.Getenv("DIFFEE_DIFFCMD"); Cmd != "" {
		return Cmd, true
	}
	if _, Err := exec.LookPath("vimdiff"); Err == nil {
		return "vimdiff {left} {right}", true
	}
	return "", false
}// >>>

func shellQuote(s string) string {// <<<
// quotes a path for sh: 'it'\''s' -> it's
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}// >>>

func (m *ivModel) diffCommandLine(idx int) (string, bool) {// <<<
// the shell command for the entry: {left}/{right} are the paths as shown on screen (swap
// is respected), for a missing side the path where the file would be, so it can be created
	Cmd, Found := diffCommand()
	if !Found {
		return "", false
	}
	E := &(*m.Contents)[idx]
	LeftSide, RightSide := "left", "right"
	if Arg_Swap {
		LeftSide, RightSide = RightSide, LeftSide
	}
	// one pass, so a path containing "{right}" is not replaced again
	return strings.NewReplacer("{left}", shellQuote(E.Path[LeftSide]), "{right}", shellQuote(E.Path[RightSide])).Replace(Cmd), true
}// >>>

func (m *ivModel) openDiff(idx int) tea.Cmd {// <<<
	Line, Found := m.diffCommandLine(idx)
	if !Found {
		m.Message = `no diff tool found, set DIFFEE_DIFFCMD, e.g. "icdiff {left} {right} | less -R"`
		return nil
	}
	return tea.ExecProcess(exec.Command("sh", "-c", Line), func(err error) tea.Msg {
		return ivDiffDoneMsg{Index: idx, Err: err}
	})
}// >>>

func (m *ivModel) rereadEntry(idx int) {// <<<
// reads one file pair again after the diff tool, a missing file may exist now
	E    := &(*m.Contents)[idx]
	Root := (*m.Contents)[0].Path
	Pair := PathPair{Key: E.NormPath}
	relative := func(side string) string {
		if _, Err := os.Stat(E.Path[side]); Err != nil {
			return ""
		}
		return strings.TrimPrefix(E.Path[side], Root[side])
	}
	Pair.Left, Pair.Right = relative("left"), relative("right")
	*E = makeEntry(Root["left"], Root["right"], Pair)
	delete(m.OffsetTried, idx) // the content may have changed
	m.refresh()
}// >>>

func (m *ivModel) rescan() {// <<<
// scans both folders again, open folders stay open and the cursor stays on its entry
// (or the nearest entry above it, if it is gone)
	Root := (*m.Contents)[0].Path

	OpenPaths := make(map[string]bool)
	for idx, Open := range m.Expanded {
		if Open {
			OpenPaths[(*m.Contents)[idx].NormPath] = true
		}
	}
	CursorPath := ""
	if len(m.Rows) > 0 {
		CursorPath = (*m.Contents)[m.Rows[m.Cursor].Index].NormPath
	}

	var Paths   []PathPair
	var Entries []Entry
	getUnionSetOfDirContents(Root["left"], Root["right"], &Paths)
	getDirContentInformation(Root["left"], Root["right"], &Paths, &Entries)
	*m.Contents = Entries
	m.OffsetTried = nil // indices changed

	// what getDirContentInformation loaded with the current settings
	m.ContentLevel = 0
	if !Arg_Size && !Arg_Time {
		m.ContentLevel = 1
		if Arg_Info {
			m.ContentLevel = 2
		}
	}
	m.EmptyFoldersOK = Arg_IgnoreEmptyFolders

	m.Expanded = make(map[int]bool)
	CursorEntry := 0
	for i := 1; i < len(Entries); i++ {
		if OpenPaths[Entries[i].NormPath] {
			m.Expanded[i] = true
		}
		if CursorPath != "" && Entries[i].NormPath <= CursorPath { // sorted, so this ends at the entry or the one above
			CursorEntry = i
		}
	}

	m.pruneMarks()
	selectEntries(m.Contents)
	m.buildTree()
	m.findTargets()
	m.Rows, m.Cursor = []ivRow{{Index: CursorEntry}}, 0 // buildRows keeps the cursor on this entry
	m.buildRows()
}// >>>

func (m *ivModel) activeSide() (string, string) {// <<<
// the side of the data ("left"/"right") under the active half of the cursor line, and the screen side name
	ScreenSide := "left"
	if m.ActiveRight {
		ScreenSide = "right"
	}
	Side := ScreenSide
	if Arg_Swap {
		Side = map[string]string{"left": "right", "right": "left"}[ScreenSide]
	}
	return Side, ScreenSide
}// >>>

func plural(n int, word string) string {// <<<
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}// >>>

func entries(n int, adjective string) string {// <<<
	if n == 1 {
		return "1 " + adjective + "entry"
	}
	return fmt.Sprintf("%d %sentries", n, adjective)
}// >>>

func countFolderContents(path string) (int, int, error) {// <<<
// files and folders below path on disk, also those diffee does not show (dotfiles, -I/-E, -D)
	var Files, Folders int
	Err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == path {
			return nil
		}
		if d.IsDir() {
			Folders++
		} else {
			Files++
		}
		return nil
	})
	return Files, Folders, Err
}// >>>

func (m *ivModel) askDelete(idx int) {// <<<
// D: asks before deleting the entry on the active side, permanently like rm / rm -rf
	E := &(*m.Contents)[idx]
	Side, ScreenSide := m.activeSide()
	if E.IsMissing[Side] {
		m.Message = "nothing to delete on the " + ScreenSide
		return
	}
	// without the trailing slash: a symlink to a folder is removed as link, its target is not touched
	Path := strings.TrimSuffix(E.Path[Side], "/")
	Name := E.RealName[Side]
	OtherMissing := E.IsMissing[map[string]string{"left": "right", "right": "left"}[Side]]

	Question := fmt.Sprintf("delete '%s' on the %s? y yes   (any other key cancels)", Name, ScreenSide)
	if E.IsDir {
		Files, Folders, Err := countFolderContents(Path)
		if Err != nil {
			m.Message = fmt.Sprintf("can not read '%s': %v", Name, Err)
			return
		}
		Question = fmt.Sprintf("delete folder '%s' on the %s and everything in it (%s, %s)? y yes   (any other key cancels)",
			Name, ScreenSide, plural(Files, "file"), plural(Folders, "folder"))
	}

	m.Confirm = &ivConfirm{Question: Question, Action: func() {
		var Err error
		if E.IsDir {
			Err = os.RemoveAll(Path)
		} else {
			Err = os.Remove(Path)
		}
		if E.IsDir || OtherMissing { // the entry is gone or the tree changed: rescan
			m.rescan()
		} else {
			m.rereadEntry(idx) // the other side stays, it becomes an orphan
		}
		if Err != nil {
			m.Message = fmt.Sprintf("delete failed: %v", Err)
		} else {
			m.Message = fmt.Sprintf("deleted '%s' on the %s", Name, ScreenSide)
		}
	}}
}// >>>

func (m *ivModel) isMarked(idx int, side string) bool {// <<<
	return m.Marks[ivMark{Side: side, Path: (*m.Contents)[idx].NormPath}]
}// >>>

func (m *ivModel) toggleMark(idx int) {// <<<
// space: marks/unmarks the entry on the active side and moves down
	E := &(*m.Contents)[idx]
	Side, ScreenSide := m.activeSide()
	if E.IsMissing[Side] {
		m.Message = "nothing to mark on the " + ScreenSide
		return
	}
	Mark := ivMark{Side: Side, Path: E.NormPath}
	if m.Marks[Mark] {
		delete(m.Marks, Mark)
	} else {
		if m.Marks == nil {
			m.Marks = make(map[ivMark]bool)
		}
		m.Marks[Mark] = true
	}
	m.Cursor++
}// >>>

func (m *ivModel) pruneMarks() {// <<<
// removes marks of entries that do not exist anymore (deleted, rescanned)
	if len(m.Marks) == 0 {
		return
	}
	IndexOf := make(map[string]int)
	for i := 1; i < len(*m.Contents); i++ {
		IndexOf[(*m.Contents)[i].NormPath] = i
	}
	for Mark := range m.Marks {
		idx, Found := IndexOf[Mark.Path]
		if !Found || (*m.Contents)[idx].IsMissing[Mark.Side] {
			delete(m.Marks, Mark)
		}
	}
}// >>>

func (m *ivModel) askDeleteMarked() {// <<<
// D with marks: one question for all marked entries. Entries inside a marked folder on the same
// side are deleted with the folder. Marks hidden by filters are deleted too, the question warns first.
	IndexOf := make(map[string]int)
	for i := 1; i < len(*m.Contents); i++ {
		IndexOf[(*m.Contents)[i].NormPath] = i
	}

	type Target struct {
		Path  string
		IsDir bool
		Side  string
	}
	var Targets []Target
	var Left, Right, Hidden, Files, Folders int

	for Mark := range m.Marks {
		idx, Found := IndexOf[Mark.Path]
		if !Found {
			continue
		}
		E := &(*m.Contents)[idx]
		if E.IsMissing[Mark.Side] {
			continue
		}
		InMarkedFolder := false
		for P := parentPath(Mark.Path); P != ""; P = parentPath(P) {
			if m.Marks[ivMark{Side: Mark.Side, Path: P}] {
				InMarkedFolder = true
				break
			}
		}
		if InMarkedFolder {
			continue
		}

		Path := strings.TrimSuffix(E.Path[Mark.Side], "/") // a symlink is removed as link
		Targets = append(Targets, Target{Path: Path, IsDir: E.IsDir, Side: Mark.Side})
		if Mark.Side == "left" {
			Left++
		} else {
			Right++
		}
		if !E.Visible {
			Hidden++
		}
		if E.IsDir {
			Fi, Fo, Err := countFolderContents(Path)
			if Err != nil {
				m.Message = fmt.Sprintf("can not read '%s': %v", E.RealName[Mark.Side], Err)
				return
			}
			Files, Folders = Files+Fi, Folders+Fo
		}
	}
	if len(Targets) == 0 {
		m.Message = "nothing to delete"
		return
	}

	// left/right as shown on the screen
	ScreenLeft, ScreenRight := Left, Right
	if Arg_Swap {
		ScreenLeft, ScreenRight = Right, Left
	}
	// the warning first, so it is not cut off on narrow screens
	Question := "delete " + entries(len(Targets), "marked ")
	if Hidden > 0 {
		Question = fmt.Sprintf("WARNING: %d of them not visible with the current filters!   ", Hidden) + Question
	}
	Question += fmt.Sprintf(" (%d left, %d right", ScreenLeft, ScreenRight)
	if Files+Folders > 0 {
		Question += fmt.Sprintf(", folders with %s and %s inside", plural(Files, "file"), plural(Folders, "folder"))
	}
	Question += ")? y yes   (any other key cancels)"

	m.Confirm = &ivConfirm{Question: Question, Action: func() {
		var Failed int
		var FirstErr error
		for _, T := range Targets {
			var Err error
			if T.IsDir {
				Err = os.RemoveAll(T.Path)
			} else {
				Err = os.Remove(T.Path)
			}
			if Err != nil {
				Failed++
				if FirstErr == nil {
					FirstErr = Err
				}
			}
		}
		m.rescan() // also removes the marks of the deleted entries
		if Failed > 0 {
			m.Message = fmt.Sprintf("deleted %d, %d failed: %v", len(Targets)-Failed, Failed, FirstErr)
		} else {
			m.Message = "deleted " + entries(len(Targets), "")
		}
	}}
}// >>>

func entryPattern(E *Entry) string {// <<<
// the -I/-E pattern for exactly this entry: a folder with everything inside, a file only itself.
// Upper/lower case does not matter, except with -K, where names differing in case are separate entries.
	Pattern := "^" + regexp.QuoteMeta(E.NormPath)
	if !E.IsDir {
		Pattern += "$"
	}
	if !Arg_StrictCase {
		Pattern = "(?i)" + Pattern
	}
	return Pattern
}// >>>

func patternStrings(r RegExes) []string {// <<<
	var S []string
	for _, x := range r {
		S = append(S, x.String())
	}
	return S
}// >>>

func (m *ivModel) includeExclude(idx int, include bool) {// <<<
// I/E: adds a pattern for the entry under the cursor and scans again, I on an included entry removes it
	E := &(*m.Contents)[idx]
	Pattern := entryPattern(E)
	Side := "left"
	if E.IsMissing["left"] {
		Side = "right"
	}
	Name := strings.TrimPrefix(E.Path[Side], (*m.Contents)[0].Path[Side]) // relative path as on disk

	if include {
		for i, r := range Arg_Include {
			if r.String() == Pattern {
				Arg_Include = append(Arg_Include[:i:i], Arg_Include[i+1:]...)
				m.rescan()
				m.Message = fmt.Sprintf("'%s' not included anymore", Name)
				return
			}
		}
		Arg_Include = append(Arg_Include, regexp.MustCompile(Pattern))
		m.Message = fmt.Sprintf("included '%s'", Name)
	} else {
		Arg_Exclude = append(Arg_Exclude, regexp.MustCompile(Pattern))
		m.Message = fmt.Sprintf("excluded '%s'", Name)
	}
	Message := m.Message
	m.rescan()
	m.Message = Message
}// >>>

func (m *ivModel) undoIncludeExclude() {// <<<
// U: first back to the -I/-E of the command line, when they are active already: remove all
	Current := strings.Join(patternStrings(Arg_Include), "\n") + "\n\n" + strings.Join(patternStrings(Arg_Exclude), "\n")
	Start   := strings.Join(patternStrings(m.StartInclude), "\n") + "\n\n" + strings.Join(patternStrings(m.StartExclude), "\n")
	switch {
	case len(Arg_Include) == 0 && len(Arg_Exclude) == 0:
		m.Message = "no includes or excludes"
		return
	case Current != Start && (len(m.StartInclude) > 0 || len(m.StartExclude) > 0):
		Arg_Include = append(RegExes(nil), m.StartInclude...)
		Arg_Exclude = append(RegExes(nil), m.StartExclude...)
		m.rescan()
		m.Message = "back to the includes/excludes of the command line"
	default:
		Arg_Include, Arg_Exclude = nil, nil
		m.rescan()
		m.Message = "all includes and excludes removed"
	}
}// >>>

func dataSide(screenside string) string {// <<<
// "left"/"right" of the data for a side of the screen, they differ after swapping
	if Arg_Swap {
		return map[string]string{"left": "right", "right": "left"}[screenside]
	}
	return screenside
}// >>>

func (m *ivModel) destPath(idx int, from, to string) string {// <<<
// where the entry of side "from" goes on side "to": the existing path if there is one (it keeps its
// spelling), otherwise the destination of the parent folder plus the real name of the source
	E := &(*m.Contents)[idx]
	if !E.IsMissing[to] {
		return E.Path[to]
	}
	Parent := (*m.Contents)[0].Path[to]
	if P := m.parentIndex(idx); P != 0 {
		Parent = m.destPath(P, from, to)
	}
	return strings.TrimSuffix(Parent, "/") + "/" + E.RealName[from]
}// >>>

func (m *ivModel) parentIndex(idx int) int {// <<<
// the parent folder entry, also for entries that are not visible (m.Parent only knows visible ones)
	ParentPath := parentPath((*m.Contents)[idx].NormPath)
	for i := idx - 1; i > 0; i-- { // sorted: the parent comes before its children
		if (*m.Contents)[i].NormPath == ParentPath {
			return i
		}
	}
	return 0
}// >>>

func (m *ivModel) askCopy(cursor int, fromScreen, toScreen string) {// <<<
// < and >: copies the marked entries of the source side, without marks the entry under the cursor.
// The direction is the one of the arrow on the screen, the active side does not matter.
	From, To := dataSide(fromScreen), dataSide(toScreen)

	var Sources []int // entry indices
	Hidden := 0
	if len(m.Marks) > 0 {
		for i := 1; i < len(*m.Contents); i++ {
			E := &(*m.Contents)[i]
			if !m.Marks[ivMark{Side: From, Path: E.NormPath}] || E.IsMissing[From] {
				continue
			}
			InMarkedFolder := false
			for P := parentPath(E.NormPath); P != ""; P = parentPath(P) {
				if m.Marks[ivMark{Side: From, Path: P}] {
					InMarkedFolder = true
					break
				}
			}
			if InMarkedFolder { // copied with the folder
				continue
			}
			Sources = append(Sources, i)
			if !E.Visible {
				Hidden++
			}
		}
		if len(Sources) == 0 {
			m.Message = "nothing marked on the " + fromScreen + " (the marks are on the " + toScreen + ")"
			return
		}
	} else {
		if (*m.Contents)[cursor].IsMissing[From] {
			m.Message = "nothing to copy on the " + fromScreen
			return
		}
		Sources = []int{cursor}
	}

	type Job struct{ Src, Dst string }
	var Jobs []Job
	var Stats copyStats
	for _, idx := range Sources {
		E := &(*m.Contents)[idx]
		// without trailing slash: a link to a folder is copied as link
		J := Job{Src: strings.TrimSuffix(E.Path[From], "/"), Dst: strings.TrimSuffix(m.destPath(idx, From, To), "/")}
		if Err := countCopy(J.Src, J.Dst, &Stats); Err != nil {
			m.Message = fmt.Sprintf("can not copy '%s': %v", E.RealName[From], Err)
			return
		}
		Jobs = append(Jobs, J)
	}

	What := "'" + (*m.Contents)[Sources[0]].RealName[From] + "'"
	if len(m.Marks) > 0 {
		What = entries(len(Sources), "marked ")
	}
	Question := fmt.Sprintf("copy %s from %s to %s (%s)? y yes   (any other key cancels)", What, fromScreen, toScreen, Stats)
	if Hidden > 0 { // first, so it is not cut off on narrow screens
		Question = fmt.Sprintf("WARNING: %d of them not visible with the current filters!   ", Hidden) + Question
	}

	m.Confirm = &ivConfirm{Question: Question, Action: func() {
		var Failed int
		var FirstErr error
		for k, J := range Jobs {
			if Err := copyEntry(J.Src, J.Dst); Err != nil {
				Failed++
				if FirstErr == nil {
					FirstErr = Err
				}
				continue
			}
			delete(m.Marks, ivMark{Side: From, Path: (*m.Contents)[Sources[k]].NormPath}) // done, unmark
		}
		m.rescan()
		if Failed > 0 {
			m.Message = fmt.Sprintf("copied %d, %d failed: %v", len(Jobs)-Failed, Failed, FirstErr)
		} else {
			m.Message = fmt.Sprintf("copied %s to the %s", entries(len(Jobs), ""), toScreen)
		}
	}}
}// >>>

func rootDisplayNames(contents *[]Entry) (string, string) {// <<<
// root folder names as given on the command line, or the aliases
	Left, Right := (*contents)[0].Path["left"], (*contents)[0].Path["right"]
	if Arg_LeftAlias != "" {
		Left = Arg_LeftAlias
	}
	if Arg_RightAlias != "" {
		Right = Arg_RightAlias
	}
	return Left, Right
}// >>>

func runInteractive(contents *[]Entry) error {// <<<
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return fmt.Errorf("needs a terminal, input and output can not be redirected")
	}
	_, Err := tea.NewProgram(newIvModel(contents)).Run()
	return Err
}// >>>

// vim: fdm=marker fmr=<<<,>>>
