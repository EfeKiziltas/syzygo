//go:build !linux && !darwin

package storage

import "syscall"

const folderFlags = syscall.O_DIRECTORY

func renameExclusive(dir int, from, to string) error {
	return syscall.ENOSYS
}
