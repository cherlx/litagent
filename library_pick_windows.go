//go:build windows

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	comdlg32              = syscall.NewLazyDLL("comdlg32.dll")
	procGetOpenFileNameW  = comdlg32.NewProc("GetOpenFileNameW")
	procCommDlgExtendedEr = comdlg32.NewProc("CommDlgExtendedError")
	user32                = syscall.NewLazyDLL("user32.dll")
	procGetForegroundWin  = user32.NewProc("GetForegroundWindow")
)

type openFileName struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	Flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        unsafe.Pointer
	dwReserved        uint32
	FlagsEx           uint32
}

// pickBookFiles uses the classic Win32 open dialog because Wails v2's runtime
// dialog selects only one file. It allows selecting many FB2/EPUB files at once.
func pickBookFiles(_ context.Context) ([]string, error) {
	const (
		ofnAllowMultiSelect = 0x00000200
		ofnExplorer         = 0x00080000
		ofnFileMustExist    = 0x00001000
		ofnPathMustExist    = 0x00000800
		ofnNoChangeDir      = 0x00000008
		ofnHideReadOnly     = 0x00000004
		maxFile             = 65536
	)
	filter := make([]uint16, 0, 160)
	for _, s := range []string{
		"Книги FB2 и EPUB (*.fb2;*.epub)", "*.fb2;*.epub",
		"FB2 (*.fb2)", "*.fb2",
		"EPUB (*.epub)", "*.epub",
	} {
		filter = utf16AppendZ(filter, s)
	}
	filter = append(filter, 0)

	title := utf16Z("Добавить книги в библиотеку")
	buf := make([]uint16, maxFile)
	hwnd, _, _ := procGetForegroundWin.Call()
	ofn := openFileName{
		lStructSize:  uint32(unsafe.Sizeof(openFileName{})),
		hwndOwner:    hwnd,
		lpstrFilter:  &filter[0],
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     maxFile,
		lpstrTitle:   title,
		Flags:        ofnAllowMultiSelect | ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir | ofnHideReadOnly,
	}
	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		code, _, _ := procCommDlgExtendedEr.Call()
		if code != 0 {
			return nil, fmt.Errorf("диалог выбора файлов завершился с ошибкой 0x%x", code)
		}
		return []string{}, nil // cancelled
	}
	return parseOpenFileNames(buf), nil
}

func utf16Z(s string) *uint16 {
	u, _ := syscall.UTF16PtrFromString(s)
	return u
}

func utf16AppendZ(dst []uint16, s string) []uint16 {
	u, _ := syscall.UTF16FromString(s) // includes trailing NUL
	return append(dst, u...)
}

// parseOpenFileNames decodes the multi-select buffer: either one full path or
// a directory followed by one or more file names, all NUL-separated.
func parseOpenFileNames(buf []uint16) []string {
	var parts []string
	start := 0
	for i, c := range buf {
		if c != 0 {
			continue
		}
		if i == start {
			break
		}
		parts = append(parts, syscall.UTF16ToString(buf[start:i]))
		start = i + 1
	}
	if len(parts) == 0 {
		return []string{}
	}
	if len(parts) == 1 {
		return []string{parts[0]}
	}
	dir := parts[0]
	out := make([]string, 0, len(parts)-1)
	for _, name := range parts[1:] {
		out = append(out, filepath.Join(dir, name))
	}
	return out
}
