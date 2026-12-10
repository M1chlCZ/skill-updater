package main

import "golang.org/x/sys/unix"

func publishInstall(staged, destination string) error {
	return unix.RenamexNp(staged, destination, unix.RENAME_EXCL)
}
