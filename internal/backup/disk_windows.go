package backup

import "golang.org/x/sys/windows"

func freeSpace(dir string) (uint64, bool) {
	p, e := windows.UTF16PtrFromString(dir)
	if e != nil {
		return 0, false
	}
	var free uint64
	e = windows.GetDiskFreeSpaceEx(p, &free, nil, nil)
	return free, e == nil
}
