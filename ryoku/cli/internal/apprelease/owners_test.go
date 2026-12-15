package apprelease

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPackageOwnersOneScan(t *testing.T) {
	bin := t.TempDir()
	if err := os.Symlink(bin, filepath.Join(bin, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other", filepath.Join(bin, "link")); err != nil {
		t.Fatal(err)
	}
	accountFile(t, filepath.Join(bin, "pacman"), `#!/bin/sh
echo "$*" >> "$BIN/queries"
[ "$*" = "-Ql" ] || exit 2
echo "unrelated $BIN/"
echo "unrelated $BIN/other"
echo "ryoni $BIN/installed"
echo "ryoni $BIN/absent/missing file"
echo "foreign $BIN/absent/missing file"
`)
	t.Setenv("PATH", bin)
	t.Setenv("BIN", bin)
	c := defaultClient(Ryoni, Options{})
	c.listFiles = func(context.Context, string) ([]string, error) {
		return []string{bin + "/", bin + "/installed", bin + "/new", bin + "/link", bin + "/alias/absent/missing file"}, nil
	}
	err := c.checkFileOwners(context.Background(), "ryoni.pkg")
	sameContents(t, filepath.Join(bin, "queries"), "-Ql\n")
	if err == nil || !strings.HasSuffix(err.Error(), ": "+bin+"/alias/absent/missing file (foreign)") {
		t.Fatalf("wrong conflict: %v", err)
	}
}

func TestPackageOwnersFailsClosed(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	c := defaultClient(Ryoni, Options{})
	c.listFiles = func(context.Context, string) ([]string, error) {
		return []string{"/usr/bin/ryoni"}, nil
	}
	for _, script := range []string{"echo 'ryoni /usr/bin/ryoni'; exit 1", "echo malformed"} {
		accountFile(t, filepath.Join(bin, "pacman"), "#!/bin/sh\n"+script+"\n")
		if err := c.checkFileOwners(context.Background(), "ryoni.pkg"); err == nil {
			t.Fatalf("accepted incomplete ownership listing: %q", script)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.checkFileOwners(ctx, "ryoni.pkg"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled ownership check: %v", err)
	}
}

func TestInstallKeepsCallerDeadline(t *testing.T) {
	f := stableFixture()
	srv := f.server()
	defer srv.Close()
	c := newClient(t, srv, f, "", pkgMeta{}, nil, &recorder{})
	deadline := time.Now().Add(time.Hour)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	c.install = func(ctx context.Context, path string, digest []byte) error {
		if got, ok := ctx.Deadline(); !ok || !got.Equal(deadline) {
			t.Fatalf("install deadline %v, want caller deadline %v", got, deadline)
		}
		return nil
	}
	if _, err := c.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
}
