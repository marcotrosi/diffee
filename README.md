![diffee](./assets/diffee_header.jpg)

# diffee

`diffee` is a commandline folder comparison tool that offers a variety of outputs.


## Background

I'm very much used to `Beyond Compare 4` at work, but they didn't provide a proper version for macOS and I also need
something for the commandline. In the meantime `Beyond Compare 5` was released. I wasn't able to find a commandline tool
in my package manager to diff directories in a similar fashion. Then I searched on Github and there are many repos with
names like `cmpdir`, `dircmp` or any other combination with the words `[cmp|diff]+[dir(s)|folder(s)|tree(s)]`, but none
of them provides screenshots or a good description, and from what I can tell they are not doing what I need.
Therefore I created this tool with tools like
[`Beyond Compare`](https://www.scootersoftware.com),
[`icdiff`](https://github.com/jeffkaufman/icdiff),
[`diff -y`](https://www.gnu.org/software/diffutils/) and
[`tree`](https://github.com/Old-Man-Programmer/tree) in mind, hence the name `diffee`.


## Disclaimer

This is the first and probably last time I used the _Go_ language and I have no clue if I used it properly. The reason why I used it
instead of _C_ is because I wanted to use the _charmbracelet_ libs for colored output and rendering the directory trees.
Unfortunately _lipgloss/tree_ [has/had some bugs](https://github.com/charmbracelet/lipgloss/discussions/452),
so I decided to write my own tree renderer.


## Overview

By default `diffee` does a static side-by-side comparison with a colored tree view. But it also offers a plain format
(`--plain`) which is useful to pipe the text into the next command like _xargs_.


## Demo

![demo](demo/demo.png)

https://github.com/user-attachments/assets/7fb36169-0d7e-4329-ad94-3ab7a75329d0


## Usage

    diffee [left_dir] <right_dir> [flags]

Compare `left_dir` to `right_dir`. If `left_dir` is omitted, the current working directory is used as `left_dir`.


## Options
### General

| Option         | Description                                               |
|----------------|-----------------------------------------------------------|
|`-h`/`--help`   | print help                                                |
|`-v`/`--version`| print version                                             |
|`--bash`        | generate bash-completion script in CWD named `diffee.bash`|
|`--zsh`         | generate zsh-completion script in CWD named `diffee.zsh`  |
|`--fish`        | generate fish-completion script in CWD named `diffee.fish`|

### Control Input

| Option                         | Description                                |
|--------------------------------|--------------------------------------------|
|`-a`/`--all`                    | don't ignore dotfiles, except `.git`       |
|`-A`/`--all-with-git`           | don't ignore dotfiles, including `.git`</br>`.git` can be a folder, or a file in git worktrees and submodules |
|`-D <num>`/`--depth <num>`      | limit depth, 0 is no limit and the default |
|`-I <regex>`/`--include <regex>`| include matching paths into diff</br>can be used multiple times</br>if `--include` and `--exclude` are used together then `--include` is applied first |
|`-E <regex>`/`--exclude <regex>`| exclude matching paths from diff</br>can be used multiple times</br>if `--include` and `--exclude` are used together then `--include` is applied first |

### Control Output

| Option               | Description                                      |
|----------------------|--------------------------------------------------|
|`-d`/`--diff`         | show only files and folders that differ</br>a folder differs if it is an orphan or anything inside differs</br>orphans always differ |
|`-m`/`--same`         | show only files and folders that are the same</br>a folder is the same if everything inside is the same, empty folders on both sides are the same |
|`-f`/`--files`        | show only files                                  |
|`-F`/`--folders`      | show only folders                                |
|`-e`/`--hide-empty-folders`  | hide folders that appear empty after filtering</br>they may still contain files or folders on disk |
|`-z`/`--ignore-empty-files`  | ignore files that are empty on disk</br>empty means size 0 on both sides, or size 0 on one side and not existing on the other |
|`-Z`/`--ignore-empty-folders`| ignore folders that are empty on disk</br>empty means no entries at all on both sides, or no entries on one side and not existing on the other</br>hidden files and folders count as content, also without `--all` |
|`-o`/`--orphans`      | show only orphans                                |
|`-O`/`--no-orphans`   | do not show orphans                              |
|`-l`/`--left-orphans` | show only left orphans                           |
|`-r`/`--right-orphans`| show only right orphans                          |
|`-y`/`--left-younger` | show only younger/newer files left               |
|`-Y`/`--right-younger`| show only younger/newer files right              |
|`-b`/`--left-bigger`  | show only bigger files left                      |
|`-B`/`--right-bigger` | show only bigger files right                     |
|`-i`/`--interactive`  | interactive mode, browse both trees side by side</br>`j`/`k` move, `l`/`h` open/close folders, `L`/`H` open/close recursively, `+`/`-` open/close all, `n`/`N` next/previous difference, `g`/`G` top/bottom, `ctrl+d`/`ctrl+u` half page, `enter` diff tool on a file, `r` rescan, `q` quit</br>filters and settings are toggled with the letters of their options (`<`/`>` for `-l`/`-r`, `i` for `-n`), `0` goes back to the start settings, `?` shows all keys</br>the status line shows the current settings as command line flags</br>content differences are colored by default, like with `-c`</br>all other filters and options work as well |
|`-p`/`--plain`        | print in plain text format</br>use `--single-quotes`/`-q` or `--double-quotes`/`-Q` to wrap in quotes</br>useful in combination with _xargs_ |
|`-q`/`--single-quotes`| wrap plain output in single quotes               |
|`-Q`/`--double-quotes`| wrap plain output in double quotes               |

### Control Comparison

| Option              | Description               |
|---------------------|---------------------------|
|`-s`/`--size`        | compare file size         |
|`-t`/`--time`        | compare modification time |
|`-c`/`--content`     | compare file content byte by byte</br>this is the default if neither `-s` nor `-t` is given, `-c` also highlights differing files</br>with `--info` the position of the first differing byte is shown |
|`-k`/`--case-sensitive` | names that differ in casing only are compared with each other, but count as different</br>highlighted in orange if the name is the only difference |
|`-K`/`--strict-case`    | names that differ in casing are different files, so `file.txt` and `File.txt` are two orphans</br>careful: on case-insensitive file systems (e.g. macOS default) the "missing" counterpart path may exist under a different casing |

By default names are compared case-insensitively: `file.txt` and `File.txt` are compared with each other and the
different casing is ignored. Use `-k` to count the casing as a difference, or `-K` to treat them as different files.

### Control Display

| Option                               | Description                                        |
|--------------------------------------|----------------------------------------------------|
|`-x`/`--swap`                         | swap sides                                         |
|`-n`/`--info`                         | print file diff info                               |
|`-C`/`--no-color`                     | turn colored output off</br>alternatively use the `NO_COLOR` env var |
|`-L <string>`/`--left-alias <string>` | display the given string as left root folder name  |
|`-R <string>`/`--right-alias <string>`| display the given string as right root folder name |


## Diff Tool

In interactive mode `enter` on a file opens the file pair in a diff tool. The command is taken from the
`DIFFEE_DIFFCMD` environment variable, without it `vimdiff {left} {right}` is used if `vimdiff` is installed.

`{left}` and `{right}` are replaced by the paths of the files as shown on the screen (`x` swaps them). `diffee` quotes
the paths, do not put quotes around the placeholders. For a file that exists on one side only, the missing side gets
the path where the file would be, so it can be created in the diff tool, e.g. by copying text over and saving in vim.
After the diff tool has finished, `diffee` reads the file pair again.

The command runs in `sh`, so tools that only print their output need a pager to keep it on the screen:

```sh
export DIFFEE_DIFFCMD="vimdiff {left} {right}"
export DIFFEE_DIFFCMD="nvim -d {left} {right}"
export DIFFEE_DIFFCMD="icdiff {left} {right} | less -R"
export DIFFEE_DIFFCMD="diff -u {left} {right} | less"
```

Tools that only print usually fail on a missing file, that is expected.

## Building `diffee`

    go build


## ToDo

### Improvements
- how to handle big depths that don't fit on screen?
- performance for big projects, measure first, then improve
    - measure on a big project, to see if the scan, the content comparison or the output is the slow part:
      `time diffee A B` (scan only), `time diffee -s -d A B` (+ size/time), `time diffee -d A B` (+ content)
    - cheap wins without threads:
        - use `filepath.WalkDir` instead of `filepath.Walk` (does not read the file info of every entry while walking)
        - do not `os.Stat` every path a second time after the scan, reuse the scan info or only stat when a flag needs it
    - parallel work:
        - scan left and right side at the same time (simple first step)
        - compare several file pairs at the same time (helps most on SSDs and network drives, only runs with `-d/-m/-c`)
    - check if rendering a huge tree (lipgloss) is slow too
    - not the same as interactive mode: interactive mode needs work in the background to stay responsive (progress,
      partial results), not necessarily parallel work; a fast core (scan → compare → select) that can run in the
      background and redo a part of the tree helps both
- windows support: big projects are on windows, the scan uses `/` based path functions (`path` instead of
  `path/filepath`), needs a test run on windows (`GOOS=windows go build`)

### Features
- config file and/or env vars for default flags and colors - only if user feedback demands it
- `--respect-gitignore` (see fd / rg options), git only
- interactive mode: color collapsed folders purple if they are different (a folder is different if anything inside differs), currently only files and orphan folders are colored
- create diff report (html, pdf)
- read a side from a path list file instead of scanning the disk
    - use cases: the folder is not available locally (someone sends the list), testing unix/windows/mixed paths without a windows machine
    - idea: detect it by type, a folder argument is scanned, a file argument is read as list, no new flags needed
      (`diffee list.txt ~/folder`), later `-` for stdin; alternative: explicit flags, free letter pairs are `-g/-G`, `-j/-J`, `-u/-U`, `-w/-W`
    - the list only replaces the scan, matching/filtering/output stay the same
    - format: one relative path per line, folders end with `/`, order does not matter (diffee sorts)
        - plain `fd | sort` or `find` output does not fit: folders are not reliably marked with `/`, `fd` skips hidden and
          gitignored files by default (fake orphans), `find` adds `./`
        - better: let diffee write the list (export option), so the format is always right
    - paths only means structural comparison only (orphans, `-f/-F`, `-k/-K`, `-I/-E/-D/-a/-A`, `-e`); flags that need data
      (`-c`, content part of `-d/-m`, `-s/-t`, `-y/-Y/-b/-B`, `-n`, `-z/-Z`) must fail with a clear error, not treat everything as same
    - step 2: optional columns for size and modification time so `-s/-t` work; content would need a checksum column
    - when reading: convert `\` to `/`, strip `\r` (CRLF), require relative paths or strip the common prefix of absolute ones
      (`C:/...`, `C:\...`), expect UTF-8 (PowerShell may write UTF-16)
    - note: tests matching and display with windows style paths, but not the real scan on windows; the scan currently uses
      `/` based path functions, real windows support needs a test run on windows (`GOOS=windows go build`)
- interactive mode `--interactive/-i`, to bring it much closer to `Beyond Compare`
    - done: both trees side by side with one cursor, scrolling, open/close folders, vim-style keys
    - done: `n`/`N` jump to next/previous difference and open the folders on the way, wraps around like a vim search
      (vim uses `n`/`N` to repeat a search, so a later `/` search needs other keys)
    - done: toggle filters and settings by key, status line with the current settings as flags, `L`/`H` and `+`/`-`
      to open/close recursively/all, `?` help, `0` back to the start settings
      (key mappings are a first draft, to be adjusted after using them)
    - done: `enter` on a file opens the diff tool, `r` rescans both folders
    - later: a config file for the diff tool, `enter` on folders ("compare to"/"set as root")
    - file actions with upper case keys against accidental presses, with confirmation, then rescan the affected part:
      `C` copy, `D` delete, `P` paste, `<`/`>` copy to left/right
      (key conflicts: `C` colors on/off and `<`/`>` left/right orphans need new keys then)
    - compare to, set as root, exclude
    - show `--info` in the cursor line
    - content comparison runs before the screen opens, big projects need it in the background with progress

