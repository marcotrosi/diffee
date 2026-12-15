# Test data

`a/` and `b/` are the left and right side, every folder in them is one feature and is compared on its own,
e.g. `diffee test/a/content test/b/content`.

| folder       | for                                                                                  |
|--------------|--------------------------------------------------------------------------------------|
| `content`    | `-c`, `-d`/`-m`, `-n` (position of the first difference, also binary files)          |
| `size`       | `-s`, `-b`/`-B`                                                                      |
| `time`       | `-t`, `-y`/`-Y`                                                                      |
| `orphans`    | `-o`/`-O`/`-l`/`-r`, orphan files and folders                                        |
| `case`       | default (case-insensitive), `-k`, `-K`                                               |
| `empty`      | `-z`/`-Z`/`-e`                                                                       |
| `dotfiles`   | `-a`/`-A`                                                                            |
| `depth`      | `-D`                                                                                 |
| `filters`    | `-I`/`-E`                                                                            |
| `names`      | spaces, quotes and `{left}` in names (diff tool command)                             |
| `symlinks`   | links to files and folders (links to folders are a known bug, see `TODO.md`)         |
| `navigation` | interactive mode: open/close, scrolling, `n`/`N`, colors, status line                |
| `fileops`    | interactive mode: copy and delete                                                    |

Git does not keep everything the tests need. The tests work on a copy of this folder and add there:

- the same modification time for all files, except `time/newer_left.txt` (left) and `time/newer_right.txt` (right),
  which are one hour newer
- the empty folders `empty/folder_empty_both/` (both sides) and `empty/folder_empty_only_left/`
- `dotfiles/.git/` (a folder, both sides) and `dotfiles/sub/.git` (a file, left only)

So the tests never change this folder, it can be used for trying things by hand. Without the additions above, the
`time`, `empty` and `dotfiles` folders show less than the tests see. A complete copy with all additions:

    go test -run TestWriteTestTree -args -to /tmp/play
    diffee /tmp/play/a/time /tmp/play/b/time

The folder given with `-to` must not exist yet.

No `.go` files in here: Go would try to compile them with `go build ./...` (only folders named `testdata` are
skipped), the filter tests use `.c`/`.h` files instead.
