package library

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Progress is emitted while scanning (throttling/rendering is the caller's job).
type Progress struct {
	RootPath string
	Path     string
	File     string
	Cur      int
	Total    int
	Found    int
}

type scanJob struct {
	path string
}

// Scan walks a managed library root (<author>/<book>/<file>) for .fb2/.epub
// files and inspects new or changed ones. Entries from prev whose path+size+mtime
// match are reused without re-reading. The returned bool is false when the scan
// was cancelled before completing.
func Scan(ctx context.Context, root string, prev []Entry, coversDir string, progress func(Progress)) ([]Entry, bool) {
	rootPath := filepath.Clean(root)
	prevByPath := make(map[string]Entry, len(prev))
	for _, e := range prev {
		prevByPath[e.Path] = e
	}

	var jobs []scanJob
	if fi, err := os.Stat(rootPath); err == nil && fi.IsDir() {
		_ = filepath.WalkDir(rootPath, func(p string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			rel, relErr := filepath.Rel(rootPath, p)
			if relErr != nil {
				return nil
			}
			if d.IsDir() {
				if p != rootPath && skipDir(d.Name()) {
					return fs.SkipDir
				}
				// The managed layout is exactly root/author/book/file.
				if p != rootPath && strings.Count(filepath.Clean(rel), string(filepath.Separator)) >= 2 {
					return fs.SkipDir
				}
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			parts := strings.Split(filepath.Clean(rel), string(filepath.Separator))
			if len(parts) != 3 {
				return nil
			}
			switch strings.ToLower(filepath.Ext(p)) {
			case ".fb2", ".epub":
				jobs = append(jobs, scanJob{path: filepath.Clean(p)})
			}
			return nil
		})
	}
	if ctx.Err() != nil {
		return nil, false
	}
	sort.Slice(jobs, func(i, j int) bool {
		return strings.ToLower(jobs[i].path) < strings.ToLower(jobs[j].path)
	})
	if len(jobs) == 0 {
		return []Entry{}, true
	}

	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	if workers > len(jobs) {
		workers = len(jobs)
	}
	jobCh := make(chan scanJob)
	resCh := make(chan Entry, len(jobs))
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobCh {
				if ctx.Err() != nil {
					return
				}
				resCh <- scanOne(job, prevByPath, coversDir)
			}
		}()
	}
	go func() {
		defer close(jobCh)
		for _, job := range jobs {
			select {
			case <-ctx.Done():
				return
			case jobCh <- job:
			}
		}
	}()
	go func() {
		wg.Wait()
		close(resCh)
	}()

	out := make([]Entry, 0, len(jobs))
	for e := range resCh {
		out = append(out, e)
		if progress != nil {
			cur := len(out)
			progress(Progress{
				RootPath: rootPath,
				Path:     e.Path,
				File:     filepath.Base(e.Path),
				Cur:      cur,
				Total:    len(jobs),
				Found:    cur,
			})
		}
	}
	completed := ctx.Err() == nil && len(out) == len(jobs)
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Path) < strings.ToLower(out[j].Path)
	})
	return out, completed
}

func scanOne(job scanJob, prev map[string]Entry, coversDir string) Entry {
	fi, err := os.Stat(job.path)
	if err != nil {
		return Entry{
			ID:       EntryID(job.path),
			Path:     job.path,
			Format:   formatOf(job.path),
			Title:    strings.TrimSuffix(filepath.Base(job.path), filepath.Ext(job.path)),
			Authors:  []string{},
			Warnings: []string{},
			Err:      err.Error(),
		}
	}
	if pe, ok := prev[job.path]; ok &&
		pe.Size == fi.Size() &&
		pe.ModTimeNano == fi.ModTime().UnixNano() &&
		pe.Format == formatOf(job.path) &&
		thumbOK(pe, coversDir) {
		pe.Path = job.path
		return pe
	}
	return Inspect(job.path, coversDir)
}

func thumbOK(e Entry, coversDir string) bool {
	if !e.HasCover {
		return true
	}
	if e.ThumbKey == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(coversDir, e.ThumbKey+".jpg"))
	return err == nil
}

func skipDir(name string) bool {
	if name == "" {
		return false
	}
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") {
		return true
	}
	lower := strings.ToLower(name)
	return lower == "system volume information" || lower == "recycler"
}
