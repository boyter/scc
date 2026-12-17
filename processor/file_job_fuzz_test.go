// SPDX-License-Identifier: MIT

package processor

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/boyter/gocodewalker"
)

// FuzzFileJobBatches checks delivery through the real producer and reader
// queues. The counter fuzzers start after this handoff.
func FuzzFileJobBatches(f *testing.F) {
	ProcessConstants()
	readers, producers, duplicates := FileProcessJobWorkers, FileListJobWorkers, Duplicates
	f.Cleanup(func() {
		FileProcessJobWorkers, FileListJobWorkers, Duplicates = readers, producers, duplicates
		cleanVisitedPaths()
	})
	Duplicates = false

	// Reuse the same files across inputs. The last three straddle the byte
	// threshold, and the others are small enough to fill multiple batches.
	dir := f.TempDir()
	var files [64]*gocodewalker.File
	for i := range files {
		name := fmt.Sprintf("file%d.go", i)
		path := filepath.Join(dir, name)
		data := []byte("package p\n")
		if i >= 61 {
			size := fileJobBatchBytes + i - 62
			data = append(data, bytes.Repeat([]byte{' '}, size-len(data))...)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			f.Fatal(err)
		}
		files[i] = &gocodewalker.File{Filename: name, Location: path}
	}

	f.Add(byte(1), []byte{})
	f.Add(byte(4), []byte{61, 1, 62, 2, 63, 3, 64, 0, 128})
	sequence := make([]byte, 50)
	for i := range sequence {
		sequence[i] = byte(i)
	}
	f.Add(byte(1), sequence)

	f.Fuzz(func(t *testing.T, config byte, input []byte) {
		if len(input) > 256 {
			t.Skip()
		}
		cleanVisitedPaths()
		FileListJobWorkers = 1 + int(config&3)
		FileProcessJobWorkers = 1 + int(config>>2&3)
		jobs := make(chan fileJobBatch, config>>4)
		walked := make(chan []*gocodewalker.File, len(input))
		var explicit []string
		want := make(map[string]bool)
		// The low six bits select a path. The high bits choose walked,
		// explicit, or both. Repeated paths must produce just one result.
		for _, b := range input {
			file := files[b&63]
			want[file.Location] = true
			if b&64 != 0 {
				explicit = append(explicit, file.Location)
			}
			if b&64 == 0 || b&128 != 0 {
				walked <- []*gocodewalker.File{file}
			}
		}
		close(walked)
		startFileJobProducer(walked, explicit, nil, jobs)
		out := make(chan *FileJob)
		ctx := processorContext{remap: newRemapConfig("", "")}
		ctx.fileProcessorWorker(jobs, out)
		for job := range out {
			if !want[job.Location] {
				t.Errorf("unexpected or repeated file %s", job.Filename)
			}
			delete(want, job.Location)
		}
		if len(want) != 0 {
			t.Errorf("missing %d files", len(want))
		}
	})
}
