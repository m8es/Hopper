package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestVersionLess(t *testing.T) {
	for _, c := range []struct {
		a, b string
		less bool
	}{{"0.13.0", "0.14.0", true}, {"0.13.0", "v0.13.1", true}, {"0.13.0", "0.13.0", false}, {"1.0.0", "0.99.9", false}, {"0.9.0", "0.10.0", true}} {
		if got := versionLess(c.a, c.b); got != c.less {
			t.Errorf("versionLess(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

// A newer release is found, downloaded and checked; a file that does not
// match its checksum is refused.
func TestUpdateFlow(t *testing.T) {
	program := []byte("new hopper program")
	sum := sha256.Sum256(program)
	good := hex.EncodeToString(sum[:])
	sumText := good + "  Hopper.exe\n"
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/test/hopper/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"v99.0.0","assets":[{"name":"Hopper.exe","browser_download_url":"%s/exe","size":%d},{"name":"Hopper.exe.sha256","browser_download_url":"%s/sum"}]}`, srv.URL, len(program), srv.URL)
		case "/exe":
			w.Write(program)
		case "/sum":
			fmt.Fprint(w, sumText)
		}
	}))
	defer srv.Close()
	oldAPI, oldRepo := updateAPI, UpdateRepo
	updateAPI, UpdateRepo = srv.URL, "test/hopper"
	defer func() { updateAPI, UpdateRepo = oldAPI, oldRepo }()

	a := &App{ProgramDir: t.TempDir()}
	wait := func() {
		for i := 0; i < 500 && a.upd.snap().busy; i++ {
			time.Sleep(10 * time.Millisecond)
		}
	}
	a.CheckUpdate(false)
	wait()
	if s := a.upd.snap(); s.latest != "99.0.0" {
		t.Fatalf("latest = %q (%s)", s.latest, s.status)
	}
	a.DownloadUpdate()
	wait()
	s := a.upd.snap()
	if s.ready == "" {
		t.Fatalf("not ready: %s", s.status)
	}
	if b, _ := os.ReadFile(s.ready); string(b) != string(program) {
		t.Fatal("downloaded file differs")
	}

	// a tampered checksum
	sumText = "0000000000000000000000000000000000000000000000000000000000000000  Hopper.exe\n"
	a2 := &App{ProgramDir: t.TempDir()}
	a2.CheckUpdate(false)
	for i := 0; i < 500 && a2.upd.snap().busy; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	a2.DownloadUpdate()
	for i := 0; i < 500 && a2.upd.snap().busy; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if s := a2.upd.snap(); s.ready != "" || !s.failed {
		t.Fatalf("a mismatching download was accepted: %s", s.status)
	}
}

// Earlier versions are listed newest first (only full releases with both
// files, older than this one), and the picked one is downloaded and checked.
func TestOlderVersions(t *testing.T) {
	program := []byte("an older hopper")
	sum := sha256.Sum256(program)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/test/hopper/releases":
			rel := func(tag string, pre, files bool) string {
				as := ""
				if files {
					as = fmt.Sprintf(`{"name":"Hopper.exe","browser_download_url":"%s/exe","size":%d},{"name":"Hopper.exe.sha256","browser_download_url":"%s/sum"}`, srv.URL, len(program), srv.URL)
				}
				return fmt.Sprintf(`{"tag_name":"%s","prerelease":%v,"assets":[%s]}`, tag, pre, as)
			}
			fmt.Fprintf(w, "[%s,%s,%s,%s,%s,%s]",
				rel("v99.0.0", false, true),   // newer: not listed
				rel("v0.0.9", false, true),    //
				rel("v0.0.10", false, true),   // (newest first: 0.0.10 before 0.0.9)
				rel("v0.0.8", true, true),     // a pre-release
				rel("v0.0.7", false, false),   // without its files
				rel("v"+Version, false, true)) // this one
		case "/exe":
			w.Write(program)
		case "/sum":
			fmt.Fprint(w, hex.EncodeToString(sum[:])+"  Hopper.exe\n")
		}
	}))
	defer srv.Close()
	oldAPI, oldRepo := updateAPI, UpdateRepo
	updateAPI, UpdateRepo = srv.URL, "test/hopper"
	defer func() { updateAPI, UpdateRepo = oldAPI, oldRepo }()

	a := &App{ProgramDir: t.TempDir()}
	wait := func() {
		for i := 0; i < 500 && a.upd.snap().busy; i++ {
			time.Sleep(10 * time.Millisecond)
		}
	}
	a.ListOlder()
	wait()
	s := a.upd.snap()
	var got []string
	for _, o := range s.older {
		got = append(got, o.version)
	}
	if fmt.Sprint(got) != "[0.0.10 0.0.9]" || !s.olderOpen {
		t.Fatalf("listed %v (%s)", got, s.status)
	}
	a.upd.olderPick = 1
	a.DownloadOlder()
	wait()
	s = a.upd.snap()
	if s.ready == "" || s.readyVer != "0.0.9" {
		t.Fatalf("not ready: %s", s.status)
	}
	if b, _ := os.ReadFile(s.ready); string(b) != string(program) {
		t.Fatal("downloaded file differs")
	}
}
