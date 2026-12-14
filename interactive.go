package main

// imports <<<
import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
) // >>>

// The interactive mode shows both trees side by side with one shared cursor line.
// It works on the same []Entry as the static output: scanning, comparing and
// selecting (selectEntries) happen before, the interactive mode only decides
// which folders are open and what part of the tree fits on the screen.

// types <<<
type ivRow struct {
	Index  int    // index into the contents slice
	Prefix string // tree drawing characters in front of the name, e.g. "│   ├── "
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
	LeftSide  string // "left" or "right", swapped with --swap
	RightSide string
}
// >>>

// layout <<<
const (
	ivHeaderLines = 1 // root folder names
	ivFooterLines = 1 // status line
	ivDivider     = " │ "
)

var (
	StyleCursor = lipgloss.NewStyle().Reverse(true)
	StyleStatus = lipgloss.NewStyle().Reverse(true)
)
// >>>

func newIvModel(contents *[]Entry) *ivModel {// <<<
	m := &ivModel{
		Contents:  contents,
		Children:  make(map[int][]int),
		Parent:    make(map[int]int),
		Expanded:  make(map[int]bool), // all folders closed at the start
		LeftSide:  "left",
		RightSide: "right",
	}

	if Arg_Swap {
		m.LeftSide, m.RightSide = m.RightSide, m.LeftSide
	}

	// the contents are sorted, so a parent folder is always found before its children
	IndexOf := map[string]int{"": 0}
	for i := 1; i < len(*contents); i++ {
		E := &(*contents)[i]
		IndexOf[E.NormPath] = i
		if !E.Visible {
			continue
		}
		P := IndexOf[parentPath(E.NormPath)]
		m.Parent[i] = P
		m.Children[P] = append(m.Children[P], i)
	}

	m.buildRows()
	return m
}// >>>

func (m *ivModel) buildRows() {// <<<
// buildRows flattens the tree into lines, only descending into open folders.
// The cursor stays on the same entry if it is still visible.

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
		if row.Index == CursorEntry {
			m.Cursor = r
			break
		}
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
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.Width, m.Height = msg.Width, msg.Height
		m.clampCursor()

	case tea.KeyPressMsg:
		if len(m.Rows) == 0 {
			if msg.String() == "q" || msg.String() == "ctrl+c" {
				return m, tea.Quit
			}
			return m, nil
		}

		Half := max(m.treeHeight()/2, 1)
		Current := m.Rows[m.Cursor].Index

		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "j", "down":
			m.Cursor++
		case "k", "up":
			m.Cursor--
		case "g", "home":
			m.Cursor = 0
		case "G", "end":
			m.Cursor = len(m.Rows) - 1
		case "ctrl+d":
			m.Cursor += Half
		case "ctrl+u":
			m.Cursor -= Half
		case "ctrl+f", "pgdown":
			m.Cursor += m.treeHeight()
		case "ctrl+b", "pgup":
			m.Cursor -= m.treeHeight()
		case "l", "right", "enter": // open a folder, or go to the first child of an open folder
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
				for r, row := range m.Rows {
					if row.Index == P {
						m.Cursor = r
						break
					}
				}
			}
		}
		m.clampCursor()
	}

	return m, nil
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

func (m *ivModel) renderCell(row ivRow, side string, selected bool, W int) string {// <<<
	E := &(*m.Contents)[row.Index]
	Marker := m.folderMarker(row.Index)

	if selected { // plain text, so the reverse highlighting is not interrupted by color codes
		Name := E.RealName[side]
		if E.IsMissing[side] {
			Name = strings.Repeat("░", len(E.Name))
		}
		return StyleCursor.Render(fitWidth(row.Prefix+Marker+Name, W))
	}
	return fitWidth(row.Prefix+Marker+decorateText(E, side), W)
}// >>>

func (m *ivModel) View() tea.View {// <<<
	if m.Width == 0 { // size not known yet
		return tea.NewView("")
	}

	LW, RW := m.columnWidths()
	var Lines []string

	// header: root folder names
	LeftTitle, RightTitle := rootDisplayNames(m.Contents)
	if Arg_Swap {
		LeftTitle, RightTitle = RightTitle, LeftTitle
	}
	LeftTitle, _  = shortenPath(LeftTitle, "", LW)
	_, RightTitle = shortenPath("", RightTitle, RW)
	Lines = append(Lines, fitWidth(StyleRoot.Render(LeftTitle), LW)+ivDivider+fitWidth(StyleRoot.Render(RightTitle), RW))

	// tree
	H := m.treeHeight()
	for r := m.Offset; r < m.Offset+H; r++ {
		if r >= len(m.Rows) {
			Lines = append(Lines, fitWidth("", LW)+ivDivider+fitWidth("", RW))
			continue
		}
		Selected := (r == m.Cursor)
		Lines = append(Lines, m.renderCell(m.Rows[r], m.LeftSide, Selected, LW)+ivDivider+m.renderCell(m.Rows[r], m.RightSide, Selected, RW))
	}

	// status line
	Position := "0/0"
	if len(m.Rows) > 0 {
		Position = fmt.Sprintf("%d/%d", m.Cursor+1, len(m.Rows))
	}
	Status := fmt.Sprintf(" %s   j/k move   l/h open/close   g/G top/bottom   ctrl+d/u half page   q quit", Position)
	Lines = append(Lines, StyleStatus.Render(fitWidth(Status, m.Width)))

	View := tea.NewView(strings.Join(Lines, "\n"))
	View.AltScreen = true // own screen, the terminal content is restored on exit
	return View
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
