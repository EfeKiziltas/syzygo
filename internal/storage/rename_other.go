//go:build !linux && !darwin

package storage

import "syscall"

func renameExclusive(from, to string) error {
	return syscall.ENOSYS
}
