# Contributing to VoiceCast

Thanks for wanting to help. VoiceCast is a small project, so the most useful contributions are well-written **bug reports**, **feature requests**, and — for the popular models people ask about — help adding or testing new models.

Issues and pull requests in **English or Turkish** are welcome.

## Before you open an issue

- Use the latest [release](https://github.com/Rhaluk/voicecast/releases/latest) or the latest `main`.
- Search the existing open and closed issues first; add a comment instead of opening a duplicate.
- Run **Settings → Audio engine → Reinstall / repair** and attach `install.log` if the engine would not install. When you run from a checkout, check the setup steps in the [README](README.md) (engine folder, `.venv`, `ffmpeg`).
- Keep it to **one problem per issue**. Do not bundle several bugs into one report.
- Do not attach films or other copyrighted media you do not own. A short synthetic clip or the smallest excerpt that shows the problem is enough.
- Remove personal data from logs, screenshots and file names.

## Reporting a bug

Use a specific title, for example:

> `[Analysis] stuck at 45% on a 2-minute clip`

Please include:

1. **Version and system:** VoiceCast version (release or commit), operating system and version, CPU/GPU if it matters (Apple silicon, NVIDIA, ...).
2. **Installation:** whether the app installed its engine (Settings → Audio engine shows the state and the folder), and whether you run from a checkout with `VOICECAST_HOME` and `.venv` instead.
3. **Steps to reproduce:** numbered steps, what you expected, and what happened instead.
4. **The exact message:** the toast/error text or a screenshot of the window.
5. **The engine log:** this is usually the most valuable part:
   - macOS: `~/Library/Application Support/voicecast/engine.log`
   - Windows: `%AppData%\voicecast\engine.log`
   - Linux: `~/.config/voicecast/engine.log`

   Attach the file (it can be long) or paste the lines around the failure.
6. **Relevant settings:** selected models (transcript, voice print, overlap separation), speech language, compute device (`auto`/CPU/GPU), number of characters, and the analyzed range.
7. **Media details:** container/codec (mp4, mov, mkv, wav, mp3), duration, mono/stereo, sample rate. If you can share a minimal file, mention it.

## Requesting a feature

- Start with the **problem**: what are you trying to do, and where does the app get in the way? Describe your current workaround if you have one.
- Describe the behavior you would like and why it fits a dubbing workflow.
- Keep it to one request per issue. Small mockups or screenshots are welcome.
- Say whether you can help implement or test it.
- New ML models are welcome as contributions, but they must fit the app: license-compatible with MIT, a sensible download size, acceptable speed on CPU and GPU, and no mandatory Hugging Face approval for defaults (see below).

### Ideas: popular models you could help add

These are frequent suggestions, not commitments. Check each model's license (<https://huggingface.co/docs/hub/models-the-hub>) and size before proposing it.

| Task | Popular models worth exploring | Notes |
| --- | --- | --- |
| Speech to text | Whisper `large-v3`, `distil-whisper`, NVIDIA Parakeet/NeMo | `faster-whisper` is the current default; check Turkish/other-language quality and speed |
| Background separation | Demucs v4 variants, MDX-Net, BS-RoFormer, Mel-Band RoFormer | currently `htdemucs`; compare bleed and voice quality |
| Diarization and voice prints | pyannote 3.1 / `speaker-diarization-community-1`, WeSpeaker, TitaNet, ECAPA-TDNN, CAM++, ERes2Net, ReDimNet | a diarization pipeline may be gated on Hugging Face; keep the default path approval-free |
| Overlap / simultaneous speech | MossFormer2 (current), SepFormer, ConvTasNet, TF-GridNet | measure quality on two-speaker overlaps and memory use |
| Voice conversion | kNN-VC (current), OpenVoice v2, FreeVC, RVC, Seed-VC, Diff-HierVC | the app stores a raw take and a converted take; conversion must preserve timing and acting |
| Noise reduction / cleanup | DeepFilterNet, RNNoise | could replace or complement the current `ffmpeg`-based noise reduction |

If you want to implement one, open a feature request titled `[Model] <name>` with the model link, size, license, and which task it improves. The model loading hooks live in `engine/worker.py` (and `engine/channels.py` for separation), and the choices shown in the app are described in `internal/studio/settings.go`.

## Code changes

Code contributions are welcome too: keep pull requests small and focused, explain what you tested (`go test ./...`, the frontend build, and a short manual run), and avoid unrelated refactors in the same PR.

## License

By contributing you agree that your contribution is licensed under the project's [MIT License](LICENSE).
