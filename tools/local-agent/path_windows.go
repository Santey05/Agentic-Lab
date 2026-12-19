package main

import "syscall"

func isReparse(path string) (bool, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}
	attrs, err := syscall.GetFileAttributes(p)
	return attrs&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0, err
}
