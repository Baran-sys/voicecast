package studio

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	pyengine "voicecast/engine"
)

// The states a first-run installation can be in.
const (
	setupNeeded  = "needed"
	setupRunning = "running"
	setupReady   = "ready"
	setupError   = "error"
)

// SetupStatus is what the start screen needs to know about the audio engine.
type SetupStatus struct {
	State      string  `json:"state"` // needed, running, ready, error
	Step       string  `json:"step"`  // engine, python, uv, venv, deps, ffmpeg, models
	Label      string  `json:"label"` // what is happening, in the UI language
	Pct        float64 `json:"pct"`
	Downloaded int64   `json:"downloaded"`
	Total      int64   `json:"total"`
	Error      string  `json:"error"`
	LogPath    string  `json:"logPath"`
	Managed    bool    `json:"managed"` // the engine lives in the app's own folder
	Home       string  `json:"home"`

	Models     string  `json:"models"` // "", running, done, error
	ModelPct   float64 `json:"modelPct"`
	ModelLabel string  `json:"modelLabel"`
	ModelError string  `json:"modelError"`

	Overlap        string `json:"overlap"` // missing, running, ready, error
	OverlapMessage string `json:"overlapMessage"`
	OverlapAsked   bool   `json:"overlapAsked"` // the user already said "later"

	// Terminal steps shown when a gated download fails: sign in, then fetch
	// the model with the same helper the app uses.
	LoginCommand    string `json:"loginCommand"`
	DownloadCommand string `json:"downloadCommand"`
}

// setupStep weighs one part of the installation for the progress bar.
type setupStep struct {
	id     string
	weight float64
}

var setupSteps = []setupStep{
	{"engine", 0.01},
	{"python", 0.14},
	{"uv", 0.02},
	{"venv", 0.03},
	{"deps", 0.65},
	{"ffmpeg", 0.15},
}

// artifact is one downloaded file with the hash it must have.
type artifact struct {
	url  string
	sha  string
	size int64
}

const uvVersion = "0.13.10"

// pythonArtifact is the relocatable CPython build for this machine. The
// version is pinned: a surprise interpreter upgrade would break the wheels.
func pythonArtifact() artifact {
	const base = "https://github.com/astral-sh/python-build-standalone/releases/download/20261215/cpython-3.12.16%2B20261215-"
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		return artifact{
			url:  base + "aarch64-apple-darwin-install_only_stripped.tar.gz",
			sha:  "608715a9847420a9928bdf8d2fb8138b85fdd688880a5f957c25513160597255",
			size: 22754654,
		}
	case "darwin/amd64":
		return artifact{url: base + "x86_64-apple-darwin-install_only_stripped.tar.gz", size: 22298272}
	case "windows/amd64":
		return artifact{url: base + "x86_64-pc-windows-msvc-install_only_stripped.tar.gz", size: 22404750}
	case "linux/amd64":
		return artifact{url: base + "x86_64-unknown-linux-gnu-install_only_stripped.tar.gz"}
	case "linux/arm64":
		return artifact{url: base + "aarch64-unknown-linux-gnu-install_only_stripped.tar.gz"}
	}
	return artifact{}
}

// uvArtifact fetches the installer (fast, parallel wheels, no pip resolver).
func uvArtifact() artifact {
	const base = "https://github.com/astral-sh/uv/releases/download/" + uvVersion + "/"
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		return artifact{
			url:  base + "uv-aarch64-apple-darwin.tar.gz",
			sha:  "e419bf07533bdbf48795fc793601c834dd79db57a8c49ce8e25cfe3a8639958d",
			size: 14700626,
		}
	case "darwin/amd64":
		return artifact{url: base + "uv-x86_64-apple-darwin.tar.gz"}
	case "windows/amd64":
		return artifact{url: base + "uv-x86_64-pc-windows-msvc.zip"}
	case "linux/amd64":
		return artifact{url: base + "uv-x86_64-unknown-linux-gnu.tar.gz"}
	case "linux/arm64":
		return artifact{url: base + "uv-aarch64-unknown-linux-gnu.tar.gz"}
	}
	return artifact{}
}

// ffmpegArtifact is the ffmpeg build used on this machine. macOS gets static
// binaries, Windows one archive that holds both tools.
func ffmpegArtifact() artifact {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		return artifact{
			url:  "https://ffmpeg.martin-riedl.de/download/macos/arm64/1795207104_9.1/ffmpeg.zip",
			sha:  "1f66e9a690a7f1c9e60b012379f8869c11818d1797f45b21dbb2f2564ba61ae1",
			size: 28623086,
		}
	case "darwin/amd64":
		return artifact{url: "https://ffmpeg.martin-riedl.de/redirect/latest/macos/amd64/release/ffmpeg.zip"}
	case "windows/amd64":
		return artifact{url: "https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip"}
	}
	return artifact{}
}

func ffprobeArtifact() artifact {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		return artifact{
			url:  "https://ffmpeg.martin-riedl.de/download/macos/arm64/1795207104_9.1/ffprobe.zip",
			sha:  "6ef2df5f575042923a28537ab37adf936f28bf3e7b85de23a1447ed447ec1dbd",
			size: 28541295,
		}
	case "darwin/amd64":
		return artifact{url: "https://ffmpeg.martin-riedl.de/redirect/latest/macos/amd64/release/ffprobe.zip"}
	}
	return artifact{}
}

// Size estimates for the progress bar. Only the bar depends on them.
const (
	depsDownloadBytes    = int64(1_200_000_000)
	whisperModelBytes    = int64(1_610_612_736)
	demucsModelBytes     = int64(84_000_000)
	voiceprintModelBytes = int64(27_000_000)
	separatorModelBytes  = int64(640_000_000)
	overlapModelBytes    = int64(34_000_000)
)

// installState is written after every finished step, so a cancelled install
// resumes instead of starting over.
type installState struct {
	Deps     string `json:"deps"`
	Python   string `json:"python"`
	Platform string `json:"platform"`
	Done     bool   `json:"done"`
	Updated  string `json:"updated"`
}

// bootstrapper installs and updates the private Python runtime.
type bootstrapper struct {
	root    string // engine runtime folder inside the app's data folder
	dataDir string
	emit    func(SetupStatus)
	client  *http.Client

	mu      sync.Mutex
	status  SetupStatus
	cancel  context.CancelFunc
	running bool

	logMu sync.Mutex
	log   *os.File
}

func newBootstrapper(root, dataDir string, emit func(SetupStatus)) *bootstrapper {
	b := &bootstrapper{
		root:    root,
		dataDir: dataDir,
		emit:    emit,
		client:  &http.Client{Timeout: 30 * time.Minute},
	}
	b.status = SetupStatus{Home: root, Managed: true, LogPath: b.logPath()}
	b.refresh()
	return b
}

func (b *bootstrapper) rootDir() string   { return b.root }
func (b *bootstrapper) pyDir() string     { return filepath.Join(b.root, "py") }
func (b *bootstrapper) venvDir() string   { return filepath.Join(b.root, ".venv") }
func (b *bootstrapper) binDir() string    { return filepath.Join(b.root, "bin") }
func (b *bootstrapper) engineDir() string { return filepath.Join(b.root, "engine") }

// hfHub and torchHome are the standard caches the libraries use, so models
// downloaded before (for example by the manual setup in the README) are still
// found and nothing is downloaded twice.
func (b *bootstrapper) hfHub() string { return huggingFaceCache() }

func (b *bootstrapper) torchHome() string {
	if dir := os.Getenv("TORCH_HOME"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cache", "torch")
}

func (b *bootstrapper) uvCache() string   { return filepath.Join(b.root, "cache", "uv") }
func (b *bootstrapper) logPath() string   { return filepath.Join(b.dataDir, "install.log") }
func (b *bootstrapper) statePath() string { return filepath.Join(b.root, "install.json") }
func (b *bootstrapper) downloadDir() string {
	return filepath.Join(b.root, ".download")
}

// basePython is the interpreter downloaded from python-build-standalone.
func (b *bootstrapper) basePython() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(b.pyDir(), "python.exe")
	}
	return filepath.Join(b.pyDir(), "bin", "python3")
}

// venvPython is the interpreter the audio engine runs with.
func (b *bootstrapper) venvPython() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(b.venvDir(), "Scripts", "python.exe")
	}
	return filepath.Join(b.venvDir(), "bin", "python")
}

func (b *bootstrapper) uvBinary() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(b.binDir(), "uv.exe")
	}
	return filepath.Join(b.binDir(), "uv")
}

// snapshot returns the current status without holding the lock.
func (b *bootstrapper) snapshot() SetupStatus {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.status
	s.LogPath = b.logPath()
	return s
}

// set replaces the status and tells the window.
func (b *bootstrapper) set(s SetupStatus) {
	b.mu.Lock()
	b.status = s
	emit := b.emit
	b.mu.Unlock()
	if emit != nil {
		emit(s)
	}
}

// refresh recalculates readiness from what is on disk.
func (b *bootstrapper) refresh() {
	s := b.snapshot()
	s.Home, s.Managed = b.root, true
	switch {
	case b.running:
		// leave the running status alone
	case b.ready():
		// The engine sources ship with the app; copying them here keeps a
		// running installation in step with the app version.
		_ = b.writeEngine(context.Background())
		s.State, s.Step, s.Label, s.Pct = setupReady, "", "", 1
	default:
		s.State, s.Step, s.Label, s.Pct = setupNeeded, "", "", 0
	}
	s.Overlap = b.overlapState()
	b.set(s)
}

// ready reports whether the managed runtime is complete enough to run the
// engine, with the dependency set the app expects.
func (b *bootstrapper) ready() bool {
	state, err := b.readState()
	return err == nil && state.Done && state.Deps == b.depsHash() && pathExists(b.venvPython()) &&
		pathExists(filepath.Join(b.engineDir(), "worker.py")) && b.ffmpegReady()
}

func (b *bootstrapper) ffmpegReady() bool {
	if runtime.GOOS == "linux" {
		// Linux uses the system ffmpeg.
		return true
	}
	return pathExists(filepath.Join(b.binDir(), exeName("ffmpeg"))) &&
		pathExists(filepath.Join(b.binDir(), exeName("ffprobe")))
}

// Run installs the engine in the background. A second call while it runs is a
// no-op, so a double click cannot start two installs.
func (b *bootstrapper) Run(withModels bool) error {
	b.mu.Lock()
	if b.running {
		b.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.running = true
	b.cancel = cancel
	s := b.status
	b.mu.Unlock()

	s.State, s.Error, s.Step, s.Label, s.Pct = setupRunning, "", "engine", msg("Starting", "Başlıyor"), 0
	b.set(s)

	go func() {
		defer func() {
			b.mu.Lock()
			b.running = false
			b.cancel = nil
			b.mu.Unlock()
			cancel()
		}()
		b.install(ctx, withModels)
	}()
	return nil
}

// Cancel stops a running install. Everything finished so far is kept.
func (b *bootstrapper) Cancel() {
	b.mu.Lock()
	cancel := b.cancel
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// install runs every step in order. Steps that are already done return at once.
func (b *bootstrapper) install(ctx context.Context, withModels bool) {
	tasks := []struct {
		id, label string
		run       func(context.Context) error
	}{
		{"engine", msg("Unpacking the audio engine", "Ses motoru açılıyor"), b.writeEngine},
		{"python", msg("Downloading Python", "Python indiriliyor"), b.ensurePython},
		{"uv", msg("Downloading the installer", "Kurulum aracı indiriliyor"), b.ensureUv},
		{"venv", msg("Creating the Python environment", "Python ortamı oluşturuluyor"), b.ensureVenv},
		{"deps", msg("Downloading the audio libraries (about 1 GB)", "Ses kütüphaneleri indiriliyor (yaklaşık 1 GB)"), b.ensureDeps},
		{"ffmpeg", msg("Installing ffmpeg", "ffmpeg kuruluyor"), b.ensureFFmpeg},
	}
	for _, task := range tasks {
		if ctx.Err() != nil {
			b.stopped()
			return
		}
		b.begin(task.id, task.label)
		if err := task.run(ctx); err != nil {
			if ctx.Err() != nil {
				b.stopped()
				return
			}
			b.fail(err)
			return
		}
		b.progress(task.id, task.label, 1, 0, 0)
	}
	// The downloaded archives are no longer needed.
	os.RemoveAll(b.downloadDir())

	if err := b.markDone(); err != nil {
		b.fail(err)
		return
	}
	s := b.snapshot()
	s.State, s.Step, s.Label, s.Pct, s.Error = setupReady, "", "", 1, ""
	s.Overlap = b.overlapState()
	b.set(s)

	if withModels {
		b.prefetch(ctx)
	}
}

func (b *bootstrapper) begin(id, label string) {
	b.progress(id, label, 0, 0, 0)
}

// progress moves the bar. frac is how much of this step is finished.
func (b *bootstrapper) progress(id, label string, frac float64, done, total int64) {
	s := b.snapshot()
	s.State, s.Step, s.Label = setupRunning, id, label
	s.Pct = stepPct(id, frac)
	s.Downloaded, s.Total = done, total
	b.set(s)
}

func stepPct(id string, frac float64) float64 {
	base := 0.0
	for _, step := range setupSteps {
		if step.id == id {
			return clamp(base+step.weight*clamp(frac, 0, 1), 0, 0.995)
		}
		base += step.weight
	}
	return base
}

// stopped puts the app back to "needs installing" after a cancel.
func (b *bootstrapper) stopped() {
	s := b.snapshot()
	s.State, s.Step, s.Label, s.Pct = setupNeeded, "", "", 0
	s.Downloaded, s.Total = 0, 0
	b.set(s)
}

// fail reports the error in the window and in the install log.
func (b *bootstrapper) fail(err error) {
	b.writeLog("error: " + err.Error())
	s := b.snapshot()
	s.State, s.Error = setupError, err.Error()
	b.set(s)
}

// --- steps -----------------------------------------------------------------

// writeEngine copies the embedded Python sources next to the runtime.
func (b *bootstrapper) writeEngine(ctx context.Context) error {
	if err := os.MkdirAll(b.engineDir(), 0o755); err != nil {
		return err
	}
	for _, name := range pyengine.Names() {
		data, err := pyengine.Files.ReadFile(name)
		if err != nil {
			return err
		}
		dest := filepath.Join(b.engineDir(), name)
		if current, err := os.ReadFile(dest); err == nil && bytes.Equal(current, data) {
			continue
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// ensurePython downloads and unpacks the standalone interpreter.
func (b *bootstrapper) ensurePython(ctx context.Context) error {
	if pathExists(b.basePython()) {
		return nil
	}
	art := pythonArtifact()
	if art.url == "" {
		return fmt.Errorf(msg("no Python runtime is available for %s", "%s için Python çalışma ortamı yok"), runtime.GOOS+"/"+runtime.GOARCH)
	}
	archive, err := b.download(ctx, "python", art, "python", func(done, total int64) {
		b.progress("python", msg("Downloading Python", "Python indiriliyor"), frac(done, total), done, total)
	})
	if err != nil {
		return err
	}
	defer os.Remove(archive)
	if err := os.RemoveAll(b.pyDir()); err != nil {
		return err
	}
	if err := extractTarGz(archive, b.pyDir(), "python/"); err != nil {
		return err
	}
	return nil
}

// ensureUv downloads the uv binary that installs the wheels.
func (b *bootstrapper) ensureUv(ctx context.Context) error {
	if pathExists(b.uvBinary()) {
		return nil
	}
	art := uvArtifact()
	if art.url == "" {
		return fmt.Errorf(msg("no installer is available for %s", "%s için kurulum aracı yok"), runtime.GOOS+"/"+runtime.GOARCH)
	}
	file := "uv.tar.gz"
	if strings.HasSuffix(art.url, ".zip") {
		file = "uv.zip"
	}
	archive, err := b.download(ctx, "uv", art, file, func(done, total int64) {
		b.progress("uv", msg("Downloading the installer", "Kurulum aracı indiriliyor"), frac(done, total), done, total)
	})
	if err != nil {
		return err
	}
	defer os.Remove(archive)
	if err := os.MkdirAll(b.binDir(), 0o755); err != nil {
		return err
	}
	if strings.HasSuffix(archive, ".zip") {
		return extractZipEntry(archive, exeName("uv"), b.uvBinary())
	}
	return extractTarGzFile(archive, "uv", b.uvBinary())
}

// ensureVenv creates the virtual environment the engine runs in.
func (b *bootstrapper) ensureVenv(ctx context.Context) error {
	if pathExists(b.venvPython()) {
		return nil
	}
	if err := os.RemoveAll(b.venvDir()); err != nil {
		return err
	}
	b.progress("venv", msg("Creating the Python environment", "Python ortamı oluşturuluyor"), 0.1, 0, 0)
	err := b.run(ctx, b.uvBinary(), []string{"venv", "--python", b.basePython(), b.venvDir()})
	if err != nil {
		return err
	}
	if !pathExists(b.venvPython()) {
		return errors.New(msg("the Python environment could not be created", "Python ortamı oluşturulamadı"))
	}
	return nil
}

// ensureDeps installs the audio libraries. The requirements file is hashed, so
// an app update with new dependencies reinstalls only what changed.
func (b *bootstrapper) ensureDeps(ctx context.Context) error {
	want := b.depsHash()
	state, _ := b.readState()
	if state.Deps == want && pathExists(filepath.Join(b.sitePackages(), "torch")) {
		return nil
	}
	requirements := filepath.Join(b.engineDir(), "requirements.txt")
	if !pathExists(requirements) {
		return fmt.Errorf(msg("missing dependency list: %s", "bağımlılık listesi yok: %s"), requirements)
	}

	// A cancelled install may have left wheels in the cache; only new bytes
	// count for the bar.
	baseline := dirBytes(b.uvCache())
	expected := depsDownloadBytes - baseline
	if expected < 1 {
		expected = 1
	}
	stop := b.watch(b.uvCache(), func(size int64) {
		b.progress("deps", msg("Downloading the audio libraries (about 1 GB)", "Ses kütüphaneleri indiriliyor (yaklaşık 1 GB)"),
			frac(size-baseline, expected)*0.98, size-baseline, expected)
	})
	err := b.run(ctx, b.uvBinary(), []string{"pip", "install", "--python", b.venvPython(), "-r", requirements})
	if err == nil {
		err = b.run(ctx, b.uvBinary(), []string{"pip", "install", "--python", b.venvPython(),
			"--no-deps", "clearvoice==0.1.2", "speechbrain>=1.1"})
	}
	stop()
	if err != nil {
		return err
	}
	// The wheel cache doubles the space the libraries take, and a repair can
	// download again; the installed environment is what has to stay.
	os.RemoveAll(b.uvCache())
	state, _ = b.readState()
	state.Deps = want
	state.Python = pythonVersion
	state.Platform = runtime.GOOS + "/" + runtime.GOARCH
	return b.writeState(state)
}

// pythonVersion is the interpreter the runtime is built around.
const pythonVersion = "3.12.16"

func (b *bootstrapper) depsHash() string {
	sum := sha256.New()
	for _, name := range []string{"requirements.txt"} {
		data, _ := pyengine.Files.ReadFile(name)
		sum.Write(data)
	}
	// The two packages installed without their dependencies are part of the
	// same install, so they change the hash too.
	sum.Write([]byte("\nclearvoice==0.1.2\nspeechbrain>=1.1\nuv-" + uvVersion + "\npython-" + pythonVersion + "\n"))
	return hex.EncodeToString(sum.Sum(nil))
}

func (b *bootstrapper) sitePackages() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(b.venvDir(), "Lib", "site-packages")
	}
	return filepath.Join(b.venvDir(), "lib", "python3.12", "site-packages")
}

// ensureFFmpeg installs the media tools. On Linux the system ffmpeg is used.
func (b *bootstrapper) ensureFFmpeg(ctx context.Context) error {
	if b.ffmpegReady() {
		return nil
	}
	if runtime.GOOS == "linux" {
		return errors.New(msg("ffmpeg is not installed; install it with your package manager",
			"ffmpeg kurulu değil; paket yöneticinizle kurun"))
	}
	if err := os.MkdirAll(b.binDir(), 0o755); err != nil {
		return err
	}

	type download struct {
		archive string
		tools   []string // base names inside the archive
		art     func() artifact
	}
	files := []download{
		{"ffmpeg", []string{exeName("ffmpeg")}, ffmpegArtifact},
	}
	if runtime.GOOS == "windows" {
		// One archive holds ffmpeg.exe and ffprobe.exe.
		files[0].tools = []string{"ffmpeg.exe", "ffprobe.exe"}
	} else {
		files = append(files, download{"ffprobe", []string{exeName("ffprobe")}, ffprobeArtifact})
	}

	for index, file := range files {
		art := file.art()
		if art.url == "" {
			return fmt.Errorf(msg("no ffmpeg build is available for %s", "%s için ffmpeg paketi yok"), runtime.GOOS+"/"+runtime.GOARCH)
		}
		label := msg("Installing ffmpeg", "ffmpeg kuruluyor")
		before := frac(int64(index), int64(len(files)))
		archive, err := b.download(ctx, file.archive, art, file.archive, func(done, total int64) {
			b.progress("ffmpeg", label, before+frac(done, total)/float64(len(files)), done, total)
		})
		if err != nil {
			return err
		}
		for _, tool := range file.tools {
			if err := extractZipEntry(archive, tool, filepath.Join(b.binDir(), tool)); err != nil {
				os.Remove(archive)
				return err
			}
		}
		os.Remove(archive)
	}
	return nil
}

// --- state -----------------------------------------------------------------

func (b *bootstrapper) readState() (installState, error) {
	var state installState
	data, err := os.ReadFile(b.statePath())
	if err != nil {
		return state, err
	}
	err = json.Unmarshal(data, &state)
	return state, err
}

func (b *bootstrapper) writeState(state installState) error {
	state.Updated = time.Now().Format(time.RFC3339)
	if err := os.MkdirAll(b.root, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp := b.statePath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, b.statePath())
}

func (b *bootstrapper) markDone() error {
	state, _ := b.readState()
	state.Done = true
	if state.Python == "" {
		state.Python = pythonVersion
	}
	state.Platform = runtime.GOOS + "/" + runtime.GOARCH
	return b.writeState(state)
}

// --- models ----------------------------------------------------------------

var modelSizes = map[string]int64{
	"whisper":    whisperModelBytes,
	"demucs":     demucsModelBytes,
	"voiceprint": voiceprintModelBytes,
	"separator":  separatorModelBytes,
	"overlap":    overlapModelBytes,
}

func modelLabel(name string) string {
	switch name {
	case "whisper":
		return msg("Transcript model", "Transkript modeli")
	case "demucs":
		return msg("Background separation model", "Arka plan ayırma modeli")
	case "voiceprint":
		return msg("Voice print model", "Ses izi modeli")
	case "separator":
		return msg("Overlapping speech model", "Çakışan konuşma modeli")
	case "overlap":
		return msg("Overlap detector", "Çakışma dedektörü")
	}
	return name
}

// prefetch downloads the models the first analysis needs.
func (b *bootstrapper) prefetch(ctx context.Context) {
	names := []string{"whisper", "demucs", "voiceprint", "separator"}
	if b.modelsCached(names) {
		s := b.snapshot()
		s.Models, s.ModelPct, s.ModelLabel = "done", 1, ""
		b.set(s)
		return
	}
	expected := int64(0)
	for _, name := range names {
		if !b.modelCached(name) {
			expected += modelSizes[name]
		}
	}
	if expected == 0 {
		s := b.snapshot()
		s.Models, s.ModelPct, s.ModelLabel = "done", 1, ""
		b.set(s)
		return
	}

	s := b.snapshot()
	s.Models, s.ModelPct, s.ModelError = "running", 0, ""
	s.ModelLabel = fmt.Sprintf(msg("Downloading the models (%s)", "Modeller indiriliyor (%s)"), humanBytes(expected))
	b.set(s)

	stop := b.watchModels(b.hfHub(), b.torchHome(), expected)
	err := b.runPrefetch(ctx, names, "")
	stop()
	s = b.snapshot()
	switch {
	case err == nil:
		s.Models, s.ModelPct, s.ModelLabel = "done", 1, ""
	case ctx.Err() != nil:
		s.Models, s.ModelLabel = "", ""
	default:
		s.Models, s.ModelError = "error", err.Error()
		s.ModelLabel = msg("Models will be downloaded during the first analysis", "Modeller ilk analizde indirilecek")
	}
	b.set(s)
}

// runPrefetch runs the helper script and returns the first model error.
func (b *bootstrapper) runPrefetch(ctx context.Context, names []string, token string) error {
	return b.runPrefetchWith(ctx, "", "", names, token)
}

func (b *bootstrapper) runPrefetchWith(ctx context.Context, python, script string, names []string, token string) error {
	if python == "" {
		python = b.venvPython()
	}
	if script == "" {
		script = filepath.Join(b.engineDir(), "prefetch.py")
	}
	payload, err := json.Marshal(names)
	if err != nil {
		return err
	}
	dir := b.root
	if cand := filepath.Dir(filepath.Dir(script)); pathExists(cand) {
		dir = cand
	}
	cmd := exec.CommandContext(ctx, python, script, string(payload))
	cmd.Dir = dir
	env := b.toolEnv()
	if token != "" {
		env = append(env, "HF_TOKEN="+token)
	}
	cmd.Env = env

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go b.copyLog(stderr)

	var firstError string
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)
	for scanner.Scan() {
		var line struct {
			Model string `json:"model"`
			State string `json:"state"`
			Error string `json:"error"`
		}
		if json.Unmarshal(scanner.Bytes(), &line) != nil {
			continue
		}
		if line.State == "error" && firstError == "" && line.Model != "" {
			firstError = modelLabel(line.Model) + ": " + line.Error
		}
		if line.Model == "overlap" && line.State != "" {
			s := b.snapshot()
			if line.State == "error" {
				s.Overlap, s.OverlapMessage = "error", line.Error
			}
			b.set(s)
		}
	}
	err = cmd.Wait()
	if err != nil && firstError == "" {
		return err
	}
	if firstError != "" {
		return errors.New(firstError)
	}
	return nil
}

// modelsCached reports whether every model is already on disk.
func (b *bootstrapper) modelsCached(names []string) bool {
	for _, name := range names {
		if !b.modelCached(name) {
			return false
		}
	}
	return true
}

func (b *bootstrapper) modelCached(name string) bool {
	switch name {
	case "demucs":
		// demucs 4 looks on the Hugging Face hub first, then in the old
		// PyTorch cache.
		if dirHasFiles(filepath.Join(b.hfHub(), "models--adefossez--HTDemucs", "snapshots")) {
			return true
		}
		return dirHasFiles(filepath.Join(b.torchHome(), "hub", "checkpoints"))
	case "overlap":
		return b.overlapState() == "ready"
	}
	return dirHasFiles(filepath.Join(b.hfHub(), "models--"+hfRepoDir(name), "snapshots"))
}

func hfRepoDir(name string) string {
	switch name {
	case "whisper":
		return "mobiuslabsgmbh--faster-whisper-large-v3-turbo"
	case "voiceprint":
		return "pyannote--wespeaker-voxceleb-resnet34-LM"
	case "separator":
		return "alibabasglab--MossFormer2_SS_16K"
	case "overlap":
		return "pyannote--speaker-diarization-community-1"
	}
	return name
}

// overlapState tells whether the gated overlap model is installed.
func (b *bootstrapper) overlapState() string {
	b.mu.Lock()
	running := b.status.Overlap == "running"
	b.mu.Unlock()
	if running {
		return "running"
	}
	if dirHasFiles(filepath.Join(b.hfHub(), "models--pyannote--speaker-diarization-community-1", "snapshots")) {
		return "ready"
	}
	return "missing"
}

// InstallOverlap downloads the gated pyannote model. The user has to accept
// its terms on the model page first; a token from their own account is what
// makes the download possible.
func (b *bootstrapper) InstallOverlap(token, python, script string) error {
	b.mu.Lock()
	if b.running {
		b.mu.Unlock()
		return errors.New(msg("the installation is still running", "kurulum hâlâ sürüyor"))
	}
	b.running = true
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel
	s := b.status
	b.mu.Unlock()

	s.Overlap, s.OverlapMessage = "running", msg("Downloading the overlap detector", "Çakışma dedektörü indiriliyor")
	b.set(s)

	go func() {
		defer func() {
			b.mu.Lock()
			b.running = false
			b.cancel = nil
			b.mu.Unlock()
			cancel()
		}()
		stop := b.watchModels(b.hfHub(), "", overlapModelBytes)
		err := b.runPrefetchWith(ctx, python, script, []string{"overlap"}, token)
		stop()
		s := b.snapshot()
		if err == nil {
			s.Overlap, s.OverlapMessage = "ready", ""
		} else if ctx.Err() != nil {
			s.Overlap, s.OverlapMessage = "missing", ""
		} else {
			s.Overlap, s.OverlapMessage = "error", err.Error()
		}
		b.set(s)
	}()
	return nil
}

// --- downloading -----------------------------------------------------------

// download fetches one artifact into the download folder and returns its path.
func (b *bootstrapper) download(ctx context.Context, name string, art artifact, file string, onBytes func(done, total int64)) (string, error) {
	if art.url == "" {
		return "", fmt.Errorf(msg("%s is not available for this system", "%s bu sistem için yok"), name)
	}
	if err := os.MkdirAll(b.downloadDir(), 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(b.downloadDir(), file)
	if err := b.fetch(ctx, art, dest, onBytes); err != nil {
		return "", err
	}
	return dest, nil
}

// fetch downloads url to dest, checking the hash and retrying twice.
func (b *bootstrapper) fetch(ctx context.Context, art artifact, dest string, onBytes func(done, total int64)) error {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 2 * time.Second):
			}
		}
		if err := b.fetchOnce(ctx, art, dest, onBytes); err != nil {
			last = err
			b.writeLog("download failed: " + err.Error())
			continue
		}
		return nil
	}
	return last
}

func (b *bootstrapper) fetchOnce(ctx context.Context, art artifact, dest string, onBytes func(done, total int64)) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, art.url, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "VoiceCast/"+Version)
	response, err := b.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d for %s", response.StatusCode, art.url)
	}
	total := response.ContentLength
	if total <= 0 {
		total = art.size
	}

	tmp := dest + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	hash := sha256.New()
	counter := &countingWriter{writer: io.MultiWriter(out, hash)}
	buffer := make([]byte, 1<<20)
	last := time.Time{}
	for {
		n, readErr := response.Body.Read(buffer)
		if n > 0 {
			if _, err := counter.Write(buffer[:n]); err != nil {
				out.Close()
				os.Remove(tmp)
				return err
			}
			if onBytes != nil && time.Since(last) > 150*time.Millisecond {
				last = time.Now()
				onBytes(counter.written, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			out.Close()
			os.Remove(tmp)
			return readErr
		}
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if onBytes != nil {
		onBytes(counter.written, total)
	}
	if art.sha != "" {
		got := hex.EncodeToString(hash.Sum(nil))
		if !strings.EqualFold(got, art.sha) {
			os.Remove(tmp)
			return fmt.Errorf("checksum mismatch for %s", filepath.Base(dest))
		}
	}
	return os.Rename(tmp, dest)
}

type countingWriter struct {
	writer  io.Writer
	written int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.writer.Write(p)
	c.written += int64(n)
	return n, err
}

// watch polls a folder while a download runs, so the bar moves without the
// installer having to print progress.
func (b *bootstrapper) watch(dir string, report func(size int64)) (stop func()) {
	return b.watchDirs([]string{dir}, report)
}

func (b *bootstrapper) watchModels(hub, torch string, expected int64) (stop func()) {
	dirs := []string{hub}
	if torch != "" {
		dirs = append(dirs, filepath.Join(torch, "hub"))
	}
	// The caches may already hold other models; only what this download adds
	// counts for the bar.
	baseline := int64(0)
	for _, dir := range dirs {
		baseline += dirBytes(dir)
	}
	return b.watchDirs(dirs, func(size int64) {
		s := b.snapshot()
		if s.Models != "running" && s.Overlap != "running" {
			return
		}
		s.ModelPct = clamp(frac(size-baseline, expected), 0, 0.99)
		b.set(s)
	})
}

func (b *bootstrapper) watchDirs(dirs []string, report func(size int64)) (stop func()) {
	done := make(chan struct{})
	var once sync.Once
	go func() {
		ticker := time.NewTicker(900 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				var total int64
				for _, dir := range dirs {
					total += dirBytes(dir)
				}
				report(total)
			}
		}
	}()
	return func() { once.Do(func() { close(done) }) }
}

// --- external tools --------------------------------------------------------

// run executes a tool, sending its output to the install log.
func (b *bootstrapper) run(ctx context.Context, name string, args []string) error {
	if !pathExists(name) {
		return fmt.Errorf(msg("%s is missing", "%s eksik"), filepath.Base(name))
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = b.root
	cmd.Env = b.toolEnv()
	var tail bytes.Buffer
	writer := io.MultiWriter(b.logWriter(), &tail)
	cmd.Stdout, cmd.Stderr = writer, writer
	b.writeLog("run: " + filepath.Base(name) + " " + strings.Join(args, " "))
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %s", filepath.Base(name), lastLines(tail.String(), 4))
	}
	return nil
}

// toolEnv is what uv, pip and the model downloader see.
func (b *bootstrapper) toolEnv() []string {
	return append(os.Environ(),
		"UV_CACHE_DIR="+b.uvCache(),
		"UV_PYTHON_DOWNLOADS=never",
		"UV_LINK_MODE=copy",
		"HF_HUB_DISABLE_TELEMETRY=1",
		"HF_HUB_DISABLE_PROGRESS_BARS=1",
		"PATH="+b.binDir()+string(os.PathListSeparator)+os.Getenv("PATH"),
	)
}

// copyLog sends a tool's stderr to the install log.
func (b *bootstrapper) copyLog(reader io.Reader) {
	buffer := make([]byte, 32*1024)
	for {
		n, err := reader.Read(buffer)
		if n > 0 {
			b.writeLog(strings.TrimRight(string(buffer[:n]), "\n"))
		}
		if err != nil {
			return
		}
	}
}

func (b *bootstrapper) logWriter() io.Writer {
	b.logMu.Lock()
	defer b.logMu.Unlock()
	if b.log == nil {
		if err := os.MkdirAll(b.dataDir, 0o755); err != nil {
			return io.Discard
		}
		file, err := os.OpenFile(b.logPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return io.Discard
		}
		b.log = file
	}
	return b.log
}

func (b *bootstrapper) writeLog(line string) {
	w := b.logWriter()
	fmt.Fprintf(w, "%s %s\n", time.Now().Format("15:04:05"), line)
}

// --- helpers ---------------------------------------------------------------

func frac(value, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(value) / float64(total)
}

// humanBytes is the size shown in the setup screen.
func humanBytes(bytes int64) string {
	const gb = 1 << 30
	const mb = 1 << 20
	if bytes >= gb {
		return fmt.Sprintf("%.1f GB", float64(bytes)/gb)
	}
	return fmt.Sprintf("%d MB", bytes/mb)
}

func pathExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// dirHasFiles reports whether a folder holds at least one regular file.
func dirHasFiles(dir string) bool {
	found := false
	filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !entry.IsDir() {
			found = true
			return io.EOF
		}
		return nil
	})
	return found
}

// dirBytes is the size of the regular files in a folder tree.
func dirBytes(dir string) int64 {
	var total int64
	filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	return total
}

func lastLines(text string, count int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return strings.TrimSpace(strings.Join(lines, " "))
}

// extractTarGz unpacks an archive, dropping the folder prefix.
func extractTarGz(src, dst, prefix string) error {
	file, err := os.Open(src)
	if err != nil {
		return err
	}
	defer file.Close()
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gzipReader.Close()

	archive := tar.NewReader(gzipReader)
	for {
		header, err := archive.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(header.Name, prefix)
		if name == "" || strings.HasPrefix(name, "..") {
			continue
		}
		dest := filepath.Join(dst, filepath.FromSlash(name))
		if !strings.HasPrefix(dest, filepath.Clean(dst)+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe path in archive: %s", header.Name)
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return err
			}
			os.Remove(dest)
			if err := os.Symlink(header.Linkname, dest); err != nil {
				return err
			}
		case tar.TypeLink:
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return err
			}
			os.Remove(dest)
			if err := os.Link(filepath.Join(dst, filepath.FromSlash(strings.TrimPrefix(header.Linkname, prefix))), dest); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(header.Mode)&0o777)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, archive); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		}
	}
}

// extractTarGzFile writes one file out of a tarball.
func extractTarGzFile(src, base, dst string) error {
	file, err := os.Open(src)
	if err != nil {
		return err
	}
	defer file.Close()
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gzipReader.Close()

	archive := tar.NewReader(gzipReader)
	for {
		header, err := archive.Next()
		if err == io.EOF {
			return fmt.Errorf("%s is not in %s", base, filepath.Base(src))
		}
		if err != nil {
			return err
		}
		if header.Typeflag != tar.TypeReg || filepath.Base(header.Name) != base {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, archive); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	}
}

// extractZipEntry writes one file out of a zip.
func extractZipEntry(src, base, dst string) error {
	archive, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer archive.Close()
	for _, file := range archive.File {
		if file.FileInfo().IsDir() || filepath.Base(file.Name) != base {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			reader.Close()
			return err
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			reader.Close()
			return err
		}
		if _, err := io.Copy(out, reader); err != nil {
			out.Close()
			reader.Close()
			return err
		}
		reader.Close()
		return out.Close()
	}
	return fmt.Errorf("%s is not in %s", base, filepath.Base(src))
}
