package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// bigShellServer serves an item of many small files, like the ii widgets
// (2,147 files), and counts what it is asked for. After failAfter good
// answers it fails every request, like a dropped link or a Ctrl-C.
type bigShellServer struct {
	files     map[string]string
	requests  atomic.Int64
	served    atomic.Int64
	failAfter atomic.Int64
}

func newBigShellServer(t *testing.T, count int) (*bigShellServer, *httptest.Server, ProductEntry, ProductManifest, int64) {
	t.Helper()
	big := &bigShellServer{files: map[string]string{}}
	entry := ProductEntry{ID: "big", Path: "subshells/big"}
	manifest := ProductManifest{Category: "subshells"}
	total := int64(0)
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("qml/part%03d.qml", i)
		body := strings.Repeat(fmt.Sprintf("// file %d\n", i), 1+i%7)
		big.files["/"+entry.Path+"/"+name] = body
		manifest.Files = append(manifest.Files, ProductFile{
			Source: name, Destination: name, SHA256: testSHA([]byte(body)),
			Mode: "0644", Size: int64(len(body)), Install: true,
		})
		total += int64(len(body))
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		big.requests.Add(1)
		body, ok := big.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		// later files in a batch answer first, so they finish out of order
		var index int
		fmt.Sscanf(r.URL.Path[strings.LastIndex(r.URL.Path, "part")+4:], "%d", &index)
		time.Sleep(time.Duration(8-index%8) * 200 * time.Microsecond)
		if limit := big.failAfter.Load(); limit > 0 && big.served.Load() >= limit {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		big.served.Add(1)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return big, server, entry, manifest, total
}

func bigShellCache(server *httptest.Server, dir string) *Cache {
	return &Cache{client: server.Client(), base: server.URL, dir: dir, memo: map[string]memoEntry{}}
}

// An interrupted install must not download again what it already has: the
// hash-checked disk copy answers before the network does.
func TestInterruptedShellInstallResumesFromTheCache(t *testing.T) {
	const count = 300
	big, server, entry, manifest, total := newBigShellServer(t, count)
	cacheDir := t.TempDir()

	big.failAfter.Store(100)
	if _, err := stageShellBundle(context.Background(), t.TempDir(), bigShellCache(server, cacheDir), entry, manifest, nil, total, nil, false); err == nil {
		t.Fatal("the interrupted run succeeded")
	}
	done := big.served.Load()
	if done < 100 || done >= count {
		t.Fatalf("first run served %d files", done)
	}

	big.failAfter.Store(0)
	big.requests.Store(0)
	if _, err := stageShellBundle(context.Background(), t.TempDir(), bigShellCache(server, cacheDir), entry, manifest, nil, total, nil, false); err != nil {
		t.Fatal(err)
	}
	if got, want := big.requests.Load(), int64(count)-done; got != want {
		t.Fatalf("resumed run asked for %d files, want only the %d it lacked", got, want)
	}
}

// Parallel downloads finish out of order, yet the bundle must be the same
// bytes as a one by one build: the receipt pins its hash.
func TestParallelShellBundleMatchesSequentialBuild(t *testing.T) {
	_, server, entry, manifest, total := newBigShellServer(t, 61)
	build := func(workers int) []ReceiptFile {
		t.Helper()
		saved := productFetchWorkers
		productFetchWorkers = workers
		defer func() { productFetchWorkers = saved }()
		receipt, err := stageShellBundle(context.Background(), t.TempDir(), bigShellCache(server, t.TempDir()), entry, manifest, nil, total, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return receipt
	}
	sequential, parallel := build(1), build(8)
	if sequential[0].SHA256 != parallel[0].SHA256 || !reflect.DeepEqual(sequential, parallel) {
		t.Fatalf("parallel bundle %s differs from sequential %s", parallel[0].SHA256, sequential[0].SHA256)
	}
}

// A stale or tampered disk copy is never used: the file is fetched again.
func TestProductFetchRefetchesACorruptCachedCopy(t *testing.T) {
	big, server, entry, manifest, _ := newBigShellServer(t, 1)
	cacheDir := t.TempDir()
	file := manifest.Files[0]
	rel := entry.Path + "/" + file.Source
	writeShellTestFile(t, cacheDir+"/"+rel, strings.Repeat("x", int(file.Size)), 0o644)
	data, err := fetchProductFile(context.Background(), bigShellCache(server, cacheDir), rel, file.Size, file.SHA256)
	if err != nil || testSHA(data) != file.SHA256 || big.requests.Load() != 1 {
		t.Fatalf("fetch = %v, %d requests", err, big.requests.Load())
	}
}

// Progress goes on stderr only when stderr is not the stream the JSON is
// read from: the doctor reads both through one pipe.
func TestShellsRequireProgressOnlyOnASeparateStderr(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	if separateStderr(write, write) {
		t.Fatal("progress would mix into JSON read through one pipe")
	}
	otherRead, otherWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer otherRead.Close()
	defer otherWrite.Close()
	if !separateStderr(write, otherWrite) {
		t.Fatal("no progress on a separate stderr")
	}
}
