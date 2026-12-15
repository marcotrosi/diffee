package main

// imports <<<
import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
) // >>>

// File operations of the interactive mode: copy files and folders between the two sides.
// Folders are merged like cp -R: files are copied, existing files are overwritten, files that
// only exist at the destination stay. Permissions and modification times are kept (like cp -p),
// symlinks are copied as links.

// copyStats <<<
type copyStats struct {
	Files       int // files and links to copy
	Folders     int // folders to create or merge, including the copied folder itself
	Overwritten int // files that exist at the destination
}

func (s copyStats) String() string {
	Text := plural(s.Files, "file")
	if s.Folders > 0 {
		Text += ", " + plural(s.Folders, "folder")
	}
	if s.Overwritten > 0 {
		Text += fmt.Sprintf(", %d overwritten", s.Overwritten)
	}
	return Text
}
// >>>

func exists(path string) bool {// <<<
	_, Err := os.Lstat(path)
	return Err == nil
}// >>>

func checkNotInside(src, dst string) error {// <<<
// a folder can not be copied into itself, e.g. when one root folder is inside the other
	AbsSrc, Err1 := filepath.Abs(src)
	AbsDst, Err2 := filepath.Abs(dst)
	if Err1 != nil || Err2 != nil {
		return nil
	}
	if AbsDst == AbsSrc || strings.HasPrefix(AbsDst, AbsSrc+string(filepath.Separator)) {
		return fmt.Errorf("can not copy '%s' into itself", src)
	}
	return nil
}// >>>

func countCopy(src, dst string, stats *copyStats) error {// <<<
// adds what copying src to dst means to stats, src and dst without trailing slash
	Info, Err := os.Lstat(src)
	if Err != nil {
		return Err
	}
	if !Info.IsDir() {
		stats.Files++
		if exists(dst) {
			stats.Overwritten++
		}
		return nil
	}
	if Err := checkNotInside(src, dst); Err != nil {
		return Err
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			stats.Folders++
			return nil
		}
		stats.Files++
		Rel, _ := filepath.Rel(src, p)
		if exists(filepath.Join(dst, Rel)) {
			stats.Overwritten++
		}
		return nil
	})
}// >>>

func copyFile(src, dst string, info fs.FileInfo) error {// <<<
// copies one file or link, keeps permissions and modification time
	if info.Mode()&fs.ModeSymlink != 0 {
		Target, Err := os.Readlink(src)
		if Err != nil {
			return Err
		}
		if exists(dst) {
			if Err := os.Remove(dst); Err != nil {
				return Err
			}
		}
		return os.Symlink(Target, dst)
	}

	In, Err := os.Open(src)
	if Err != nil {
		return Err
	}
	defer In.Close()

	Out, Err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode().Perm())
	if Err != nil {
		return Err
	}
	if _, Err := io.Copy(Out, In); Err != nil {
		Out.Close()
		return Err
	}
	if Err := Out.Close(); Err != nil {
		return Err
	}
	if Err := os.Chmod(dst, info.Mode().Perm()); Err != nil { // an existing file keeps its mode with O_CREATE
		return Err
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}// >>>

func copyEntry(src, dst string) error {// <<<
// copies a file, link or folder (merged), missing parent folders of dst are created.
// src and dst without trailing slash, so a link to a folder is copied as link.
	Info, Err := os.Lstat(src)
	if Err != nil {
		return Err
	}
	if Err := os.MkdirAll(filepath.Dir(dst), 0o755); Err != nil {
		return Err
	}
	if !Info.IsDir() {
		return copyFile(src, dst, Info)
	}
	if Err := checkNotInside(src, dst); Err != nil {
		return Err
	}

	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		Rel, _ := filepath.Rel(src, p)
		Target := filepath.Join(dst, Rel)
		Info, Err := d.Info()
		if Err != nil {
			return Err
		}
		if d.IsDir() {
			return os.MkdirAll(Target, Info.Mode().Perm()|0o700) // the owner must be able to write into it
		}
		return copyFile(p, Target, Info)
	})
}// >>>

// vim: fdm=marker fmr=<<<,>>>
