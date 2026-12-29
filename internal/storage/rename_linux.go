package storage

import "golang.org/x/sys/unix"

// A folder can allow creating files without listing its contents.
const folderFlags = unix.O_DIRECTORY | unix.O_PATH

func renameExclusive(dir int, from, to string) error {
	return unix.Renameat2(dir, from, dir, to, unix.RENAME_NOREPLACE)
}
