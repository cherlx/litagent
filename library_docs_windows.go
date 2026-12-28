//go:build windows

package main

import "golang.org/x/sys/windows"

// platformDocumentsDir returns the real Documents folder (including OneDrive
// redirection) via the Windows Known Folder API.
func platformDocumentsDir() string {
	p, err := windows.KnownFolderPath(windows.FOLDERID_Documents, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return ""
	}
	return p
}
