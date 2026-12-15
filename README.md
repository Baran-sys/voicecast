# VoiceCast

**English** | [Türkçe](README.tr.md)

A desktop dubbing studio for dubbing artists that runs locally, built with Go, [Wails 3](https://v3.wails.io) and Svelte 5; all audio processing happens directly on your computer.

> **Interface language:** English by default. Pick **Türkçe** from the selector in the top bar to use the app in Turkish; the choice is remembered. The Turkish README is at [README.tr.md](README.tr.md).

![The VoiceCast studio in the default English interface](docs/voicecast.png)

*The studio in the default English interface. Pick **Türkçe** from the selector at the top right to switch the whole app to Turkish.*

## Features

- **Range selection:** Analyzes only the part of the video or audio you choose.
- **Source separation and transcript:** Separates the background sound, turns speech into text and groups characters automatically.
- **Splitting simultaneous speakers:** Splits overlapping speech into character channels; you can listen to a single character in sync with the video.
- **Manual editing:** Edit line ranges, text and character assignments; add and merge characters.
- **Recording, similarity and voice conversion:** Record with a live level meter or load an external audio file, measure voice similarity to characters and convert the voice to a target character.
- **Audio editing and export:** Export the dubbed video/audio, a timestamped transcript and character voices with effects such as trim, speed, pitch, echo and noise reduction.
- **Project packaging (.zip):** Shares the selected scene, audio, recordings, transcript and the models used in a single `.zip` file.

## Download and Installation

The release download contains **only the app**. The audio engine is Python code in this repository, so the app and the project folder are needed together.

### 1. Download the App

- **macOS:** [download voicecast.dmg](https://github.com/Rhaluk/voicecast/releases/latest/download/voicecast.dmg) — open it and drag `voicecast.app` into the **Applications** folder.
- **Windows:** [download voicecast.exe](https://github.com/Rhaluk/voicecast/releases/latest/download/voicecast.exe) — download it and run it directly.

### 2. Get the Project Folder (Python Engine)

```sh
git clone https://github.com/Rhaluk/voicecast.git
cd voicecast
```

You can also put the downloaded app into this folder; then the app finds the engine by itself. If you keep the app in `Applications` (or anywhere else), point `VOICECAST_HOME` at this folder — see step 4.

### 3. Audio Engine (Python) Setup

The app uses a local Python environment and `ffmpeg` for audio processing. Run the following commands once in the project folder you cloned:

**macOS:**
```sh
brew install ffmpeg uv
uv venv --python 3.12 .venv
uv pip install --python .venv/bin/python -r engine/requirements.txt
uv pip install --python .venv/bin/python --no-deps clearvoice==0.1.2 speechbrain>=1.1
```

**Windows (PowerShell):**
```powershell
winget install Gyan.FFmpeg astral-sh.uv
uv venv --python 3.12 .venv
uv pip install --python .venv\Scripts\python.exe -r engine\requirements.txt
uv pip install --python .venv\Scripts\python.exe --no-deps clearvoice==0.1.2 speechbrain>=1.1
```

Allow about 4 GB of free disk space: the Python environment and caches take roughly 1.5–3 GB, and the models used by the first analysis are downloaded on demand (up to about 2.5 GB).

### 4. Point the App at the Project Folder

The app looks for `engine/worker.py` in the current folder, next to the app, and in the folder named by `VOICECAST_HOME`. A terminal `export` is **not** seen by an app started from Finder or the Start menu, so use one of these:

- **Recommended:** keep `voicecast.app` (or `voicecast.exe`) inside the cloned project folder.
- **macOS, app in `/Applications`:** set the variable for GUI apps and launch again:
  ```sh
  launchctl setenv VOICECAST_HOME "$HOME/voicecast"
  ```
- **Windows, app elsewhere:**
  ```powershell
  setx VOICECAST_HOME "C:\path\to\voicecast"
  ```
  then sign out and in again (or restart Explorer) and start the app.

If the engine folder or `.venv` cannot be found, the app shows a message on its start screen.

### 5. First Launch

The current release is not signed or notarized yet:

- **macOS:** double-clicking may be blocked by Gatekeeper. Right-click the app and choose **Open**, or run
  ```sh
  xattr -dr com.apple.quarantine /Applications/voicecast.app
  ```
- **Windows:** SmartScreen may warn. Choose **More info → Run anyway**.

## Development and Packaging

To run from source or build your own `.dmg` / `.exe` package you need Go 1.26+, Node 20.19+ (or 22.12+), and the [Wails 3 CLI](https://v3.wails.io):

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@latest
wails3 dev                       # run in development mode
wails3 task darwin:package:dmg   # build bin/voicecast.dmg for macOS
wails3 task windows:build        # build bin/voicecast.exe for Windows
```

## Models

Models are downloaded automatically on the first analysis; there is nothing to install by hand:

- **Demucs** (`htdemucs`, ~84 MB) separates the background.
- **faster-whisper** (`large-v3-turbo`, ~1.6 GB) turns speech into text.
- **WeSpeaker ResNet34** (~27 MB) builds voice prints and voice similarity.
- **MossFormer2** (~640 MB) splits people who speak at the same time.

One default is different: the overlap detector `pyannote/speaker-diarization-community-1` (~34 MB) is a **gated** Hugging Face model. Analysis also works without it, but then every second of speech is separated instead of only the overlapping parts — much slower, and the ~640 MB MossFormer2 model is downloaded even when nobody speaks at the same time.

To use the overlap detector, accept the model's terms on [huggingface.co/pyannote/speaker-diarization-community-1](https://huggingface.co/pyannote/speaker-diarization-community-1), then log in with the CLI inside the project folder:

```sh
.venv/bin/hf auth login            # Windows: .venv\Scripts\hf auth login
```

If you want, you can choose different Hugging Face models or external models in a local folder from the **Settings** screen.

| Task | Default / Supported Tools |
| --- | --- |
| Background separation | [Demucs](https://github.com/adefossez/demucs) (`htdemucs`) |
| Transcript | [faster-whisper](https://github.com/SYSTRAN/faster-whisper), Hugging Face Transformers (Whisper) |
| Voice print and similarity | [WeSpeaker ResNet34](https://huggingface.co/pyannote/wespeaker-voxceleb-resnet34-LM), `pyannote/embedding`, [SpeechBrain](https://github.com/speechbrain/speechbrain), ONNX |
| Overlap separation | [MossFormer2](https://huggingface.co/alibabasglab/MossFormer2_SS_16K), [SpeechBrain SepFormer](https://github.com/speechbrain/speechbrain) |
| Voice conversion | [coqui-tts](https://github.com/idiap/coqui-ai-TTS) (kNN-VC, OpenVoice v2, FreeVC) |
| Trim, effects, mix | `ffmpeg` |

> The legacy `pyannote/embedding` model (only used if you select it) also requires Hugging Face approval.

## Contributing

Bug reports, feature ideas and code contributions are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) explains what to include in a bug report or feature request, and lists popular models that could be added or tested. Issues and pull requests in English or Turkish are both fine.

## License

This project is licensed under the [MIT License](LICENSE).
