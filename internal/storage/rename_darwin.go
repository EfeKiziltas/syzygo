package storage

import "golang.org/x/sys/unix"

const folderFlags = unix.O_DIRECTORY

func renameExclusive(dir int, from, to string) error {
	return unix.RenameatxNp(dir, from, dir, to, unix.RENAME_EXCL)
}
