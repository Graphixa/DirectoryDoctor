//go:build windows

package scanner

import (
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

const (
	attrHidden             = 0x2
	attrReparse            = 0x400
	attrRecallOnOpen       = 0x40000
	attrUnpinned           = 0x100000
	attrRecallOnDataAccess = 0x400000
)

func platformFileID(path string) string {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return ""
	}
	return fmt.Sprintf("f:%x-%x-%x", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow)
}

func platformAttrs(_ string, info os.FileInfo) []string {
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return nil
	}
	var out []string
	a := d.FileAttributes
	if a&attrHidden != 0 {
		out = append(out, "hidden")
	}
	if a&attrReparse != 0 {
		out = append(out, "reparse")
	}
	if a&(attrRecallOnDataAccess|attrRecallOnOpen|attrUnpinned|windows.FILE_ATTRIBUTE_OFFLINE) != 0 {
		out = append(out, "cloud")
	}
	return out
}

func platformIsReparse(info os.FileInfo) bool {
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&attrReparse != 0
}
