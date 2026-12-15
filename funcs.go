package main

// imports <<<
import (
	"os"
	"io"
	"bytes"
	"io/fs"
	"fmt"
	"sort"
	"time"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"strconv"
	"charm.land/lipgloss/v2"
	"golang.org/x/term"
	"diffee/tree"
) // >>>

// Enums <<<
type SizeDiffState int
const (
    SameSize SizeDiffState = iota
    Bigger
    Smaller
)

type TimeDiffState int
const (
	SameTime TimeDiffState = iota
	Newer
	Older
)
// >>>

// Entry struct <<<
type Entry struct {
	// same for left and right
	NormPath   string
	Name       string
	IsDir      bool
	IsDotfile  bool
	IsDiff     bool  // content differs, only computed when needed, see needContentCompare()
	DiffOffset int64 // 1-based position of the first differing byte, 0 if unknown or not different
	IsCaseDiff bool // both sides exist and the names differ in casing only (not with --strict-case)
	IsEmpty    bool // empty on disk on both sides (a missing side counts as empty)
	                // files: size 0, folders: no entries at all, hidden ones included
	                // folders are only checked with --ignore-empty-folders
	Differs    bool // set by selectEntries(): file: orphan or different content (depends on -s/-t/-c)
	                //                          folder: orphan or anything inside differs
	IsMatch    bool // set by selectEntries(): entry matches the filters itself, used by plain output
	Visible    bool // set by selectEntries(): IsMatch or a folder with a visible child, used by tree output

	// different for left and right
	Path       map[string]string
	RealName   map[string]string // name as it is on disk, left and right can differ in casing
	Size       map[string]int64
	ModTime    map[string]time.Time

	IsMissing  map[string]bool
	IsOrphan   map[string]bool
	SizeDiff   map[string]SizeDiffState
	TimeDiff   map[string]TimeDiffState
}

func (self Entry) String() string {
	return fmt.Sprintf("%s", self.Name)
}
// >>>

// Variables <<<
var (
	NameRegEx *regexp.Regexp = regexp.MustCompile("[^/]+/?$")
	// colors, set by setColor() / setNoColor()
	StyleRoot, StyleMissing, StyleOrphan lipgloss.Style
	StyleBigger, StyleSmaller            lipgloss.Style
	StyleNewer, StyleOlder               lipgloss.Style
	StyleDiff, StyleCase                 lipgloss.Style
	ColorOn                              bool

	RightSideOffset int = 10
)
// >>>

func printError(msg string) {// <<<
	fmt.Fprintln(os.Stderr, "diffee error: " + msg)
}// >>>

func init() {// <<<
	setColor()
}// >>>

func setColor() {// <<<
	StyleRoot    = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	StyleMissing = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))
	StyleOrphan  = lipgloss.NewStyle().Foreground(lipgloss.Color("12"))
	StyleBigger  = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	StyleSmaller = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	StyleNewer   = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	StyleOlder   = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	StyleDiff    = lipgloss.NewStyle().Foreground(lipgloss.Color("13"))
	StyleCase    = lipgloss.NewStyle().Foreground(lipgloss.Color("208"))
	ColorOn      = true
}// >>>

func sizeStyle(state SizeDiffState) lipgloss.Style {// <<<
// a function instead of a map, so that it always uses the current colors (see setNoColor)
	switch state {
	case Bigger:  return StyleBigger
	case Smaller: return StyleSmaller
	}
	return lipgloss.NewStyle()
}// >>>

func timeStyle(state TimeDiffState) lipgloss.Style {// <<<
	switch state {
	case Newer: return StyleNewer
	case Older: return StyleOlder
	}
	return lipgloss.NewStyle()
}// >>>

func setNoColor() {// <<<
	StyleRoot    = lipgloss.NewStyle()
	StyleMissing = lipgloss.NewStyle()
	StyleOrphan  = lipgloss.NewStyle()
	StyleBigger  = lipgloss.NewStyle()
	StyleSmaller = lipgloss.NewStyle()
	StyleNewer   = lipgloss.NewStyle()
	StyleOlder   = lipgloss.NewStyle()
	StyleDiff    = lipgloss.NewStyle()
	StyleCase    = lipgloss.NewStyle()
	ColorOn      = false
}// >>>

func isDir(dirpath string) bool {// <<<
	return dirpath[len(dirpath)-1:] == "/"
}// >>>

func isDirectory(dirpath string) bool {// <<<
	fileInfo, err := os.Stat(dirpath)
	if err != nil {
		return false
	}
	return fileInfo.IsDir()
}// >>>

func showContentDiff() bool {// <<<
// content differences are colored (and shown with --info) with -c,
// and in interactive mode by default, unless -s or -t is the comparison mode
	return Arg_Content || (Arg_Interactive && !Arg_Size && !Arg_Time)
}// >>>

func needContentCompare() bool {// <<<
// file contents are only read if the result is used:
// in content mode (-c or no -s/-t) for -d/-m filtering, or for the -c colors and info
	if Arg_Size || Arg_Time {
		return false
	}
	return Arg_Diff || Arg_Same || Arg_Content || Arg_Interactive // interactive: needed to jump to differences
}// >>>

func compareFiles(leftpath string, rightpath string, leftsize int64, rightsize int64, needoffset bool) (bool, int64) {// <<<
// compareFiles compares two files byte by byte, block wise, and stops at the first difference.
// returns: differs, 1-based position of the first differing byte (0 if not different or unknown)
// files with different sizes are only read if the position is needed (needoffset).
// if one file is the beginning of the other, the position is the first byte after the shorter file.

	if leftsize != rightsize && !needoffset {
		return true, 0
	}
	if leftsize == 0 && rightsize == 0 {
		return false, 0
	}

	LeftFile, LErr := os.Open(leftpath)
	if LErr != nil {
		return true, 0 // can not be read, treat as different
	}
	defer LeftFile.Close()

	RightFile, RErr := os.Open(rightpath)
	if RErr != nil {
		return true, 0
	}
	defer RightFile.Close()

	const BlockSize = 64 * 1024
	LeftBuf  := make([]byte, BlockSize)
	RightBuf := make([]byte, BlockSize)
	var Pos int64 = 0 // bytes compared so far

	for {
		LN, LErr := io.ReadFull(LeftFile , LeftBuf)
		RN, RErr := io.ReadFull(RightFile, RightBuf)

		N := min(LN, RN)
		if !bytes.Equal(LeftBuf[:N], RightBuf[:N]) {
			for i := 0; i < N; i++ {
				if LeftBuf[i] != RightBuf[i] {
					return true, Pos + int64(i) + 1
				}
			}
		}
		if LN != RN { // one file ended earlier
			return true, Pos + int64(N) + 1
		}
		Pos += int64(N)

		LDone := (LErr == io.EOF || LErr == io.ErrUnexpectedEOF)
		RDone := (RErr == io.EOF || RErr == io.ErrUnexpectedEOF)
		if LDone && RDone {
			return false, 0 // both ended at the same position without difference
		}
		if (LErr != nil && !LDone) || (RErr != nil && !RDone) {
			return true, 0 // read error, treat as different
		}
	}
}// >>>

func isEmptyFolder(dirpath string) bool {// <<<
// true only if the folder has no entries at all, hidden ones included
	Dir, Err := os.Open(dirpath)
	if Err != nil {
		return false // can not be read, do not treat it as empty
	}
	defer Dir.Close()
	Names, _ := Dir.Readdirnames(1)
	return len(Names) == 0
}// >>>

func getUnionSetOfDirContents(left string, right string, ListOfPaths *[]PathPair) {// <<<

	var Root string
	var LeftSet    = make(map[string]struct{}) // real relative paths found on the left side
	var RightSet   = make(map[string]struct{}) // real relative paths found on the right side
	var SetOfPaths map[string]struct{}         // points to the set of the side currently walked

	WalkerFunc := func(fpath string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if fpath == Root { // the root itself is not part of the set
			return nil
		}

		fpath = path.Clean(strings.Replace(fpath, Root, "", 1))

		if Arg_Depth != 0 {
			if strings.Count(fpath, string(os.PathSeparator)) >= Arg_Depth {
				return filepath.SkipDir
			}
		}

		// dotfiles: skipped by default, -a adds them except .git, -A adds .git too
		// (.git can be a folder, or a file in git worktrees and submodules)
		NameChunk := NameRegEx.FindString(fpath)
		if NameChunk[:1] == "." {
			Skip := false
			if !Arg_All && !Arg_AllWithGit {
				Skip = true
			} else if NameChunk == ".git" && !Arg_AllWithGit {
				Skip = true
			}
			if Skip {
				if info.IsDir() {
					return filepath.SkipDir
				} else {
					return nil
				}
			}
		}

		if info.IsDir() {
			fpath = fpath + "/"
		}

		if len(Arg_Include) > 0 {
			MatchFound := false
			for in:=0 ; in < len(Arg_Include) ; in++ {
				Match := Arg_Include[in].FindString(fpath)
				if Match != "" {
					MatchFound = true
				}
			}
			if MatchFound == false {
				return nil
			}
		}

		if len(Arg_Exclude) > 0 {
			for ex:=0 ; ex < len(Arg_Exclude) ; ex++ {
				Match := Arg_Exclude[ex].FindString(fpath)
				if Match != "" {
					if info.IsDir() {
						return filepath.SkipDir
					} else {
						return nil
					}
				}
			}
		}

		// note: --files/--folders are output filters, they are handled in selectEntries()

		if len(Arg_Include) > 0 { // also add the parent folders of included paths
			SplitPath := strings.SplitAfter(fpath, "/")
			CombinedPath := ""
			for i:=0; i < len(SplitPath); i++ {
				CombinedPath = CombinedPath + SplitPath[i]
				SetOfPaths[CombinedPath] = struct{}{}
			}
			return nil
		}

		SetOfPaths[fpath] = struct{}{}

		return nil
	}

	Root = left
	SetOfPaths = LeftSet
	err := filepath.Walk(left, WalkerFunc)
	if err != nil {
		fmt.Println(err)
	}
	Root = right
	SetOfPaths = RightSet
	err = filepath.Walk(right, WalkerFunc)
	if err != nil {
		fmt.Println(err)
	}

	*ListOfPaths = matchPaths(LeftSet, RightSet)

}// >>>

// PathPair <<<
// PathPair connects the left and right version of one entry.
// Key   is the path used for sorting and building the tree (the left name wins).
// Left  is the real relative path on the left side, "" if it does not exist there.
// Right is the real relative path on the right side, "" if it does not exist there.
type PathPair struct {
	Key   string
	Left  string
	Right string
}
// >>>

func childrenByParent(set map[string]struct{}) map[string][]string {// <<<
// returns: real parent path -> sorted names of its children ("" is the root)
// folder names keep their trailing "/", so a file and a folder with the same name never match
	Result := make(map[string][]string)
	for p := range set {
		Parent := parentPath(p)
		Result[Parent] = append(Result[Parent], p[len(Parent):])
	}
	for _, Names := range Result {
		sort.Strings(Names)
	}
	return Result
}// >>>

func matchPaths(leftset map[string]struct{}, rightset map[string]struct{}) []PathPair {// <<<
// matchPaths pairs the entries of both sides folder by folder, using the real names.
// 1. names that are exactly the same are paired
// 2. unless --strict-case, remaining names that only differ in casing are paired
// 3. everything else is an orphan
// Index 0 of the result is always the root.

	LeftChildren  := childrenByParent(leftset)
	RightChildren := childrenByParent(rightset)
	Result        := []PathPair{ {Key: ".", Left: ".", Right: "."} }

	var merge func(leftdir string, hasleft bool, rightdir string, hasright bool, keydir string)

	merge = func(leftdir string, hasleft bool, rightdir string, hasright bool, keydir string) {
		var LeftNames, RightNames []string
		if hasleft  { LeftNames  = LeftChildren[leftdir]   }
		if hasright { RightNames = RightChildren[rightdir] }

		Partner   := make([]int, len(LeftNames)) // index into RightNames, -1 = orphan
		RightUsed := make([]bool, len(RightNames))

		// 1. exact matches
		RightIndex := make(map[string]int)
		for j, n := range RightNames {
			RightIndex[n] = j
		}
		for i, n := range LeftNames {
			Partner[i] = -1
			if j, ok := RightIndex[n]; ok {
				Partner[i]   = j
				RightUsed[j] = true
			}
		}

		// 2. case-insensitive matches among the remaining names
		if !Arg_StrictCase {
			for i, n := range LeftNames {
				if Partner[i] != -1 {
					continue
				}
				for j, m := range RightNames {
					if !RightUsed[j] && strings.EqualFold(n, m) {
						Partner[i]   = j
						RightUsed[j] = true
						break
					}
				}
			}
		}

		// 3. collect pairs and orphans, recurse into folders
		for i, n := range LeftNames {
			Pair := PathPair{Key: keydir + n, Left: leftdir + n}
			if Partner[i] != -1 {
				Pair.Right = rightdir + RightNames[Partner[i]]
			}
			Result = append(Result, Pair)
			if isDir(n) {
				merge(Pair.Left, true, Pair.Right, Pair.Right != "", Pair.Key)
			}
		}
		for j, m := range RightNames {
			if RightUsed[j] {
				continue
			}
			Pair := PathPair{Key: keydir + m, Right: rightdir + m}
			Result = append(Result, Pair)
			if isDir(m) {
				merge("", false, Pair.Right, true, Pair.Key)
			}
		}
	}

	merge("", true, "", true, "")

	sort.Slice(Result[1:], func(a, b int) bool { return Result[a+1].Key < Result[b+1].Key })

	return Result
}// >>>

func getDirContentInformation(leftroot string, rightroot string, unionset *[]PathPair, content *[]Entry) {// <<<

	*content = append(*content, Entry{ Path: map[string]string{ "left":  leftroot, "right": rightroot } } )

	for i:=1 ; i < len(*unionset) ; i++ {
		*content = append(*content, makeEntry(leftroot, rightroot, (*unionset)[i]))
	}

}// >>>

func makeEntry(leftroot string, rightroot string, Pair PathPair) Entry {// <<<
// makeEntry reads and compares one left/right pair, also used to re-read a single pair
	NormPath  := Pair.Key
	IsDotfile := false

	Name := NameRegEx.FindString(NormPath)
	if Name[:1] == "." {
		IsDotfile = true
	}

	// a side that has no real path does not exist, it is never looked up on disk
	// (on case-insensitive file systems a lookup would find a file with different casing)
	var LeftPath, RightPath   string = leftroot + NormPath, rightroot + NormPath
	var LeftName, RightName   string = Name, Name
	var LErr,     RErr        error  = os.ErrNotExist, os.ErrNotExist
	var LeftFileInfo, RightFileInfo os.FileInfo

	if Pair.Left != "" {
		LeftPath = leftroot + Pair.Left
		LeftName = NameRegEx.FindString(Pair.Left)
		LeftFileInfo, LErr = os.Stat(LeftPath)
	}
	if Pair.Right != "" {
		RightPath = rightroot + Pair.Right
		RightName = NameRegEx.FindString(Pair.Right)
		RightFileInfo, RErr = os.Stat(RightPath)
	}

	var IsDir          bool      = isDir(Name)

	var LeftSize       int64     = 0
	var LeftModTime    time.Time = time.Time{}
	var LeftIsOrphan   bool      = false
	var LeftIsMissing  bool      = false
	var LeftSizeState  SizeDiffState = SameSize
	var LeftTimeState  TimeDiffState = SameTime

	var RightSize      int64     = 0
	var RightModTime   time.Time = time.Time{}
	var RightIsOrphan  bool      = false
	var RightIsMissing bool      = false
	var RightSizeState  SizeDiffState = SameSize
	var RightTimeState  TimeDiffState = SameTime

	if LErr != nil {
		LeftIsMissing = true
	} else if IsDir != LeftFileInfo.IsDir() {
		LeftIsMissing = true
	} else {
		// println(LeftPath, NormPath, Name, LeftFileInfo.Name())
		if IsDir == false {
			LeftSize       = LeftFileInfo.Size()
			LeftModTime    = LeftFileInfo.ModTime()
		}
	}

	if RErr != nil {
		RightIsMissing = true
	} else if IsDir != RightFileInfo.IsDir() {
		RightIsMissing = true
	} else {
		// println(RightPath, NormPath, Name, RightFileInfo.Name())
		if IsDir == false {
			RightSize       = RightFileInfo.Size()
			RightModTime    = RightFileInfo.ModTime()
		}
	}

	if LeftIsMissing {
		RightIsOrphan = true
	}

	if RightIsMissing {
		LeftIsOrphan = true
	}

	// size and time can only be compared if the file exists on both sides,
	// orphans keep SameSize/SameTime, they are never bigger/smaller/newer/older
	if IsDir == false && !LeftIsMissing && !RightIsMissing {
		if LeftSize > RightSize {
			LeftSizeState  = Bigger
			RightSizeState = Smaller
		} else if LeftSize < RightSize {
			LeftSizeState  = Smaller
			RightSizeState = Bigger
		}

		if LeftModTime.After(RightModTime) {
			LeftTimeState  = Newer
			RightTimeState = Older
		} else if LeftModTime.Before(RightModTime) {
			LeftTimeState  = Older
			RightTimeState = Newer
		}
	}

	// content comparison, only for files that exist on both sides and only when the result is used
	var IsDiff     bool  = false
	var DiffOffset int64 = 0
	if IsDir == false && !LeftIsMissing && !RightIsMissing && needContentCompare() {
		IsDiff, DiffOffset = compareFiles(LeftPath, RightPath, LeftSize, RightSize, showContentDiff() && Arg_Info)
	}

	// empty on disk, a missing side counts as empty
	var IsEmpty bool
	if IsDir {
		if Arg_IgnoreEmptyFolders { // only read the folders when needed
			IsEmpty = (LeftIsMissing  || isEmptyFolder(LeftPath)) &&
			          (RightIsMissing || isEmptyFolder(RightPath))
		}
	} else {
		IsEmpty = (LeftSize == 0 && RightSize == 0) // a missing side has size 0
	}

	NewEntry := Entry {

		NormPath  : NormPath,
		Name      : Name,
		IsDir     : IsDir,
		IsDotfile : IsDotfile,
		IsDiff    : IsDiff,
		DiffOffset: DiffOffset,
		IsEmpty   : IsEmpty,
		IsCaseDiff: (!LeftIsMissing && !RightIsMissing && LeftName != RightName),

		Path     : map[string]string        { "left": LeftPath     , "right": RightPath      },
		RealName : map[string]string        { "left": LeftName     , "right": RightName      },
		Size     : map[string]int64         { "left": LeftSize     , "right": RightSize      },
		ModTime  : map[string]time.Time     { "left": LeftModTime  , "right": RightModTime   },
		IsMissing: map[string]bool          { "left": LeftIsMissing, "right": RightIsMissing },
		IsOrphan : map[string]bool          { "left": LeftIsOrphan , "right": RightIsOrphan  },
		SizeDiff : map[string]SizeDiffState { "left": LeftSizeState, "right": RightSizeState },
		TimeDiff : map[string]TimeDiffState { "left": LeftTimeState, "right": RightTimeState }}

	return NewEntry
}// >>>

func entryStyle(entry *Entry, side string) lipgloss.Style {// <<<
// the color of the name: orphan, case, or the result of the size/time/content comparison
	if (*entry).IsMissing[side] {
		return StyleMissing
	}
	if (*entry).IsOrphan[side] {
		return StyleOrphan
	}

	var Style lipgloss.Style = lipgloss.NewStyle()
	if Arg_CaseSensitive && (*entry).IsCaseDiff { // can be overruled by the comparison styles below
		Style = StyleCase
	}

	if Arg_Size && (*entry).SizeDiff[side] != SameSize {
		Style = sizeStyle((*entry).SizeDiff[side])
	} else if Arg_Time && (*entry).TimeDiff[side] != SameTime {
		Style = timeStyle((*entry).TimeDiff[side])
	} else if showContentDiff() && (*entry).IsDiff {
		Style = StyleDiff
	}
	return Style
}// >>>

func infoText(entry *Entry, side string) string {// <<<
// the text behind the name with --info, e.g. " (12 bytes)", empty if there is nothing to show
	if !Arg_Info || (*entry).IsMissing[side] || (*entry).IsOrphan[side] {
		return ""
	}

	if Arg_Size && (*entry).SizeDiff[side] != SameSize {
		return " (" + strconv.FormatInt(int64((*entry).Size[side]), 10) + " bytes)"
	}
	if Arg_Time && (*entry).TimeDiff[side] != SameTime {
		return " (" + (*entry).ModTime[side].Format(time.RFC3339) + ")"
	}
	if !Arg_Size && !Arg_Time && showContentDiff() && (*entry).IsDiff && (*entry).DiffOffset > 0 {
		return " (differs at byte " + strconv.FormatInt((*entry).DiffOffset, 10) + ")"
	}
	return ""
}// >>>

func decorateText(entry *Entry, side string) string {// <<<

	if (*entry).IsMissing[side] {
		return StyleMissing.Render(strings.Repeat("░", len((*entry).Name)))
	}
	return entryStyle(entry, side).Render((*entry).RealName[side]) + infoText(entry, side)
}// >>>

func convertSliceToTree(content *[]Entry, side string) *tree.Tree { // <<<

	// var Result = tree.NewTree(StyleRoot.Render((*content)[0].Path[side]))
	var Result = tree.NewTree((*content)[0].Path[side])
	var Stack []*tree.Node
	var LastDepth     int = 0
	var CurrentDepth  int = 0

	Stack = append(Stack, &(Result.Node))

	for i := 1; i < len(*content); i++ {
		
		E := (*content)[i]

		if !E.Visible { // decided by selectEntries(), parents of visible entries are always visible
			continue
		}

		CurrentDepth = strings.Count(E.NormPath, "/") // count slashes
		if E.IsDir {
			CurrentDepth = CurrentDepth - 1
		}

		if CurrentDepth > LastDepth { // push new child onto stack
			Stack = append(Stack, Stack[LastDepth].GetChild(-1))
			LastDepth = CurrentDepth
		} else if CurrentDepth < LastDepth { // // pop from stack as many as we go directories upwards
			Stack = Stack[:len(Stack)-(LastDepth-CurrentDepth)]
			LastDepth = CurrentDepth
		}

		Stack[LastDepth].AddChild(&E).SetText(decorateText(&E, side))
	}

	return Result
}// >>>

func entryMatches(E *Entry) bool {// <<<
// entryMatches decides if an entry should be shown because of its OWN properties.
// It does not look at children. Folders can additionally become visible
// because of their children, see selectEntries().

	// --- orphan filters ---
	if Arg_Orphans && (!E.IsOrphan["left"] && !E.IsOrphan["right"]) {
		return false
	} else if Arg_NoOrphans && (E.IsOrphan["left"] || E.IsOrphan["right"]) {
		return false
	} else if Arg_LeftOrphans && !E.IsOrphan["left"] {
		return false
	} else if Arg_RightOrphans && !E.IsOrphan["right"] {
		return false
	}

	// --- younger/bigger filters ---
	if Arg_LeftYounger && E.TimeDiff["left"] != Newer {
		return false
	} else if Arg_RightYounger && E.TimeDiff["right"] != Newer {
		return false
	}

	if Arg_LeftBigger && E.SizeDiff["left"] != Bigger {
		return false
	} else if Arg_RightBigger && E.SizeDiff["right"] != Bigger {
		return false
	}

	// --- empty on disk ---
	if E.IsEmpty && ((E.IsDir && Arg_IgnoreEmptyFolders) || (!E.IsDir && Arg_IgnoreEmptyFiles)) {
		return false
	}

	// --- diff/same filters, for files and folders ---
	if Arg_Diff && !E.Differs {
		return false
	} else if Arg_Same && E.Differs {
		return false
	}

	// --- type filters, applied last: "of all selected entries keep only files/folders" ---
	if E.IsDir {
		if Arg_Files {     // folders are only shown as parents of visible files
			return false
		}
		// note: --hide-empty-folders needs to know the children, it is handled in selectEntries()
	} else {
		if Arg_Folders {
			return false
		}
	}

	return true
}// >>>

func fileDiffers(E *Entry) bool {// <<<
// a file differs if it is an orphan or if it differs in the selected comparison mode
	if E.IsOrphan["left"] || E.IsOrphan["right"] {
		return true // an orphan is always a difference, in every comparison mode
	} else if Arg_CaseSensitive && E.IsCaseDiff {
		return true // the name differs in casing, in every comparison mode
	} else if Arg_Size {
		return E.SizeDiff["left"] != SameSize
	} else if Arg_Time {
		return E.TimeDiff["left"] != SameTime
	}
	return E.IsDiff // content, also the default
}// >>>

func parentPath(normpath string) string {// <<<
// "sub/deep/size.txt" -> "sub/deep/", "sub/deep/" -> "sub/", "sub/" -> ""
	Trimmed := strings.TrimSuffix(normpath, "/")
	Index   := strings.LastIndex(Trimmed, "/")
	if Index < 0 {
		return ""
	}
	return Trimmed[:Index+1]
}// >>>

func selectEntries(contents *[]Entry) {// <<<
// selectEntries is the ONLY place that decides what is shown.
// It sets Entry.Differs, Entry.IsMatch and Entry.Visible.
// Rule: Differs: see Entry struct, a folder differs if anything inside differs.
//       IsMatch: the entry matches the filters itself (entryMatches),
//                with --hide-empty-folders a folder without visible children never matches.
//       Visible: IsMatch, or a folder with at least one visible child.
// The tree output uses Visible (parents are needed to draw the tree),
// the plain output uses IsMatch (only the entries that were asked for).
// The list is sorted, so children always come after their parent folder.
// Walking it backwards means all children are decided before their parent.

	var HasVisibleChild = make(map[string]bool) // key: NormPath of the parent folder
	var HasDiffChild    = make(map[string]bool) // key: NormPath of the parent folder

	for i := len(*contents)-1; i >= 1; i-- {
		E := &(*contents)[i]

		// 1. does it differ? (independent of the output filters)
		if E.IsDir {
			E.Differs = E.IsOrphan["left"] || E.IsOrphan["right"] || HasDiffChild[E.NormPath] ||
			            (Arg_CaseSensitive && E.IsCaseDiff)
		} else {
			E.Differs = fileDiffers(E)
		}
		if E.Differs {
			HasDiffChild[parentPath(E.NormPath)] = true
		}

		// 2. is it shown?
		if E.IsDir && Arg_HideEmptyFolders && !HasVisibleChild[E.NormPath] {
			E.IsMatch = false // empty (after filtering) folder
		} else {
			E.IsMatch = entryMatches(E)
		}
		E.Visible = E.IsMatch || (E.IsDir && HasVisibleChild[E.NormPath])

		if E.Visible {
			HasVisibleChild[parentPath(E.NormPath)] = true
		}
	}

	(*contents)[0].IsMatch = true // root is always shown
	(*contents)[0].Visible = true
}// >>>

// func resetTreeVisibility(node *tree.Node) {<<<
// 	node.HideNode(false)
// 	for _, child := range node.GetChildren() {
// 		resetTreeVisibility(child)
// 	}
// }>>>

func shortenPath(left_path string, right_path string, max_width int) (string, string) {// <<<

	// for now it's just a super dumb version that cuts of from the front until it fits into max_width
	// I can later think a about a more sophisticated algorithm

	// Separator := string(os.PathSeparator)

	// /some/ass/long/path/a/     -> …/a/
	// /some/ass/long/path/b/     -> …/b/
                                 
	// /some/ass/long/a/path/     -> …/a/…
	// /some/ass/long/b/path/     -> …/b/…
  
	// /a/some/ass/long/path/     -> /a/…
	// /b/some/ass/long/path/     -> /b/…
                                 
	// /some/ass/long/path/       -> …/long/…
	// /some/ass/super/long/path/ -> …/super/…

	// /some/ass/long/path/       -> …/path/
	// /some/ass/long/path/ab/cd/ -> …/cd/

	// AbsLeftPath, Err  := filepath.Abs(left_path) 
	// if Err != nil {
	// 	printError(fmt.Sprintf("could not get absolute path for '%s'", left_path))
   //  }
   //
	// AbsRightPath, Err := filepath.Abs(right_path)
	// if Err != nil {
	// 	printError(fmt.Sprintf("could not get absolute path for '%s'", right_path))
   //  }
   //
	// LeftPathParts  := strings.Split(AbsLeftPath , Separator)
	// RightPathParts := strings.Split(AbsRightPath, Separator)

	// LeftLen  := len(LeftPathParts)
	// RightLen := len(RightPathParts)

	// fmt.Println(LeftPathParts)
	// fmt.Println(RightPathParts)

	// fmt.Println(max_width, LeftLen, RightLen, len(LeftPath), len(RightPath))

	LeftPath  := left_path
	RightPath := right_path

	if max_width == 0 {
		return LeftPath,RightPath
	}

	LeftLen   := len(left_path)
	RightLen  := len(right_path)

	if LeftLen > max_width {
		LeftPath = "…" + left_path[LeftLen-max_width+3:]
	}

	if RightLen > max_width {
		RightPath = "…" + right_path[RightLen-max_width+3:]
	}

	return LeftPath,RightPath
}// >>>

func printSideBySide(contents *[]Entry) {// <<<

	var LeftTree  = convertSliceToTree(contents, "left")
	var RightTree = convertSliceToTree(contents, "right")
	var Output string


	LeftRoot  := (*contents)[0].Path["left"]
	RightRoot := (*contents)[0].Path["right"]
	var   LeftRootDisplay  string = LeftRoot
	var   RightRootDisplay string = RightRoot

	if Arg_LeftAlias != "" {
		LeftRootDisplay = Arg_LeftAlias
	}
	if Arg_RightAlias != "" {
		RightRootDisplay = Arg_RightAlias
	}

	// if Arg_ShortenRoot {
		var ColumnWidth int = 0
		TermWidth, _, Err := term.GetSize(0)
		if Err == nil {
			ColumnWidth = (TermWidth-RightSideOffset)/2
		}

		// if (len(LeftRootDisplay) > ColumnWidth) || (len(RightRootDisplay) > ColumnWidth) { // only shorten if necessary
			LeftRootDisplay, RightRootDisplay = shortenPath(LeftRootDisplay, RightRootDisplay, ColumnWidth)
		// }
	// }

	// if LeftRoot != LeftRootDisplay {
	LeftTree.Node.SetText(StyleRoot.Render(LeftRootDisplay))
	// }
	// if RightRoot != RightRootDisplay {
	RightTree.Node.SetText(StyleRoot.Render(RightRootDisplay))
	// }

	if Arg_Swap {
		LeftTree, RightTree = RightTree, LeftTree
	}

	Output = lipgloss.JoinHorizontal(lipgloss.Top, strings.Join(LeftTree.RenderTree(), "\n"), strings.Join(RightTree.SetRenderOffset(RightSideOffset).RenderTree(), "\n"))
	lipgloss.Println(Output) // lipgloss v2: adapts colors to the terminal, strips them when piped or with NO_COLOR
}// >>>

func printPlain(contents *[]Entry, QuoteChar string) {// <<<
	var Left  string = "left"
	var Right string = "right"

	if Arg_Swap {
		Left, Right= Right, Left
	}

	for i:=1; i < len(*contents); i++ {
      if (*contents)[i].IsMatch { // folders shown only as parents are not printed
         fmt.Printf("%s%s%s %s%s%s\n", QuoteChar, (*contents)[i].Path[Left], QuoteChar, QuoteChar, (*contents)[i].Path[Right], QuoteChar)
      }
	}
}// >>>

// vim: fdm=marker fmr=<<<,>>>
