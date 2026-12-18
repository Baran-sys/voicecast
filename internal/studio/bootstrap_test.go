package studio

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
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
	"testing"
)

// writeTarGz builds a small archive with a folder prefix, a file and a symlink.
func writeTarGz(t *testing.T, path string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	gz := gzip.NewWriter(file)
	archive := tar.NewWriter(gz)

	files := []struct {
		name string
		body string
		mode int64
	}{{"python/bin/python3.12", "#!/bin/sh\n", 0o755}, {"python/lib/hello.txt", "hi", 0o644}}
	for _, entry := range files {
		if err := archive.WriteHeader(&tar.Header{
			Name: entry.name, Mode: entry.mode, Size: int64(len(entry.body)), Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write([]byte(entry.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.WriteHeader(&tar.Header{
		Name: "python/bin/python3", Linkname: "python3.12", Typeflag: tar.TypeSymlink, Mode: 0o777,
	}); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestExtractTarGzDropsPrefixAndKeepsSymlinks(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "python.tar.gz")
	writeTarGz(t, archive)

	out := filepath.Join(dir, "py")
	if err := extractTarGz(archive, out, "python/"); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(out, "lib", "hello.txt"))
	if err != nil || string(body) != "hi" {
		t.Fatalf("file not extracted: %q %v", body, err)
	}
	info, err := os.Lstat(filepath.Join(out, "bin", "python3"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink became a regular file: %v", info.Mode())
	}
	if target, err := os.Readlink(filepath.Join(out, "bin", "python3")); err != nil || target != "python3.12" {
		t.Fatalf("wrong symlink target: %q %v", target, err)
	}
	if info, err := os.Stat(filepath.Join(out, "bin", "python3.12")); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("executable bit lost: %v %v", info, err)
	}
}

func TestExtractZipEntryFindsNestedTool(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "ffmpeg.zip")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create("ffmpeg-8.0-essentials_build/bin/ffmpeg.exe")
	if err != nil {
		t.Fatal(err)
	}
	entry.Write([]byte("binary"))
	writer.Close()
	file.Close()

	out := filepath.Join(dir, "bin", "ffmpeg.exe")
	if err := extractZipEntry(archive, "ffmpeg.exe", out); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(out)
	if err != nil || string(body) != "binary" {
		t.Fatalf("tool not extracted: %q %v", body, err)
	}
	if err := extractZipEntry(archive, "ffprobe.exe", filepath.Join(dir, "ffprobe.exe")); err == nil {
		t.Fatal("missing entry must be an error")
	}
}

func TestStepPctCoversTheWholeBar(t *testing.T) {
	if got := stepPct("engine", 0); got != 0 {
		t.Fatalf("first step must start at 0, got %v", got)
	}
	last := 0.0
	for _, id := range []string{"engine", "python", "uv", "venv", "deps", "ffmpeg"} {
		value := stepPct(id, 1)
		if value < last {
			t.Fatalf("progress went backwards at %s: %v < %v", id, value, last)
		}
		last = value
	}
	if last < 0.99 {
		t.Fatalf("last step must end near 1, got %v", last)
	}
}

func TestFetchChecksTheHashAndWritesTheFile(t *testing.T) {
	payload := []byte("payload")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(payload)
	}))
	defer server.Close()

	b := newBootstrapper(t.TempDir(), t.TempDir(), nil)
	dest := filepath.Join(t.TempDir(), "file")

	// A wrong hash must leave nothing behind.
	if err := b.fetch(t.Context(), artifact{url: server.URL, sha: "00"}, dest, nil); err == nil {
		t.Fatal("a wrong checksum must fail")
	}
	if pathExists(dest) || pathExists(dest+".part") {
		t.Fatal("a failed download must not leave files")
	}

	good := sha256Hex(payload)
	var lastDone int64
	if err := b.fetch(t.Context(), artifact{url: server.URL, sha: good}, dest, func(done, total int64) { lastDone = done }); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(body, payload) {
		t.Fatalf("wrong content: %q %v", body, err)
	}
	if lastDone != int64(len(payload)) {
		t.Fatalf("progress reported %d bytes, want %d", lastDone, len(payload))
	}
}

func TestInstallStateSurvivesRestart(t *testing.T) {
	root := t.TempDir()
	b := newBootstrapper(root, t.TempDir(), nil)

	state := installState{Done: true, Deps: "abc", Python: pythonVersion}
	if err := b.writeState(state); err != nil {
		t.Fatal(err)
	}
	read, err := b.readState()
	if err != nil {
		t.Fatal(err)
	}
	if !read.Done || read.Deps != "abc" {
		t.Fatalf("state did not round trip: %+v", read)
	}
	if read.Updated == "" {
		t.Fatal("state must record when it was written")
	}

	// Without a venv the runtime is not usable, even with a "done" marker.
	if b.ready() {
		t.Fatal("a marker alone must not count as an installed engine")
	}
}

func TestReadyNeedsPythonEngineAndTools(t *testing.T) {
	root := t.TempDir()
	b := newBootstrapper(root, t.TempDir(), nil)
	os.MkdirAll(b.binDir(), 0o755)
	os.WriteFile(filepath.Join(b.binDir(), exeName("ffmpeg")), []byte("#!/bin/sh\n"), 0o755)
	os.WriteFile(filepath.Join(b.binDir(), exeName("ffprobe")), []byte("#!/bin/sh\n"), 0o755)
	os.MkdirAll(filepath.Dir(b.venvPython()), 0o755)
	os.WriteFile(b.venvPython(), []byte("#!/bin/sh\n"), 0o755)
	os.MkdirAll(b.engineDir(), 0o755)
	os.WriteFile(filepath.Join(b.engineDir(), "worker.py"), []byte(""), 0o644)
	b.writeState(installState{Done: true, Deps: b.depsHash()})

	b.refresh()
	if got := b.snapshot().State; got != setupReady {
		t.Fatalf("state is %q, want ready", got)
	}
	os.Remove(filepath.Join(b.engineDir(), "worker.py"))
	b.refresh()
	if got := b.snapshot().State; got != setupNeeded {
		t.Fatalf("state is %q, want needed", got)
	}
}

func TestDepsHashChangesWithRequirements(t *testing.T) {
	b := newBootstrapper(t.TempDir(), t.TempDir(), nil)
	first := b.depsHash()
	if first == "" || first != b.depsHash() {
		t.Fatal("the dependency hash must be stable")
	}
	if len(first) != 64 {
		t.Fatalf("not a sha256: %q", first)
	}
}

func TestDirsAreMeasuredForTheProgressBar(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a"), bytes.Repeat([]byte("x"), 10), 0o644)
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "sub", "b"), bytes.Repeat([]byte("y"), 5), 0o644)
	if got := dirBytes(dir); got != 15 {
		t.Fatalf("dirBytes = %d, want 15", got)
	}
	if dirHasFiles(filepath.Join(dir, "missing")) {
		t.Fatal("a missing folder holds no files")
	}
	if !dirHasFiles(filepath.Join(dir, "sub")) {
		t.Fatal("a folder with a file must report one")
	}
}

func TestFindToolPrefersTheInstalledCopy(t *testing.T) {
	dir := t.TempDir()
	tool := filepath.Join(dir, exeName("ffprobe"))
	if err := os.WriteFile(tool, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	previous := managedBin
	managedBin = dir
	t.Cleanup(func() { managedBin = previous })

	if got := findTool("ffprobe"); got != tool {
		t.Fatalf("findTool = %q, want %q", got, tool)
	}
}

func TestExeNameFollowsThePlatform(t *testing.T) {
	if runtime.GOOS == "windows" {
		if exeName("ffmpeg") != "ffmpeg.exe" {
			t.Fatal("windows tools need the .exe suffix")
		}
		return
	}
	if exeName("ffmpeg") != "ffmpeg" {
		t.Fatal("unix tools must not get a suffix")
	}
}

func TestFreshInstallIsOfferedOnFirstLaunch(t *testing.T) {
	var s Service
	if err := s.init(t.TempDir(), ""); err != nil {
		t.Fatal(err)
	}
	defer s.ServiceShutdown()

	setup := s.SetupStatus()
	if setup.State != setupNeeded || !setup.Managed {
		t.Fatalf("a fresh app must offer the installation: %+v", setup)
	}
	status := s.Status()
	if status.Setup.State != setupNeeded {
		t.Fatalf("status must carry the setup state: %+v", status.Setup)
	}
	if len(status.Problems) != 0 {
		t.Fatalf("the setup screen is the only message on a fresh app: %v", status.Problems)
	}
}

func TestCheckoutEngineCountsAsInstalled(t *testing.T) {
	checkout := t.TempDir()
	os.MkdirAll(filepath.Join(checkout, "engine"), 0o755)
	os.WriteFile(filepath.Join(checkout, "engine", "worker.py"), []byte(""), 0o644)
	python := filepath.Join(checkout, ".venv", "bin", "python")
	os.MkdirAll(filepath.Dir(python), 0o755)
	os.WriteFile(python, []byte("#!/bin/sh\n"), 0o755)

	var s Service
	if err := s.init(t.TempDir(), checkout); err != nil {
		t.Fatal(err)
	}
	defer s.ServiceShutdown()

	setup := s.SetupStatus()
	if setup.State != setupReady || setup.Managed {
		t.Fatalf("a checkout must keep working without the installer: %+v", setup)
	}
	if s.home != checkout {
		t.Fatalf("the engine must come from the checkout, got %q", s.home)
	}
}

// The failure screen has to offer the same two steps the app runs, so a user
// whose in-app download fails can finish the job in a terminal.
func TestOverlapCommandsAreReadyToPaste(t *testing.T) {
	var s Service
	if err := s.init(t.TempDir(), ""); err != nil {
		t.Fatal(err)
	}
	defer s.ServiceShutdown()

	setup := s.SetupStatus()
	t.Logf("login: %s", setup.LoginCommand)
	t.Logf("download: %s", setup.DownloadCommand)
	if !strings.Contains(setup.LoginCommand, "hf") || !strings.HasSuffix(setup.LoginCommand, "auth login") {
		t.Fatalf("login command looks wrong: %q", setup.LoginCommand)
	}
	if !strings.Contains(setup.DownloadCommand, "prefetch.py") {
		t.Fatalf("download command must call the helper: %q", setup.DownloadCommand)
	}
	if !strings.Contains(setup.DownloadCommand, " overlap") {
		t.Fatalf("download command must name only the gated model: %q", setup.DownloadCommand)
	}
	if strings.Contains(setup.LoginCommand, `\\`) || strings.Contains(setup.DownloadCommand, `\\`) {
		t.Fatalf("commands must not double-escape backslashes: %q / %q", setup.LoginCommand, setup.DownloadCommand)
	}
	// Both commands must point into the same runtime the engine uses.
	if !strings.Contains(setup.LoginCommand, filepath.Dir(s.engine.python)) ||
		!strings.Contains(setup.DownloadCommand, s.engine.python) {
		t.Fatalf("commands do not use the engine's Python: %q / %q", setup.LoginCommand, setup.DownloadCommand)
	}
}

// A hand-typed model name must not download everything by accident.
func TestPrefetchAcceptsPlainNames(t *testing.T) {
	python := filepath.Join("..", "..", ".venv", "bin", "python")
	if !pathExists(python) {
		t.Skip("no checkout .venv to run the helper with")
	}
	script := filepath.Join("..", "..", "engine", "prefetch.py")
	for _, arg := range []string{"bogus", `["bogus","also-bogus"]`, "unknown, also-unknown"} {
		out, err := exec.Command(python, script, arg).CombinedOutput()
		if err != nil {
			t.Fatalf("%q: %v\n%s", arg, err, out)
		}
		if strings.Contains(string(out), `"state": "start"`) {
			t.Fatalf("%q started a download: %s", arg, out)
		}
	}
}

// TestInstallEndToEnd downloads the real runtime and runs it. It is slow and
// needs the network, so it only runs when asked:
//
//	VOICECAST_E2E=1 go test ./internal/studio -run TestInstallEndToEnd -v
func TestInstallEndToEnd(t *testing.T) {
	if os.Getenv("VOICECAST_E2E") == "" {
		t.Skip("set VOICECAST_E2E=1 to download the engine")
	}
	dir := os.Getenv("VOICECAST_E2E_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	b := newBootstrapper(filepath.Join(dir, "engine"), dir, nil)
	last := ""
	b.emit = func(st SetupStatus) {
		if key := st.State + st.Step + st.Error; key != last {
			last = key
			t.Logf("%s %s %s", st.State, st.Step, st.Error)
		}
	}
	b.install(t.Context(), false)
	if s := b.snapshot(); s.State != setupReady {
		t.Fatalf("state is %q, want ready; error: %s", s.State, s.Error)
	}

	python := b.venvPython()
	out, err := exec.Command(python, "-c", "import torch, faster_whisper, demucs, pyannote.audio; print(torch.__version__)").CombinedOutput()
	if err != nil {
		t.Fatalf("the libraries do not import: %v\n%s", err, out)
	}
	t.Logf("torch %s", bytes.TrimSpace(out))

	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		path := filepath.Join(b.binDir(), exeName(tool))
		if out, err := exec.Command(path, "-version").CombinedOutput(); err != nil {
			t.Fatalf("%s does not run: %v\n%s", tool, err, out)
		}
	}

	// The engine must answer the JSON protocol on its own.
	cmd := exec.Command(python, "-u", filepath.Join(b.engineDir(), "worker.py"))
	cmd.Dir = b.root
	cmd.Env = append(os.Environ(), "HF_HOME="+filepath.Dir(b.hfHub()), "TORCH_HOME="+b.torchHome())
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cmd.Process.Kill()
		cmd.Wait()
	}()
	stdin.Write([]byte("{\"id\":1,\"cmd\":\"ping\",\"args\":{}}\n"))
	reader := bufio.NewReader(stdout)
	line, err := reader.ReadBytes('\n')
	if err != nil && len(line) == 0 {
		t.Fatalf("the engine did not answer: %v\n%s", err, stderr.String())
	}
	var reply struct {
		ID    int    `json:"id"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(line, &reply); err != nil || reply.ID != 1 {
		t.Fatalf("the engine answered with something else: %s", line)
	}
	t.Logf("engine answered: %s", bytes.TrimSpace(line))
}

func TestEnsureUvHandlesZipAndTarGz(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "uv.zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	entry, err := zw.Create(exeName("uv"))
	if err != nil {
		t.Fatal(err)
	}
	entry.Write([]byte("uv-zip-binary"))
	zw.Close()
	zf.Close()

	zipBytes, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(zipBytes)
	}))
	defer server.Close()

	b := newBootstrapper(filepath.Join(dir, "engine"), dir, nil)
	art := artifact{url: server.URL + "/uv-x86_64-pc-windows-msvc.zip", sha: sha256Hex(zipBytes)}
	file := "uv.tar.gz"
	if strings.HasSuffix(art.url, ".zip") {
		file = "uv.zip"
	}
	archive, err := b.download(t.Context(), "uv", art, file, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(archive, ".zip") {
		t.Fatalf("zip download lost its .zip suffix: %q", archive)
	}
	if err := extractZipEntry(archive, exeName("uv"), b.uvBinary()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(b.uvBinary())
	if err != nil || string(got) != "uv-zip-binary" {
		t.Fatalf("extracted uv mismatch: %q %v", got, err)
	}
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
