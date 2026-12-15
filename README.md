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

![demo](assets/demo.png)

https://github.com/user-attachments/assets/f7313ecb-c971-4922-adb1-b7ebeef8f8ed

https://github.com/user-attachments/assets/0b106682-c0a7-4985-b1af-d9661b45875e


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
|`-i`/`--interactive`  | interactive mode, browse both trees side by side</br>`j`/`k` move, `l`/`h` open/close folders, `L`/`H` open/close recursively, `+`/`-` open/close all, `n`/`N` next/previous difference, `g`/`G` top/bottom, `{`/`}` half page up/down, `enter` diff tool on a file, `r` rescan, `tab` switch the active side, `space` mark/unmark on the active side, `backspace` remove all marks, `<`/`>` copy to the left/right (the marked entries of the source side or the entry under the cursor, folders are merged, keeps permissions and modification times), `D` delete the marked entries or the entry on the active side (both ask first and warn about marks hidden by filters), `q` quit</br>filters and settings are toggled with the letters of their options (`a`/`A` dotfiles, rescans, `[`/`]` for `-l`/`-r`, `i` for `-n`), `0` goes back to the start settings,</br>`I`/`E` include/exclude the entry under the cursor on both sides (shown as `-I`/`-E` patterns in the status line, `I` again removes the include), `U` goes back to the `-I`/`-E` of the command line, pressed again it removes all, `?` shows all keys</br>the status lines show the current settings as command line flags, and size, time and first difference of the file under the cursor (number of differences inside for folders)</br>content differences are colored by default, like with `-c`</br>all other filters and options work as well |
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

## Testing `diffee`

    go test ./...

The test data is in `test/`, see [test/README.md](test/README.md).
