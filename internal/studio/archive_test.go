package studio

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// archiveProjectDir makes a small analyzed project on disk.
func archiveProjectDir(t *testing.T) (string, *Project) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"audio.wav": "a", "vocals.wav": "v", "background.wav": "b", "source.wav": "s",
		"video.mp4": "video", "preview.mp4": "whole", "characters/c1.wav": "ref",
		"tracks/c1.flac": "track", "takes/t1.wav": "take", "takes/tfree.wav": "probe", "voiceprints.json": "{}",
		// rebuilt on demand, so never packed
		"clips/c1-0-1000-1.wav": "clip", "tracks/cache/x.npy": "cache", "preview.wav": "p", "export.wav": "e",
	}
	for name, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := &Project{
		ID: "20260101-000000-aaaa", Name: "Sahne", Source: "/Users/someone/sahne.mp4", Duration: 10,
		Video: "video.mp4", Preview: "preview.mp4", SourceDuration: 20, RangeStart: 5, RangeEnd: 15, Analyzed: true, Channels: true,
		Characters: []Character{{ID: "c1", Name: "Ali", Seconds: 3, Reference: "characters/c1.wav", Track: "tracks/c1.flac"}, {ID: "c2", Name: "Veli", Added: true}},
		Lines: []Line{
			{ID: "l1", CharacterID: "c1", Start: 0, End: 2, Text: "Merhaba dünya", TakeID: "t1"},
			{ID: "l2", CharacterID: "c1", Start: 2, End: 4, Text: "İyi misin"},
		},
		Takes: []Take{
			{ID: "t1", LineID: "l1", TargetID: "c1", Raw: "takes/t1.wav"},
			{ID: "tfree", LineID: "", TargetID: "c1", Raw: "takes/tfree.wav"},
		},
	}
	return dir, p
}

func packed(t *testing.T) (zipPath string, p *Project) {
	t.Helper()
	dir, p := archiveProjectDir(t)
	zipPath = filepath.Join(t.TempDir(), "sahne.zip")
	if err := writeArchive(dir, p, zipPath); err != nil {
		t.Fatal(err)
	}
	return zipPath, p
}

// rewrite copies a zip, letting change edit its entries (name -> content).
func rewrite(t *testing.T, src string, change func(entries map[string][]byte)) string {
	t.Helper()
	zr, err := zip.OpenReader(src)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	entries := map[string][]byte{}
	var order []string
	for _, f := range zr.File {
		rc, _ := f.Open()
		var b bytes.Buffer
		b.ReadFrom(rc)
		rc.Close()
		entries[f.Name] = b.Bytes()
		order = append(order, f.Name)
	}
	change(entries)
	out := filepath.Join(t.TempDir(), "bad.zip")
	f, _ := os.Create(out)
	zw := zip.NewWriter(f)
	seen := map[string]bool{}
	for _, name := range append(order, sortedKeys(entries)...) {
		data, ok := entries[name]
		if !ok || seen[name] {
			continue
		}
		seen[name] = true
		w, _ := zw.Create(name)
		w.Write(data)
	}
	zw.Close()
	f.Close()
	return out
}

func relist(t *testing.T, entries map[string][]byte, edit func(m *ArchiveManifest)) {
	t.Helper()
	m := &ArchiveManifest{}
	if err := json.Unmarshal(entries[archiveManifest], m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	entries[archiveManifest], _ = json.Marshal(m)
}

func TestArchiveRoundTrip(t *testing.T) {
	zipPath, p := packed(t)

	zr, _ := zip.OpenReader(zipPath)
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	zr.Close()
	for _, want := range []string{"voicecast.json", "project.json", "video.mp4", "audio.wav", "vocals.wav", "background.wav", "takes/t1.wav", "takes/tfree.wav", "characters/c1.wav"} {
		if !names[want] {
			t.Errorf("%s missing from %v", want, names)
		}
	}
	for _, skipped := range []string{"source.wav", "preview.mp4", "clips/c1-0-1000-1.wav", "tracks/cache/x.npy", "preview.wav", "export.wav"} {
		if names[skipped] {
			t.Errorf("%s must not be packed", skipped)
		}
	}

	s := &store{root: t.TempDir()}
	got, err := s.importArchive(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID == p.ID || !validID.MatchString(got.ID) {
		t.Fatalf("a new id is needed: %q", got.ID)
	}
	if got.Source != "" || got.Preview != "" {
		t.Fatalf("original source and uncut preview must not travel: source=%q preview=%q", got.Source, got.Preview)
	}
	if got.SourceDuration != 10 || got.RangeStart != 0 || got.RangeEnd != 10 {
		t.Fatalf("packed range must describe the cut scene [0, 10]: %+v", got)
	}
	if got.Name != "Sahne" || len(got.Characters) != 2 || len(got.Lines) != 2 || len(got.Takes) != 2 || got.Lines[0].TakeID != "t1" {
		t.Fatalf("script changed: %+v", got)
	}
	loaded, err := s.load(got.ID)
	if err != nil || loaded.Name != "Sahne" {
		t.Fatalf("not saved: %v", err)
	}
	dir, _ := s.dir(got.ID)
	if data, err := os.ReadFile(filepath.Join(dir, "takes", "t1.wav")); err != nil || string(data) != "take" {
		t.Fatalf("recording lost: %q %v", data, err)
	}
	if list, _ := s.list(); len(list) != 1 {
		t.Fatalf("the project list must show one project: %+v", list)
	}
	// No leftovers of the unpacking.
	entries, _ := os.ReadDir(s.root)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".import-") {
			t.Fatalf("leftover %s", e.Name())
		}
	}
	// Importing twice makes two projects.
	if again, err := s.importArchive(zipPath); err != nil || again.ID == got.ID {
		t.Fatalf("second import: %v", err)
	}
}

func TestArchiveSummaryCountsText(t *testing.T) {
	_, p := archiveProjectDir(t)
	sum := summarize(p)
	// "Merhaba dünya" 12 letters, "İyi misin" 8.
	if sum.Lines != 2 || sum.Words != 4 || sum.Letters != 20 || sum.Takes != 2 || !sum.HasVideo {
		t.Fatalf("summary: %+v", sum)
	}
	if c := sum.Characters[0]; c.ID != "c1" || c.Lines != 2 || c.Letters != 20 {
		t.Fatalf("character: %+v", c)
	}
	if c := sum.Characters[1]; c.Lines != 0 || c.Letters != 0 {
		t.Fatalf("character without lines: %+v", c)
	}
}

func TestExportRefusesBrokenProject(t *testing.T) {
	dir, p := archiveProjectDir(t)
	os.Remove(filepath.Join(dir, "takes", "t1.wav"))
	if err := writeArchive(dir, p, filepath.Join(t.TempDir(), "x.zip")); err == nil {
		t.Fatal("a recording is missing; the pack must be refused")
	}
}

func TestBadArchivesAreRefused(t *testing.T) {
	good, _ := packed(t)
	notZip := filepath.Join(t.TempDir(), "x.zip")
	os.WriteFile(notZip, []byte("bu bir zip değil"), 0o644)
	empty := filepath.Join(t.TempDir(), "e.zip")
	os.WriteFile(empty, nil, 0o644)
	truncated := filepath.Join(t.TempDir(), "t.zip")
	data, _ := os.ReadFile(good)
	os.WriteFile(truncated, data[:len(data)/2], 0o644)

	setProject := func(entries map[string][]byte, edit func(p *Project)) {
		p := &Project{}
		json.Unmarshal(entries[archiveProject], p)
		edit(p)
		entries[archiveProject], _ = json.MarshalIndent(p, "", " ")
		sum := sha256.Sum256(entries[archiveProject])
		relist(t, entries, func(m *ArchiveManifest) {
			for i := range m.Files {
				if m.Files[i].Path == archiveProject {
					m.Files[i].SHA256, m.Files[i].Size = hex.EncodeToString(sum[:]), int64(len(entries[archiveProject]))
				}
			}
		})
	}

	cases := map[string]struct {
		path string
		want string
	}{
		"not a zip":  {notZip, "not a valid zip"},
		"empty file": {empty, "not a valid zip"},
		"truncated":  {truncated, "zip"},
		"missing file": {rewrite(t, good, func(e map[string][]byte) {
			delete(e, "takes/t1.wav")
		}), "missing from the package"},
		"tampered content": {rewrite(t, good, func(e map[string][]byte) {
			e["video.mp4"] = []byte("evil")
		}), "video.mp4"},
		"tampered same size": {rewrite(t, good, func(e map[string][]byte) {
			e["video.mp4"] = []byte("vidXo")
		}), "checksum"},
		"extra file": {rewrite(t, good, func(e map[string][]byte) {
			e["extra.bin"] = []byte("x")
		}), "is not in the list"},
		"no manifest": {rewrite(t, good, func(e map[string][]byte) {
			delete(e, archiveManifest)
		}), "not a VoiceCast project package"},
		"wrong format": {rewrite(t, good, func(e map[string][]byte) {
			relist(t, e, func(m *ArchiveManifest) { m.Format = "baska" })
		}), "not a VoiceCast project package"},
		"newer version": {rewrite(t, good, func(e map[string][]byte) {
			relist(t, e, func(m *ArchiveManifest) { m.Version = 99 })
		}), "Update the app"},
		"broken manifest": {rewrite(t, good, func(e map[string][]byte) {
			e[archiveManifest] = []byte("{bozuk")
		}), "voicecast.json is corrupt"},
		"escaping name": {rewrite(t, good, func(e map[string][]byte) {
			e["../kacis.txt"] = []byte("x")
			relist(t, e, func(m *ArchiveManifest) {
				m.Files = append(m.Files, ArchiveFile{Path: "../kacis.txt", Size: 1, SHA256: "00"})
			})
		}), "unsafe"},
		"absolute name": {rewrite(t, good, func(e map[string][]byte) {
			e["/etc/passwd"] = []byte("x")
		}), "unsafe"},
		"broken project json": {rewrite(t, good, func(e map[string][]byte) {
			e[archiveProject] = []byte("{")
			sum := sha256.Sum256(e[archiveProject])
			relist(t, e, func(m *ArchiveManifest) {
				for i := range m.Files {
					if m.Files[i].Path == archiveProject {
						m.Files[i].SHA256, m.Files[i].Size = hex.EncodeToString(sum[:]), 1
					}
				}
			})
		}), "project.json is corrupt"},
		"line of unknown character": {rewrite(t, good, func(e map[string][]byte) {
			setProject(e, func(p *Project) { p.Lines[0].CharacterID = "c9" })
		}), "character that does not exist"},
		"take of unknown line": {rewrite(t, good, func(e map[string][]byte) {
			setProject(e, func(p *Project) { p.Takes[0].LineID = "l9" })
		}), "line that does not exist"},
		"points at missing file": {rewrite(t, good, func(e map[string][]byte) {
			setProject(e, func(p *Project) { p.Video = "yok.mp4" })
		}), "is not in the package"},
		"points outside": {rewrite(t, good, func(e map[string][]byte) {
			setProject(e, func(p *Project) { p.Characters[0].Track = "../../etc/passwd" })
		}), "unsafe path"},
		"line backwards": {rewrite(t, good, func(e map[string][]byte) {
			setProject(e, func(p *Project) { p.Lines[1].Start, p.Lines[1].End = 5, 1 })
		}), "invalid range"},
		"not analyzed": {rewrite(t, good, func(e map[string][]byte) {
			setProject(e, func(p *Project) { p.Analyzed = false })
		}), "not analyzed"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := &store{root: t.TempDir()}
			p, err := s.importArchive(c.path)
			if err == nil {
				t.Fatalf("accepted: %+v", p)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q does not mention %q", err, c.want)
			}
			// Nothing is left behind by a refused archive.
			if entries, _ := os.ReadDir(s.root); len(entries) != 0 {
				t.Fatalf("leftovers: %v", entries)
			}
			if list, _ := s.list(); len(list) != 0 {
				t.Fatalf("project listed: %+v", list)
			}
		})
	}
	// The escaping file must not have been written anywhere.
	if _, err := os.Stat(filepath.Join(os.TempDir(), "kacis.txt")); err == nil {
		t.Fatal("escaped the folder")
	}
}

func TestArchiveRecordsModelsAndWarnsWhenMissing(t *testing.T) {
	dir, p := archiveProjectDir(t)
	// Legacy project without p.Models set directly, but voiceprints.json and Method present.
	p.Method = "pyannote/speaker-diarization-community-1"
	p.Models = ProjectModels{
		Transcribe: "missing-org/custom-whisper",
		Separator:  "missing-org/custom-separator",
	}
	vpJSON := `{"model":"/Users/other-user/Models/custom-wespeaker","prints":{"c1":[1,0]}}`
	if err := os.WriteFile(filepath.Join(dir, "voiceprints.json"), []byte(vpJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	zipPath := filepath.Join(t.TempDir(), "models.zip")
	if err := writeArchive(dir, p, zipPath); err != nil {
		t.Fatal(err)
	}

	// Verify voicecast.json manifest inside the zip carries all 4 model names.
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest ArchiveManifest
	for _, f := range zr.File {
		if f.Name == archiveManifest {
			data, _ := readEntry(f, maxManifestSize)
			if err := json.Unmarshal(data, &manifest); err != nil {
				t.Fatal(err)
			}
		}
	}
	zr.Close()

	if manifest.Models.Transcribe != "missing-org/custom-whisper" ||
		manifest.Models.Embedding != "/Users/other-user/Models/custom-wespeaker" ||
		manifest.Models.Separator != "missing-org/custom-separator" ||
		manifest.Models.Pipeline != "pyannote/speaker-diarization-community-1" {
		t.Fatalf("manifest models not recorded: %+v", manifest.Models)
	}

	// Isolate HF cache so none of the fake models exist locally.
	t.Setenv("HF_HUB_CACHE", t.TempDir())
	var svc Service
	if err := svc.init(t.TempDir(), ""); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	imported, err := svc.ImportProject(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"is not installed on your computer",
		"transcript: missing-org/custom-whisper",
		"voice print: custom-wespeaker [local folder: /Users/other-user/Models/custom-wespeaker]",
		"overlap separation: missing-org/custom-separator",
		"diarization pipeline: pyannote/speaker-diarization-community-1",
	} {
		if !strings.Contains(imported.Notice, want) {
			t.Fatalf("notice %q missing %q", imported.Notice, want)
		}
	}

	// Now simulate all project models being installed in a local model folder:
	// opening must succeed with zero warning even if Settings selects other models.
	modelRoot := t.TempDir()
	write := func(rel, content string) {
		full := filepath.Join(modelRoot, rel)
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, []byte(content), 0o644)
	}
	write("my-whisper/model.bin", "x")
	write("my-whisper/vocabulary.txt", "x")
	write("my-whisper/config.json", `{"alignment_heads":[]}`)
	write("my-wespeaker/wespeaker_model.onnx", "x")
	write("my-sepformer/hyperparams.yaml", "MaskNet: !new:speechbrain.lobes.models.dual_path.Dual_Path_Model\n")
	write("my-sepformer/encoder.ckpt", "x")
	write("my-sepformer/decoder.ckpt", "x")
	write("my-sepformer/masknet.ckpt", "x")

	if _, err := svc.SaveSettings(Settings{ModelFolders: []string{modelRoot}}); err != nil {
		t.Fatal(err)
	}

	dir2, p2 := archiveProjectDir(t)
	p2.Models = ProjectModels{
		Transcribe: filepath.Join(modelRoot, "my-whisper"),
		Embedding:  filepath.Join(modelRoot, "my-wespeaker"),
		Separator:  filepath.Join(modelRoot, "my-sepformer"),
	}
	vp2 := `{"model":"` + filepath.ToSlash(filepath.Join(modelRoot, "my-wespeaker")) + `","prints":{"c1":[1,0]}}`
	os.WriteFile(filepath.Join(dir2, "voiceprints.json"), []byte(vp2), 0o644)
	zipPath2 := filepath.Join(t.TempDir(), "installed.zip")
	if err := writeArchive(dir2, p2, zipPath2); err != nil {
		t.Fatal(err)
	}

	imported2, err := svc.ImportProject(zipPath2)
	if err != nil {
		t.Fatal(err)
	}
	if imported2.Notice != "" {
		t.Fatalf("expected no warning when all project models are installed, got: %q", imported2.Notice)
	}
}

func TestImportAutomaticallyReprintsMissingVoiceprintModel(t *testing.T) {
	ffmpegOrSkip(t)
	home := findHome()
	if home == "" {
		t.Skip("engine home not found")
	}
	if _, err := os.Stat(filepath.Join(home, "models", "pyannote-embedding", "pytorch_model.bin")); err != nil {
		t.Skip("bundled pyannote-embedding not present")
	}

	dir, p := archiveProjectDir(t)
	// Replace dummy characters/c1.wav with real 2 s audible waveform so the real embedder can compute a voiceprint.
	refWav := filepath.Join(dir, "characters", "c1.wav")
	if err := ffmpeg("-f", "lavfi", "-i", "sine=frequency=220:duration=2.0", "-ac", "1", "-ar", "16000", refWav); err != nil {
		t.Fatal(err)
	}
	p.Models = ProjectModels{
		Embedding: "/Users/another-person/Models/nonexistent-wespeaker",
	}
	os.WriteFile(filepath.Join(dir, "voiceprints.json"),
		[]byte(`{"model":"/Users/another-person/Models/nonexistent-wespeaker","prints":{"c1":[1,0]}}`), 0o644)

	zipPath := filepath.Join(t.TempDir(), "foreign-model.zip")
	if err := writeArchive(dir, p, zipPath); err != nil {
		t.Fatal(err)
	}

	// Isolate HF cache so only bundled pyannote/embedding is installed on this machine.
	t.Setenv("HF_HUB_CACHE", t.TempDir())
	t.Setenv("HF_HUB_OFFLINE", "1")
	var svc Service
	if err := svc.init(t.TempDir(), home); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.SaveSettings(Settings{EmbeddingModel: "pyannote/embedding"}); err != nil {
		t.Fatal(err)
	}

	imported, err := svc.ImportProject(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(imported.Notice, "nonexistent-wespeaker") ||
		!strings.Contains(imported.Notice, "pyannote/embedding model for voice similarity") {
		t.Fatalf("unexpected notice: %q", imported.Notice)
	}
	if imported.Models.Embedding != "pyannote/embedding" {
		t.Fatalf("project model was not switched: %+v", imported.Models)
	}

	// Now run a real voice similarity test (AddTakeFromFile with empty lineID) using c1.wav:
	// it must succeed without error and produce a 1.0 (100%) match against c1.
	importedDir, _ := svc.store.dir(imported.ID)
	afterMatch, err := svc.AddTakeFromFile(imported.ID, "", "", filepath.Join(importedDir, "characters", "c1.wav"), false, "knnvc")
	if err != nil {
		t.Fatalf("AddTakeFromFile after automatic reprint failed: %v", err)
	}
	newest := afterMatch.Takes[len(afterMatch.Takes)-1]
	if len(newest.Matches) != 1 || newest.Matches[0].CharacterID != "c1" || newest.Matches[0].Score < 0.99 {
		t.Fatalf("expected 100%% match on c1 after reprint, got: %+v (warning=%q)", newest.Matches, newest.Warning)
	}
}
