package epub

import (
	"archive/zip"
	"fmt"
	"io"
	"path"
	"strings"
)

// Size budgets for untrusted EPUB files. Variables (not constants) so tests can
// exercise the limits with tiny archives.
var (
	maxEPUBInputBytes int64 = 256 << 20 // compressed file
	maxEPUBEntryBytes int64 = 64 << 20  // one decompressed entry
	maxEPUBTotalBytes int64 = 256 << 20 // all entries read by the parser
)

// epubZip reads archive entries under per-entry and total size budgets.
type epubZip struct {
	zr   *zip.Reader
	used int64
}

func newEpubZip(zr *zip.Reader) *epubZip {
	return &epubZip{zr: zr}
}

func (z *epubZip) readFile(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > uint64(maxEPUBEntryBytes) {
		return nil, fmt.Errorf("epub: запись %q слишком велика", f.Name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	limit := maxEPUBEntryBytes
	if rem := maxEPUBTotalBytes - z.used; rem < limit {
		limit = rem
	}
	if limit < 0 {
		limit = 0
	}
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		if int64(len(data)) > maxEPUBEntryBytes {
			return nil, fmt.Errorf("epub: запись %q слишком велика", f.Name)
		}
		return nil, fmt.Errorf("epub: распакованный объём книги превышает лимит")
	}
	z.used += int64(len(data))
	return data, nil
}

// readEntry returns an archive entry by its cleaned name. found is false when
// the archive has no such entry; err is set when reading it fails or exceeds a
// size limit.
func (z *epubZip) readEntry(name string) (data []byte, found bool, err error) {
	name = path.Clean(strings.TrimPrefix(name, "/"))
	for _, f := range z.zr.File {
		if path.Clean(strings.TrimPrefix(f.Name, "/")) != name {
			continue
		}
		data, err := z.readFile(f)
		if err != nil {
			return nil, true, err
		}
		return data, true, nil
	}
	return nil, false, nil
}
