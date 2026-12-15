# ToDo

## Overview

1. regex command line (`:e`/`:i`)
2. improve the status line
3. mark all differences/visible entries by key
4. mirror a folder (copy plus delete extra files)
5. `P` paste
6. warnings on/off (`w`)
7. read-only flag
8. configurable remove tool, `rm` by default (alternatives already cover the trash)
9. rescan only the affected folder after copy/delete
10. content comparison in the background with progress
11. enter on folders (compare to, set as root)
12. config file for the diff tool
13. fix symlinks to folders (bug)
14. performance (measure, `WalkDir`, parallel scan/compare)
15. windows support
16. read a side from a path list file
17. `--respect-gitignore`
18. diff report (html, pdf)
19. config file/env vars for default flags and colors
20. big depths that don't fit on screen
21. update the demo (png/mp4), needed before the next release

## Improvements
- bug: symlinks to folders are scanned as files, then seen as folders when compared, so they show as missing on both
  sides (`░░░░` left and right) and `-p` prints them as a pair; decide: follow them (like `cp -L`), or show them as
  links without following (like `rsync -l`); symlinks to files work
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

## Features
- config file and/or env vars for default flags and colors - only if user feedback demands it
- `--respect-gitignore` (see fd / rg options), git only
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
    - done: `<`/`>` copy to the left/right as on the screen, independent of the active side: the marks of the source side
      or the entry under the cursor, asks first, folders are merged like `cp -R` (extra files at the destination stay),
      missing folders are created, existing destinations keep their name, permissions and times are kept, links as links
    - later: mirror a folder (also delete files that only exist at the destination), `P` paste
    - done: `a`/`A` toggle dotfiles / dotfiles with `.git` (rescans)
    - done: `I`/`E` include/exclude the entry under the cursor (pattern for exactly that path, case-insensitive except
      with `-K`), `U` back to the `-I`/`-E` of the command line, again: remove all; `0` does not touch them
    - later: regex command line in the status line, `:e <regex>` / `:i <regex>` with a live count of matching entries,
      Enter applies, Esc cancels; also for removing single patterns and listing them
      (also the only way to add a second include in the session: after `I` everything else is gone from the screen)
    - `C` is still colors on/off (the C copy idea is replaced by `<`/`>`)
    - done: `space` marks/unmarks the entry on the active side and moves down, `backspace` removes all marks,
      `D` deletes all marks (also those hidden by filters, the question warns first), marks survive swap/filters/rescan
    - later: a key to mark all differences/visible entries on the active side, a read-only flag, delete to trash
    - rescan only the affected folder after delete (now the whole tree)
    - compare to, set as root, exclude
    - done: `--info` in the cursor line, details of the entry under the cursor in the status line
    - done: `tab` switches the active side of the cursor line (never changes by itself), `D` deletes the entry on the
      active side after asking (`y` confirms, any other key cancels), folders with everything in them, counted on disk
    - done: folders with differences inside are purple (the "differs" color), open or closed, under the current filters
    - improve the status line, the details line is visually confusing at the moment
    - content comparison runs before the screen opens, big projects need it in the background with progress
