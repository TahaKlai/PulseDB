package main

import (
	"os"
	"syscall"
)

func lockLog(path string) (*os.File, error) {
	name, e := syscall.UTF16PtrFromString(path + ".lock")
	if e != nil {
		return nil, e
	}
	h, e := syscall.CreateFile(name, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		return nil, e
	}
	return os.NewFile(uintptr(h), path+".lock"), nil
}
