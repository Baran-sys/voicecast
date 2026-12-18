package studio

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		candidate string
		current   string
		want      bool
	}{
		{"v0.2.0", "0.1.0", true},
		{"0.1.1", "v0.1.0", true},
		{"v1.0.0", "0.9.9", true},
		{"v0.1.0", "0.1.0", false},
		{"v0.0.9", "0.1.0", false},
		{"v0.2.0-rc1", "0.2.0", false},
		{"v0.2.0", "0.2.0-rc1", true},
		{"invalid", "0.1.0", false},
	}
	for _, c := range cases {
		if got := isNewerVersion(c.candidate, c.current); got != c.want {
			t.Errorf("isNewerVersion(%q, %q) = %v, want %v", c.candidate, c.current, got, c.want)
		}
	}
}

func TestPickReleaseAsset(t *testing.T) {
	assets := []ghAsset{
		{Name: "MicrosoftEdgeWebview2Setup.exe", BrowserDownloadURL: "https://example.com/wv2.exe"},
		{Name: "voicecast.exe", BrowserDownloadURL: "https://example.com/voicecast.exe"},
		{Name: "voicecast.dmg", BrowserDownloadURL: "https://example.com/voicecast.dmg"},
	}
	if got := pickReleaseAsset(assets, "darwin"); got == nil || got.Name != "voicecast.dmg" {
		t.Fatalf("darwin asset: %+v", got)
	}
	if got := pickReleaseAsset(assets, "windows"); got == nil || got.Name != "voicecast.exe" {
		t.Fatalf("windows asset: %+v", got)
	}
	if got := pickReleaseAsset(assets[:1], "windows"); got != nil {
		t.Fatalf("webview2 bootstrapper must not be picked as app binary: %+v", got)
	}
}

func TestEnclosingAppBundle(t *testing.T) {
	if got := enclosingAppBundle("/Applications/voicecast.app/Contents/MacOS/voicecast"); got != "/Applications/voicecast.app" {
		t.Fatalf("got %q", got)
	}
	if got := enclosingAppBundle("/usr/local/bin/voicecast"); got != "" {
		t.Fatalf("expected empty outside .app, got %q", got)
	}
}

type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.h.ServeHTTP(rec, req)
	return rec.Result(), nil
}

func TestUpdaterAutoDownloadAndChecksum(t *testing.T) {
	payload := bytes.Repeat([]byte("VOICECAST-UPDATE-CHUNK-"), 8000)
	sum := sha256.Sum256(payload)
	digest := "sha256:" + hex.EncodeToString(sum[:])

	var tamper bool
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			d := digest
			if tamper {
				d = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
			}
			_ = json.NewEncoder(w).Encode(ghRelease{
				TagName: "v0.2.0",
				Body:    "Faster dubbing",
				Assets: []ghAsset{{
					Name:               "voicecast.dmg",
					Size:               int64(len(payload)),
					Digest:             d,
					BrowserDownloadURL: "https://mock.local/download/voicecast.dmg",
				}},
			})
		case "/download/voicecast.dmg":
			w.Header().Set("Content-Length", "184000")
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	})

	var mu sync.Mutex
	var states []string
	var stagedBytes []byte
	var restarted bool
	done := make(chan struct{}, 1)

	u := newUpdater(t.TempDir(), func(st UpdateStatus) {
		mu.Lock()
		states = append(states, st.State)
		if st.State == "ready" {
			select {
			case done <- struct{}{}:
			default:
			}
		}
		mu.Unlock()
	}, nil)
	u.client = &http.Client{Transport: handlerTransport{h: handler}}
	u.apiURL = "https://mock.local/releases/latest"
	u.goos = "darwin"
	u.current = "0.1.0"
	u.stageFn = func(path string) (string, string, error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", "", err
		}
		stagedBytes = data
		return "/tmp/staged.app", "/Applications/voicecast.app", nil
	}
	u.restartFn = func(staged, target string, relaunch bool) error {
		restarted = relaunch && staged == "/tmp/staged.app" && target == "/Applications/voicecast.app"
		return nil
	}

	// 1) Notify-only check must report "available" without starting download.
	st, err := u.check(false)
	if err != nil || st.State != "available" || st.Latest != "0.2.0" {
		t.Fatalf("notify check: st=%+v err=%v", st, err)
	}
	if len(stagedBytes) != 0 {
		t.Fatal("notify-only check must not stage automatically")
	}

	// 2) Auto-download check must stream, verify SHA-256, stage, and enter "ready" state.
	if _, err := u.check(true); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for background download and staging")
	}
	if !bytes.Equal(stagedBytes, payload) {
		t.Fatalf("downloaded payload mismatch: got %d bytes, want %d", len(stagedBytes), len(payload))
	}
	if cur := u.snapshot(); cur.State != "ready" {
		t.Fatalf("expected ready state after staging, got %+v", cur)
	}
	mu.Lock()
	gotStates := strings.Join(states, ",")
	mu.Unlock()
	for _, want := range []string{"checking", "available", "downloading", "installing", "ready"} {
		if !strings.Contains(gotStates, want) {
			t.Fatalf("expected state %q in %q", want, gotStates)
		}
	}
	if err := u.restartAndApply(); err != nil || !restarted {
		t.Fatalf("restartAndApply failed: restarted=%v err=%v", restarted, err)
	}

	// 3) Tampered SHA-256 digest must reject the file and never stage it.
	tamper = true
	stagedBytes = nil
	u.setStatus(UpdateStatus{State: "idle", Current: "0.1.0"})
	if _, err := u.check(true); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cur := u.snapshot(); cur.State == "error" {
			if !strings.Contains(cur.Message, "SHA-256") {
				t.Fatalf("expected SHA-256 error, got: %q", cur.Message)
			}
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if u.snapshot().State != "error" || len(stagedBytes) != 0 {
		t.Fatalf("tampered download was not rejected: state=%+v", u.snapshot())
	}
}

func TestAutoUpdateFirstLaunchPreference(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if got := loadSettings(path); got.AutoUpdate != "" {
		t.Fatalf("first launch must leave autoUpdate empty to prompt user, got %q", got.AutoUpdate)
	}
	for _, mode := range []string{"auto", "notify", "off"} {
		saved, err := saveSettings(path, Settings{AutoUpdate: mode})
		if err != nil || saved.AutoUpdate != mode {
			t.Fatalf("save %s: got %q, err=%v", mode, saved.AutoUpdate, err)
		}
	}
	if saved, err := saveSettings(path, Settings{AutoUpdate: "bogus"}); err != nil || saved.AutoUpdate != "" {
		t.Fatalf("bogus autoUpdate must clean to empty: %q %v", saved.AutoUpdate, err)
	}
}

func TestLiveGitHubReleaseDownloadAndDMGVerify(t *testing.T) {
	if os.Getenv("VOICECAST_LIVE_UPDATE_TEST") == "" {
		t.Skip("set VOICECAST_LIVE_UPDATE_TEST=1 to test against live GitHub Releases")
	}

	// 1) Current version 0.1.0 against live v0.1.0 release must report upToDate.
	uCurrent := newUpdater(t.TempDir(), nil, nil)
	uCurrent.current = "0.1.0"
	stUp, err := uCurrent.check(false)
	if err != nil || stUp.State != "upToDate" {
		t.Fatalf("expected upToDate for 0.1.0, got st=%+v err=%v", stUp, err)
	}

	// 2) Older version 0.0.9 on Windows must select voicecast.exe.
	uWin := newUpdater(t.TempDir(), nil, nil)
	uWin.current = "0.0.9"
	uWin.goos = "windows"
	stWin, err := uWin.check(false)
	if err != nil || stWin.State != "available" || uWin.asset == nil || uWin.asset.Name != "voicecast.exe" {
		t.Fatalf("windows live check failed: st=%+v asset=%+v err=%v", stWin, uWin.asset, err)
	}

	// 3) Older version 0.0.9 on macOS with autoDownload=true must download the real
	// voicecast.dmg from GitHub Releases, pass SHA-256 verification, silently mount
	// via hdiutil and stage voicecast.app into stageDir, and enter "ready" state.
	var mu sync.Mutex
	var maxPct float64
	var progressEvents int
	done := make(chan struct{}, 1)
	stageDir := t.TempDir()

	uMac := newUpdater(stageDir, func(st UpdateStatus) {
		mu.Lock()
		if st.State == "downloading" {
			progressEvents++
			if st.Pct > maxPct {
				maxPct = st.Pct
			}
		} else if st.State == "ready" || st.State == "error" {
			select {
			case done <- struct{}{}:
			default:
			}
		}
		mu.Unlock()
	}, nil)
	uMac.current = "0.0.9"
	uMac.goos = "darwin"

	if _, err := uMac.check(true); err != nil {
		t.Fatal(err)
	}

	select {
	case <-done:
	case <-time.After(60 * time.Second):
		t.Fatalf("timed out downloading live release: state=%+v", uMac.snapshot())
	}

	stFinal := uMac.snapshot()
	if stFinal.State != "ready" {
		t.Fatalf("expected ready state after live staging, got: %+v", stFinal)
	}
	mu.Lock()
	t.Logf("Live download & stage finished: events=%d, maxPct=%.2f", progressEvents, maxPct)
	mu.Unlock()
	if progressEvents == 0 || maxPct < 0.99 {
		t.Fatalf("expected live progress events reaching 100%%, got events=%d maxPct=%.2f", progressEvents, maxPct)
	}

	if runtime.GOOS == "darwin" {
		staged := filepath.Join(stageDir, "voicecast.app")
		if _, err := os.Stat(filepath.Join(staged, "Contents", "MacOS", "voicecast")); err != nil {
			t.Fatalf("staged binary missing: %v", err)
		}
		if out, err := exec.Command("codesign", "--verify", "--deep", "--strict", staged).CombinedOutput(); err != nil {
			t.Fatalf("codesign verify failed on staged app: %v (%s)", err, string(out))
		}
	}
}

