package ios

import (
	"archive/zip"
	"io"
	"sort"
	"strings"
	"sync"
)

// Unity apps load their data (Data/*.assets and the like, hundreds of MB
// packed in the .ipa) a file at a time while the app waits, and unpacking
// is most of a level load's time (Finding Nemo stopped 3.5 s on one). Once
// such an app reads its first Data/ file, the rest are unpacked ahead on
// other cores, the biggest first, up to prefetchBudget; ReadFile then
// takes a file from there (waiting for it if it is being unpacked).

const (
	prefetchBudget  = 1 << 30  // (Finding Nemo's resources.assets alone is 675 MB)
	prefetchMin     = 64 << 10 // smaller files are quick to unpack when asked
	prefetchWorkers = 3
)

type prefetch struct {
	mu      sync.Mutex
	started bool
	closed  bool
	jobs    map[string]*prefetchJob // by zip name; taken out when read
}

type prefetchJob struct {
	f    *zip.File
	done chan struct{}
	b    []byte
	err  error
}

// prefetchStart starts unpacking the bundle's Data/ files, once.
func (a *App) prefetchStart() {
	p := &a.pre
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.started || p.closed {
		return
	}
	p.started = true
	var fs []*zip.File
	for _, f := range a.zr.File {
		if strings.HasPrefix(f.Name, a.dir+"Data/") && f.Method != zip.Store &&
			f.UncompressedSize64 >= prefetchMin && f.UncompressedSize64 <= prefetchBudget {
			fs = append(fs, f)
		}
	}
	sort.SliceStable(fs, func(i, j int) bool { return fs[i].UncompressedSize64 > fs[j].UncompressedSize64 })
	p.jobs = map[string]*prefetchJob{}
	var queue []*prefetchJob
	total := uint64(0)
	for _, f := range fs {
		if total+f.UncompressedSize64 > prefetchBudget {
			continue
		}
		total += f.UncompressedSize64
		j := &prefetchJob{f: f, done: make(chan struct{})}
		p.jobs[f.Name] = j
		queue = append(queue, j)
	}
	next := make(chan *prefetchJob, len(queue))
	for _, j := range queue {
		next <- j
	}
	close(next)
	for w := 0; w < prefetchWorkers; w++ {
		go func() {
			for j := range next {
				p.mu.Lock()
				closed := p.closed
				p.mu.Unlock()
				if closed {
					j.err = io.ErrClosedPipe
				} else {
					j.b, j.err = readZipFile(j.f)
				}
				close(j.done)
			}
		}()
	}
}

// prefetched takes the file by its zip name from what is being unpacked
// ahead, if it is there.
func (a *App) prefetched(name string) ([]byte, bool) {
	p := &a.pre
	p.mu.Lock()
	j := p.jobs[name]
	if j != nil {
		delete(p.jobs, name)
	}
	p.mu.Unlock()
	if j == nil {
		return nil, false
	}
	<-j.done
	return j.b, j.err == nil
}

// prefetchStop stops unpacking ahead and lets go of what wasn't asked for.
func (a *App) prefetchStop() {
	p := &a.pre
	p.mu.Lock()
	p.closed = true
	p.jobs = nil
	p.mu.Unlock()
}

// readZipFile unpacks one file of the zip whole.
func readZipFile(f *zip.File) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if n := f.UncompressedSize64; n > 0 && n < 1<<30 {
		// the whole file in one go (ReadAll grows its buffer step by step)
		b := make([]byte, n)
		if _, err := io.ReadFull(r, b); err != nil {
			return nil, err
		}
		return b, nil
	}
	return io.ReadAll(r)
}
