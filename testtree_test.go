package main

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The tests work on test/a and test/b, one folder per feature (content, size, time, orphans, ...).
// Every test gets its own copy in a temporary folder, so the tests never change test/ and test/ can be
// used for trying things by hand. Git does not keep everything the tests need, addTestTreeExtras adds it
// to the copy:
//   - modification times: all files get the same fixed time, except the ones in time/
//   - empty folders: empty/folder_empty_both/ and empty/folder_empty_only_left/
//   - .git: dotfiles/.git/ (folder, both sides) and dotfiles/sub/.git (file, left only)
//
// A complete copy for trying things by hand, with all of the above:
//   go test -run TestWriteTestTree -args -to /tmp/play
// then: diffee /tmp/play/a/content /tmp/play/b/content

var flagTo = flag.String("to", "", "TestWriteTestTree: folder to write the complete test tree to")

var testTreeTime = time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC) // the time of all files, except time/

func addTestTreeExtras(root string) error {
	for _, Dir := range []string{
		"a/empty/folder_empty_both", "b/empty/folder_empty_both", "a/empty/folder_empty_only_left",
		"a/dotfiles/.git", "b/dotfiles/.git",
	} {
		if Err := os.MkdirAll(filepath.Join(root, Dir), 0o755); Err != nil {
			return Err
		}
	}
	for Path, Content := range map[string]string{
		"a/dotfiles/.git/HEAD": "ref: refs/heads/main\n",
		"b/dotfiles/.git/HEAD": "ref: refs/heads/dev\n",
		"a/dotfiles/sub/.git":  "gitdir: ../.git\n", // a .git file, like in a git worktree
	} {
		if Err := os.WriteFile(filepath.Join(root, Path), []byte(Content), 0o644); Err != nil {
			return Err
		}
	}

	// all files the same time, links are skipped (their own time can not be set with the standard library)
	Err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.Type()&os.ModeSymlink != 0 {
			return err
		}
		return os.Chtimes(p, testTreeTime, testTreeTime)
	})
	if Err != nil {
		return Err
	}
	Newer := testTreeTime.Add(time.Hour)
	for _, Path := range []string{"a/time/newer_left.txt", "b/time/newer_right.txt"} {
		if Err := os.Chtimes(filepath.Join(root, Path), Newer, Newer); Err != nil {
			return Err
		}
	}
	return nil
}

// testTree returns a fresh copy of test/ with the extras, ending with "/"
func testTree(t *testing.T) string {
	t.Helper()
	Root := filepath.Join(t.TempDir(), "test")
	if Err := copyEntry("test", Root); Err != nil {
		t.Fatal(Err)
	}
	if Err := addTestTreeExtras(Root); Err != nil {
		t.Fatal(Err)
	}
	return Root + "/"
}

func TestWriteTestTree(t *testing.T) {
	if *flagTo == "" {
		t.Skip("only on request: go test -run TestWriteTestTree -args -to <folder>")
	}
	if _, Err := os.Lstat(*flagTo); Err == nil {
		t.Fatalf("%s exists already, delete it first", *flagTo)
	}
	if Err := copyEntry("test", *flagTo); Err != nil {
		t.Fatal(Err)
	}
	if Err := addTestTreeExtras(*flagTo); Err != nil {
		t.Fatal(Err)
	}
	t.Logf("written to %s", *flagTo)
}

// resetArgs turns all options off, like a command line without options
func resetArgs() {
	Arg_Plain, Arg_Interactive, Arg_SingleQuotes, Arg_DoubleQuotes = false, false, false, false
	Arg_All, Arg_AllWithGit, Arg_CaseSensitive, Arg_StrictCase = false, false, false, false
	Arg_Size, Arg_Time, Arg_Content, Arg_Info, Arg_Swap = false, false, false, false, false
	Arg_Depth = 0
	Arg_Orphans, Arg_NoOrphans, Arg_LeftOrphans, Arg_RightOrphans = false, false, false, false
	Arg_LeftYounger, Arg_RightYounger, Arg_LeftBigger, Arg_RightBigger = false, false, false, false
	Arg_Files, Arg_Folders, Arg_Diff, Arg_Same = false, false, false, false
	Arg_HideEmptyFolders, Arg_IgnoreEmptyFiles, Arg_IgnoreEmptyFolders = false, false, false
	Arg_Include, Arg_Exclude = nil, nil
	Arg_LeftAlias, Arg_RightAlias = "", ""
	setColor()
}

// runPipeline runs scan, compare and select like main() on <tree>/a/<feature>/ and <tree>/b/<feature>/,
// with the options set before. All options are turned off again after the test.
func runPipeline(t *testing.T, tree, feature string) *[]Entry {
	t.Helper()
	t.Cleanup(resetArgs)
	Left, Right := tree+"a/"+feature+"/", tree+"b/"+feature+"/"
	var Paths   []PathPair
	var Entries []Entry
	getUnionSetOfDirContents(Left, Right, &Paths)
	getDirContentInformation(Left, Right, &Paths, &Entries)
	selectEntries(&Entries)
	return &Entries
}

// plainList is what -p prints, as relative paths
func plainList(entries *[]Entry) []string {
	var List []string
	for _, E := range (*entries)[1:] {
		if E.IsMatch {
			List = append(List, E.NormPath)
		}
	}
	return List
}

// treeList is what the tree output shows, as relative paths (also parent folders of matches)
func treeList(entries *[]Entry) []string {
	var List []string
	for _, E := range (*entries)[1:] {
		if E.Visible {
			List = append(List, E.NormPath)
		}
	}
	return List
}

func entryOf(t *testing.T, entries *[]Entry, normpath string) *Entry {
	t.Helper()
	for i := range *entries {
		if (*entries)[i].NormPath == normpath {
			return &(*entries)[i]
		}
	}
	t.Fatalf("no entry %q", normpath)
	return nil
}
