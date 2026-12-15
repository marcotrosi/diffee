package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Tests of scan, compare and select (what -p prints), one folder of test/ per feature.

func TestPipeline(t *testing.T) {
	Include := func(p string) func() { return func() { Arg_Include.Set(p) } }
	Exclude := func(p string) func() { return func() { Arg_Exclude.Set(p) } }
	Depth   := func(d int) func() { return func() { Arg_Depth = d } }
	On      := func(flags ...*bool) func() {
		return func() {
			for _, f := range flags {
				*f = true
			}
		}
	}

	Cases := []struct {
		Feature string
		Flags   string // only for the test name
		Set     []func()
		Want    string // the relative paths -p prints, separated by spaces
	}{
		// content: without -s/-t the content is compared when the result is used
		{"content", "-d", []func(){On(&Arg_Diff)}, "binary.bin differs_at_end.txt differs_at_start.txt left_is_prefix.txt same_size_differs.txt"},
		{"content", "-m", []func(){On(&Arg_Same)}, "same.txt"},
		{"content", "-c -d", []func(){On(&Arg_Content, &Arg_Diff)}, "binary.bin differs_at_end.txt differs_at_start.txt left_is_prefix.txt same_size_differs.txt"},
		{"content", "-s -d", []func(){On(&Arg_Size, &Arg_Diff)}, "left_is_prefix.txt"},

		// size
		{"size", "-s -d", []func(){On(&Arg_Size, &Arg_Diff)}, "bigger_left.txt bigger_right.txt"},
		{"size", "-b", []func(){On(&Arg_LeftBigger)}, "bigger_left.txt"},
		{"size", "-B", []func(){On(&Arg_RightBigger)}, "bigger_right.txt"},
		{"size", "-d", []func(){On(&Arg_Diff)}, "bigger_left.txt bigger_right.txt same_size_differs.txt"},

		// time: the times are set by addTestTreeExtras
		{"time", "-t -d", []func(){On(&Arg_Time, &Arg_Diff)}, "newer_left.txt newer_right.txt"},
		{"time", "-y", []func(){On(&Arg_LeftYounger)}, "newer_left.txt"},
		{"time", "-Y", []func(){On(&Arg_RightYounger)}, "newer_right.txt"},
		{"time", "-d", []func(){On(&Arg_Diff)}, ""}, // same content

		// orphans
		{"orphans", "-o", []func(){On(&Arg_Orphans)}, "only_left.txt only_left_folder/ only_left_folder/inside.txt only_right.txt only_right_folder/ only_right_folder/inside.txt"},
		{"orphans", "-O", []func(){On(&Arg_NoOrphans)}, "in_both.txt"},
		{"orphans", "-l", []func(){On(&Arg_LeftOrphans)}, "only_left.txt only_left_folder/ only_left_folder/inside.txt"},
		{"orphans", "-r", []func(){On(&Arg_RightOrphans)}, "only_right.txt only_right_folder/ only_right_folder/inside.txt"},
		{"orphans", "-d -f", []func(){On(&Arg_Diff, &Arg_Files)}, "only_left.txt only_left_folder/inside.txt only_right.txt only_right_folder/inside.txt"},
		{"orphans", "-d -F", []func(){On(&Arg_Diff, &Arg_Folders)}, "only_left_folder/ only_right_folder/"},

		// case: paired and ignored by default, a difference with -k, separate entries with -K
		{"case", "-d", []func(){On(&Arg_Diff)}, "notes.txt"},
		{"case", "-k -d", []func(){On(&Arg_CaseSensitive, &Arg_Diff)}, "docs/ notes.txt readme.txt"},
		{"case", "-K -d", []func(){On(&Arg_StrictCase, &Arg_Diff)}, "Docs/ Docs/inside.txt Notes.txt README.txt docs/ docs/inside.txt notes.txt readme.txt"},
		{"case", "-K -O", []func(){On(&Arg_StrictCase, &Arg_NoOrphans)}, "lower.txt"},

		// empty
		{"empty", "", nil, "empty_both.txt empty_left_full_right.txt empty_only_left.txt folder_diff/ folder_diff/diff.txt folder_empty_both/ folder_empty_only_left/ folder_only_hidden/ folder_same/ folder_same/same.txt full_both.txt"},
		{"empty", "-d", []func(){On(&Arg_Diff)}, "empty_left_full_right.txt empty_only_left.txt folder_diff/ folder_diff/diff.txt folder_empty_only_left/"},
		{"empty", "-z", []func(){On(&Arg_IgnoreEmptyFiles)}, "empty_left_full_right.txt folder_diff/ folder_diff/diff.txt folder_empty_both/ folder_empty_only_left/ folder_only_hidden/ folder_same/ folder_same/same.txt full_both.txt"},
		{"empty", "-Z", []func(){On(&Arg_IgnoreEmptyFolders)}, "empty_both.txt empty_left_full_right.txt empty_only_left.txt folder_diff/ folder_diff/diff.txt folder_only_hidden/ folder_same/ folder_same/same.txt full_both.txt"},
		{"empty", "-d -e", []func(){On(&Arg_Diff, &Arg_HideEmptyFolders)}, "empty_left_full_right.txt empty_only_left.txt folder_diff/ folder_diff/diff.txt"},
		{"empty", "-m -e", []func(){On(&Arg_Same, &Arg_HideEmptyFolders)}, "empty_both.txt folder_same/ folder_same/same.txt full_both.txt"},
		{"empty", "-a -Z", []func(){On(&Arg_All, &Arg_IgnoreEmptyFolders)}, "empty_both.txt empty_left_full_right.txt empty_only_left.txt folder_diff/ folder_diff/diff.txt folder_only_hidden/ folder_only_hidden/.hidden folder_same/ folder_same/same.txt full_both.txt"},

		// dotfiles: .git folder and file are created by addTestTreeExtras
		{"dotfiles", "", nil, "sub/ sub/file.txt visible.txt"},
		{"dotfiles", "-a", []func(){On(&Arg_All)}, ".config/ .config/settings .hidden .only_left sub/ sub/file.txt visible.txt"},
		{"dotfiles", "-A", []func(){On(&Arg_AllWithGit)}, ".config/ .config/settings .git/ .git/HEAD .hidden .only_left sub/ sub/.git sub/file.txt visible.txt"},
		{"dotfiles", "-a -d", []func(){On(&Arg_All, &Arg_Diff)}, ".config/ .config/settings .only_left"},
		{"dotfiles", "-A -d", []func(){On(&Arg_AllWithGit, &Arg_Diff)}, ".config/ .config/settings .git/ .git/HEAD .only_left sub/ sub/.git"},

		// depth: everything below the limit is not scanned at all
		{"depth", "", nil, "level1.txt one/ one/level2.txt one/two/ one/two/level3.txt one/two/three/ one/two/three/level4.txt"},
		{"depth", "-D 1", []func(){Depth(1)}, "level1.txt one/"},
		{"depth", "-D 2", []func(){Depth(2)}, "level1.txt one/ one/level2.txt one/two/"},
		{"depth", "-d -D 3", []func(){Depth(3), On(&Arg_Diff)}, "one/ one/two/ one/two/level3.txt"},

		// filters: -I/-E decide what is scanned, -I brings the parent folders
		{"filters", `-I '\.c$'`, []func(){Include(`\.c$`)}, "main.c main_test.c src/ src/util.c"},
		{"filters", `-E '\.log$'`, []func(){Exclude(`\.log$`)}, "build/ build/output.bin main.c main_test.c notes.txt src/ src/util.c src/util.h"},
		{"filters", `-I '\.[ch]$' -E test`, []func(){Include(`\.[ch]$`), Exclude(`test`)}, "main.c src/ src/util.c src/util.h"},
		{"filters", `-E '^build/'`, []func(){Exclude(`^build/`)}, "debug.log main.c main_test.c notes.txt src/ src/util.c src/util.h"},
		{"filters", `-d -I src/`, []func(){Include(`src/`), On(&Arg_Diff)}, "src/ src/util.h"},

		// names with special characters
		{"names", "-d", []func(){On(&Arg_Diff)}, "it's quoted.txt with spaces.txt {left} {right}.txt"},

		// symlinks: a link to a file compares the content of its target
		{"symlinks", "-d -f", []func(){On(&Arg_Diff, &Arg_Files)}, "link_to_folder"}, // the known bug, see TODO.md
	}

	Tree := testTree(t)
	for _, c := range Cases {
		t.Run(c.Feature+" "+c.Flags, func(t *testing.T) {
			resetArgs()
			for _, Set := range c.Set {
				Set()
			}
			Got := strings.Join(plainList(runPipeline(t, Tree, c.Feature)), " ")
			if Got != c.Want {
				t.Errorf("\ngot:  %s\nwant: %s", Got, c.Want)
			}
		})
	}
}

func TestPipelineContentOffsets(t *testing.T) {
	Arg_Content, Arg_Info = true, true
	Entries := runPipeline(t, testTree(t), "content")
	setNoColor()
	for Name, Want := range map[string]string{
		"differs_at_start.txt":  "differs_at_start.txt (differs at byte 1)",
		"same_size_differs.txt": "same_size_differs.txt (differs at byte 3)",
		"left_is_prefix.txt":    "left_is_prefix.txt (differs at byte 6)", // the first byte after the shorter file
		"differs_at_end.txt":    "differs_at_end.txt (differs at byte 11)",
		"binary.bin":            "binary.bin (differs at byte 101)",
		"same.txt":              "same.txt",
	} {
		if Got := ansi.Strip(decorateText(entryOf(t, Entries, Name), "left")); Got != Want {
			t.Errorf("got %q, want %q", Got, Want)
		}
	}
}

func TestPipelineSizeInfo(t *testing.T) {
	Arg_Size, Arg_Info = true, true
	Entries := runPipeline(t, testTree(t), "size")
	setNoColor()
	E := entryOf(t, Entries, "bigger_left.txt")
	if L, R := decorateText(E, "left"), decorateText(E, "right"); L != "bigger_left.txt (22 bytes)" || R != "bigger_left.txt (11 bytes)" {
		t.Fatalf("got %q / %q", L, R)
	}
}

func TestPipelineCaseOnlyNameDiffers(t *testing.T) {
	// with -k a name that only differs in case is a difference, but its content is still compared
	Arg_CaseSensitive = true
	Entries := runPipeline(t, testTree(t), "case")
	if E := entryOf(t, Entries, "readme.txt"); !E.IsCaseDiff || E.IsDiff || !E.Differs {
		t.Fatalf("readme.txt: case differs, content same, so it differs: %+v", E)
	}
	if E := entryOf(t, Entries, "readme.txt"); E.RealName["left"] != "readme.txt" || E.RealName["right"] != "README.txt" {
		t.Fatalf("the real names should be kept: %v", E.RealName)
	}
}
