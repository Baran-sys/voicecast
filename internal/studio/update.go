package studio

import (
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
	"strconv"
	"strings"
	"sync"
	"time"
)

// Version is the running application version (overridable at build time via -ldflags).
var Version = "0.1.0"

const defaultReleaseAPI = "https://api.github.com/repos/Rhaluk/voicecast/releases/latest"

// UpdateStatus describes the state of the background GitHub Releases updater.
type UpdateStatus struct {
	State      string  `json:"state"` // "idle", "checking", "available", "downloading", "installing", "upToDate", "error"
	Current    string  `json:"current"`
	Latest     string  `json:"latest"`
	Pct        float64 `json:"pct"`
	Downloaded int64   `json:"downloaded"`
	Total      int64   `json:"total"`
	Notes      string  `json:"notes"`
	Message    string  `json:"message"`
}

type ghAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type ghRelease struct {
	TagName    string    `json:"tag_name"`
	Name       string    `json:"name"`
	Body       string    `json:"body"`
	Draft      bool      `json:"draft"`
	Prerelease bool      `json:"prerelease"`
	Assets     []ghAsset `json:"assets"`
}

type updater struct {
	mu       sync.Mutex
	apiURL   string
	goos     string
	current  string
	status   UpdateStatus
	asset    *ghAsset
	emit     func(UpdateStatus)
	quit     func()
	applyFn  func(assetPath string) error
	client   *http.Client
	busy     bool
}

func newUpdater(emit func(UpdateStatus), quit func()) *updater {
	u := &updater{
		apiURL:  defaultReleaseAPI,
		goos:    runtime.GOOS,
		current: Version,
		status:  UpdateStatus{State: "idle", Current: Version},
		emit:    emit,
		quit:    quit,
		client:  &http.Client{Timeout: 20 * time.Minute},
	}
	return u
}

func (u *updater) snapshot() UpdateStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.status.Current == "" {
		u.status.Current = u.current
	}
	return u.status
}

func (u *updater) setStatus(st UpdateStatus) UpdateStatus {
	u.mu.Lock()
	if st.Current == "" {
		st.Current = u.current
	}
	u.status = st
	emit := u.emit
	u.mu.Unlock()
	if emit != nil {
		emit(st)
	}
	return st
}

// cleanVersion strips leading "v" and any pre-release/build suffix.
func cleanVersion(v string) (parts [3]int, pre string, ok bool) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if v == "" {
		return parts, "", false
	}
	if idx := strings.IndexByte(v, '+'); idx >= 0 {
		v = v[:idx]
	}
	if idx := strings.IndexByte(v, '-'); idx >= 0 {
		pre = v[idx+1:]
		v = v[:idx]
	}
	segs := strings.Split(v, ".")
	if len(segs) == 0 || len(segs) > 4 {
		return parts, "", false
	}
	for i := 0; i < len(segs) && i < 3; i++ {
		n, err := strconv.Atoi(segs[i])
		if err != nil || n < 0 {
			return parts, "", false
		}
		parts[i] = n
	}
	return parts, pre, true
}

// isNewerVersion reports whether candidate > current in semver order.
func isNewerVersion(candidate, current string) bool {
	ca, cPre, ok1 := cleanVersion(candidate)
	cu, uPre, ok2 := cleanVersion(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if ca[i] != cu[i] {
			return ca[i] > cu[i]
		}
	}
	// 0.2.0 > 0.2.0-rc1, while 0.2.0-rc1 is not newer than 0.2.0.
	return cPre == "" && uPre != ""
}

func pickReleaseAsset(assets []ghAsset, goos string) *ghAsset {
	var fallback *ghAsset
	for i := range assets {
		a := &assets[i]
		lower := strings.ToLower(a.Name)
		if a.BrowserDownloadURL == "" {
			continue
		}
		switch goos {
		case "darwin":
			if strings.HasSuffix(lower, ".dmg") {
				if strings.Contains(lower, "voicecast") {
					return a
				}
				if fallback == nil {
					fallback = a
				}
			}
		case "windows":
			if strings.HasSuffix(lower, ".exe") && !strings.Contains(lower, "webview2") {
				if strings.Contains(lower, "voicecast") {
					return a
				}
				if fallback == nil {
					fallback = a
				}
			}
		}
	}
	return fallback
}

func (u *updater) check(autoDownload bool) (UpdateStatus, error) {
	u.mu.Lock()
	if u.busy {
		st := u.status
		u.mu.Unlock()
		return st, nil
	}
	u.busy = true
	apiURL := u.apiURL
	goos := u.goos
	current := u.current
	u.mu.Unlock()

	finishBusy := func() {
		u.mu.Lock()
		u.busy = false
		u.mu.Unlock()
	}

	u.setStatus(UpdateStatus{State: "checking", Current: current})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		finishBusy()
		st := u.setStatus(UpdateStatus{State: "error", Current: current, Message: msg("Invalid update URL.", "Güncelleme adresi geçersiz.")})
		return st, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "VoiceCast/"+current)

	resp, err := u.client.Do(req)
	if err != nil {
		finishBusy()
		st := u.setStatus(UpdateStatus{State: "error", Current: current, Message: msg("Could not reach the update server.", "Güncelleme sunucusuna ulaşılamadı.")})
		return st, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		finishBusy()
		st := u.setStatus(UpdateStatus{State: "upToDate", Current: current, Latest: current})
		return st, nil
	}
	if resp.StatusCode != http.StatusOK {
		finishBusy()
		text := msg(
			fmt.Sprintf("Could not read GitHub release info (HTTP %d).", resp.StatusCode),
			fmt.Sprintf("GitHub sürüm bilgisi alınamadı (HTTP %d).", resp.StatusCode),
		)
		st := u.setStatus(UpdateStatus{State: "error", Current: current, Message: text})
		return st, errors.New(text)
	}

	var rel ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		finishBusy()
		st := u.setStatus(UpdateStatus{State: "error", Current: current, Message: msg("Could not parse release info.", "Sürüm yanıtı okunamadı.")})
		return st, err
	}

	latest := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v"), "V")
	if rel.Draft || rel.Prerelease || !isNewerVersion(rel.TagName, current) {
		finishBusy()
		if latest == "" {
			latest = current
		}
		st := u.setStatus(UpdateStatus{State: "upToDate", Current: current, Latest: latest})
		return st, nil
	}

	asset := pickReleaseAsset(rel.Assets, goos)
	if asset == nil {
		finishBusy()
		text := msg(
			fmt.Sprintf("Version v%s is available, but has no installer for this OS.", latest),
			fmt.Sprintf("Yeni sürüm (v%s) bulundu ancak bu işletim sistemi için kurulum paketi yok.", latest),
		)
		st := u.setStatus(UpdateStatus{State: "error", Current: current, Latest: latest, Message: text})
		return st, errors.New(text)
	}

	copied := *asset
	u.mu.Lock()
	u.asset = &copied
	u.mu.Unlock()

	notes := strings.TrimSpace(rel.Body)
	st := u.setStatus(UpdateStatus{
		State:   "available",
		Current: current,
		Latest:  latest,
		Total:   copied.Size,
		Notes:   notes,
	})

	if autoDownload {
		go func() {
			defer finishBusy()
			_ = u.downloadAndInstall(copied, latest, notes)
		}()
		return st, nil
	}

	finishBusy()
	return st, nil
}

func (u *updater) startInstall() error {
	u.mu.Lock()
	if u.busy {
		u.mu.Unlock()
		return nil
	}
	if u.asset == nil || u.status.Latest == "" {
		u.mu.Unlock()
		return errors.New(msg("no new release available to download", "indirilecek yeni sürüm bulunamadı"))
	}
	u.busy = true
	asset := *u.asset
	latest := u.status.Latest
	notes := u.status.Notes
	u.mu.Unlock()

	go func() {
		defer func() {
			u.mu.Lock()
			u.busy = false
			u.mu.Unlock()
		}()
		_ = u.downloadAndInstall(asset, latest, notes)
	}()
	return nil
}

func (u *updater) downloadAndInstall(asset ghAsset, latest, notes string) error {
	fail := func(msg string, err error) error {
		if err != nil && msg == "" {
			msg = err.Error()
		}
		u.setStatus(UpdateStatus{
			State:   "error",
			Current: u.current,
			Latest:  latest,
			Notes:   notes,
			Message: msg,
		})
		if err != nil {
			return err
		}
		return errors.New(msg)
	}

	u.setStatus(UpdateStatus{
		State:   "downloading",
		Current: u.current,
		Latest:  latest,
		Total:   asset.Size,
		Notes:   notes,
	})

	req, err := http.NewRequest(http.MethodGet, asset.BrowserDownloadURL, nil)
	if err != nil {
		return fail(msg("Invalid download URL.", "İndirme bağlantısı geçersiz."), err)
	}
	req.Header.Set("User-Agent", "VoiceCast/"+u.current)

	resp, err := u.client.Do(req)
	if err != nil {
		return fail(msg("Could not download the update package.", "Güncelleme paketi indirilemedi."), err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fail(msg(
			fmt.Sprintf("Could not download the update (HTTP %d).", resp.StatusCode),
			fmt.Sprintf("Güncelleme indirilemedi (HTTP %d).", resp.StatusCode),
		), nil)
	}

	total := resp.ContentLength
	if total <= 0 {
		total = asset.Size
	}

	ext := filepath.Ext(asset.Name)
	if ext == "" {
		if u.goos == "darwin" {
			ext = ".dmg"
		} else {
			ext = ".exe"
		}
	}
	tmpFile, err := os.CreateTemp("", "voicecast-update-*"+ext)
	if err != nil {
		return fail(msg("Could not create temporary update file.", "Geçici güncelleme dosyası oluşturulamadı."), err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		tmpFile.Close()
		if cleanupTmp {
			os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	buf := make([]byte, 64<<10)
	var downloaded int64
	lastEmit := time.Now()

	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := tmpFile.Write(buf[:n]); werr != nil {
				return fail(msg("Could not write update to disk.", "Güncelleme diske yazılamadı."), werr)
			}
			hasher.Write(buf[:n])
			downloaded += int64(n)
			if time.Since(lastEmit) >= 80*time.Millisecond || rerr == io.EOF {
				var pct float64
				if total > 0 {
					pct = clamp(float64(downloaded)/float64(total), 0, 1)
				}
				u.setStatus(UpdateStatus{
					State:      "downloading",
					Current:    u.current,
					Latest:     latest,
					Pct:        pct,
					Downloaded: downloaded,
					Total:      total,
					Notes:      notes,
				})
				lastEmit = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return fail(msg("Download connection was interrupted.", "İndirme bağlantısı kesildi."), rerr)
		}
	}

	if resp.ContentLength > 0 && downloaded != resp.ContentLength {
		return fail(msg("Downloaded file is incomplete.", "İndirilen dosya eksik kaldı."), nil)
	}
	if wantHex, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(asset.Digest)), "sha256:"); ok && wantHex != "" {
		gotHex := hex.EncodeToString(hasher.Sum(nil))
		if gotHex != wantHex {
			return fail(msg("Checksum verification (SHA-256) failed for the downloaded package.", "İndirilen paketin bütünlük doğrulaması (SHA-256) başarısız."), nil)
		}
	}
	if err := tmpFile.Close(); err != nil {
		return fail(msg("Could not finalize update file.", "Güncelleme dosyası kapatılamadı."), err)
	}

	u.setStatus(UpdateStatus{
		State:      "installing",
		Current:    u.current,
		Latest:     latest,
		Pct:        1,
		Downloaded: downloaded,
		Total:      max(total, downloaded),
		Notes:      notes,
		Message:    msg("Installing update and restarting…", "Güncelleme kuruluyor ve uygulama yeniden başlatılıyor…"),
	})

	cleanupTmp = false
	if u.applyFn != nil {
		if err := u.applyFn(tmpPath); err != nil {
			os.Remove(tmpPath)
			return fail(err.Error(), err)
		}
		return nil
	}

	exePath, err := os.Executable()
	if err == nil {
		if resolved, rerr := filepath.EvalSymlinks(exePath); rerr == nil {
			exePath = resolved
		}
	}
	if err != nil {
		os.Remove(tmpPath)
		return fail(msg("Could not locate running executable.", "Çalışan uygulama yolu bulunamadı."), err)
	}

	switch u.goos {
	case "darwin":
		if err := applyMacUpdate(tmpPath, exePath, u.quit); err != nil {
			return fail(err.Error(), err)
		}
	case "windows":
		if err := applyWindowsUpdate(tmpPath, exePath, u.quit); err != nil {
			return fail(err.Error(), err)
		}
	default:
		os.Remove(tmpPath)
		return fail(msg("Automatic installation is not supported on this OS.", "Otomatik kurulum bu işletim sisteminde desteklenmiyor."), nil)
	}
	return nil
}

// enclosingAppBundle returns the .app bundle path containing exePath on macOS,
// or "" when running outside an .app bundle.
func enclosingAppBundle(exePath string) string {
	dir := filepath.Clean(exePath)
	for {
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		if strings.HasSuffix(strings.ToLower(dir), ".app") {
			return dir
		}
		dir = parent
	}
}

func isDirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".voicecast-write-check-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

func applyMacUpdate(dmgPath, exePath string, quit func()) error {
	appBundle := enclosingAppBundle(exePath)
	// Never overwrite the Wails dev runner (.dev.app) or a bare test binary:
	// open the downloaded DMG in Finder instead.
	if appBundle == "" || strings.HasSuffix(strings.ToLower(appBundle), ".dev.app") {
		_ = exec.Command("open", dmgPath).Start()
		return errors.New(msg(
			"in-place replacement skipped in dev mode; opened downloaded DMG instead",
			"geliştirme modunda otomatik değiştirme atlandı; indirilen DMG açıldı",
		))
	}

	parentDir := filepath.Dir(appBundle)
	if !isDirWritable(parentDir) {
		_ = exec.Command("open", dmgPath).Start()
		return errors.New(msg(
			"application folder is not writable; opened downloaded DMG so you can drag it to Applications",
			"uygulama klasörüne yazma izni yok; indirilen DMG açıldı, Uygulamalar klasörüne sürükleyin",
		))
	}

	mntDir, err := os.MkdirTemp("", "voicecast-dmg-*")
	if err != nil {
		os.Remove(dmgPath)
		return errors.New(msg("could not create DMG mount directory", "DMG bağlama klasörü oluşturulamadı"))
	}
	defer os.Remove(mntDir)

	if out, err := exec.Command("hdiutil", "attach", dmgPath, "-nobrowse", "-readonly", "-mountpoint", mntDir).CombinedOutput(); err != nil {
		os.Remove(dmgPath)
		return fmt.Errorf("%s: %s", msg("could not mount downloaded DMG", "indirilen DMG açılamadı"), strings.TrimSpace(string(out)))
	}
	detach := func() {
		_ = exec.Command("hdiutil", "detach", mntDir, "-force").Run()
	}

	entries, err := os.ReadDir(mntDir)
	if err != nil {
		detach()
		os.Remove(dmgPath)
		return errors.New(msg("could not read DMG contents", "DMG içeriği okunamadı"))
	}
	var srcApp string
	for _, e := range entries {
		if strings.HasSuffix(strings.ToLower(e.Name()), ".app") {
			candidate := filepath.Join(mntDir, e.Name())
			if info, err := os.Stat(filepath.Join(candidate, "Contents", "MacOS")); err == nil && info.IsDir() {
				srcApp = candidate
				break
			}
		}
	}
	if srcApp == "" {
		detach()
		os.Remove(dmgPath)
		return errors.New(msg("no valid .app bundle found inside DMG", "DMG içinde geçerli bir .app paketi bulunamadı"))
	}

	stagedApp := filepath.Join(parentDir, fmt.Sprintf(".voicecast-staged-%d.app", os.Getpid()))
	os.RemoveAll(stagedApp)
	if out, err := exec.Command("ditto", srcApp, stagedApp).CombinedOutput(); err != nil {
		detach()
		os.RemoveAll(stagedApp)
		os.Remove(dmgPath)
		return fmt.Errorf("%s: %s", msg("could not copy updated app", "yeni sürüm kopyalanamadı"), strings.TrimSpace(string(out)))
	}
	detach()
	os.Remove(dmgPath)

	_ = exec.Command("xattr", "-cr", stagedApp).Run()

	script := `pid="$1"; target="$2"; staged="$3"
i=0
while kill -0 "$pid" 2>/dev/null && [ "$i" -lt 150 ]; do
  sleep 0.1
  i=$((i + 1))
done
rm -rf "$target" && mv "$staged" "$target" && open "$target"
`
	cmd := exec.Command("/bin/sh", "-c", script, "--", strconv.Itoa(os.Getpid()), appBundle, stagedApp)
	if err := cmd.Start(); err != nil {
		os.RemoveAll(stagedApp)
		return fmt.Errorf("%s: %w", msg("could not start restart helper", "yeniden başlatma betiği çalıştırılamadı"), err)
	}
	_ = cmd.Process.Release()

	if quit != nil {
		go func() {
			time.Sleep(250 * time.Millisecond)
			quit()
		}()
	}
	return nil
}

func applyWindowsUpdate(newExePath, currentExePath string, quit func()) error {
	f, err := os.Open(newExePath)
	if err != nil {
		os.Remove(newExePath)
		return errors.New(msg("could not read downloaded executable", "indirilen exe okunamadı"))
	}
	var magic [2]byte
	_, rerr := io.ReadFull(f, magic[:])
	f.Close()
	if rerr != nil || magic[0] != 'M' || magic[1] != 'Z' {
		os.Remove(newExePath)
		return errors.New(msg("downloaded file is not a valid Windows executable", "indirilen dosya geçerli bir Windows uygulaması değil"))
	}

	scriptFile, err := os.CreateTemp("", "voicecast-updater-*.cmd")
	if err != nil {
		os.Remove(newExePath)
		return errors.New(msg("could not create updater script", "güncelleme betiği oluşturulamadı"))
	}
	scriptPath := scriptFile.Name()
	// Note: timeout.exe fails immediately on Windows when stdin is redirected to
	// NUL by os/exec; ping -n 2 127.0.0.1 waits ~1 s reliably without a console.
	bat := "@echo off\r\n" +
		"setlocal\r\n" +
		"set \"SRC=%~1\"\r\n" +
		"set \"DST=%~2\"\r\n" +
		"for /L %%i in (1,1,60) do (\r\n" +
		"    move /Y \"%SRC%\" \"%DST%\" >nul 2>&1 && goto launched\r\n" +
		"    ping -n 2 127.0.0.1 >nul 2>&1\r\n" +
		")\r\n" +
		"exit /b 1\r\n" +
		":launched\r\n" +
		"start \"\" \"%DST%\"\r\n" +
		"del \"%~f0\"\r\n"
	if _, err := scriptFile.WriteString(bat); err != nil {
		scriptFile.Close()
		os.Remove(scriptPath)
		os.Remove(newExePath)
		return errors.New(msg("could not write updater script", "güncelleme betiği yazılamadı"))
	}
	scriptFile.Close()

	cmd := exec.Command("cmd.exe", "/C", scriptPath, newExePath, currentExePath)
	if err := cmd.Start(); err != nil {
		os.Remove(scriptPath)
		os.Remove(newExePath)
		return fmt.Errorf("%s: %w", msg("could not start updater", "güncelleme başlatılamadı"), err)
	}
	_ = cmd.Process.Release()

	if quit != nil {
		go func() {
			time.Sleep(250 * time.Millisecond)
			quit()
		}()
	}
	return nil
}
