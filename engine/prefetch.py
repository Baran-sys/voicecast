"""Downloads the models VoiceCast uses.

The app runs this once after the audio engine is installed, so the first
analysis does not sit on a silent download. It prints one JSON object per line
on stdout and never fails the whole run because one model did.

    python prefetch.py '["whisper","demucs"]'
"""

import json
import sys
import traceback

# The names the rest of the engine uses, and how each one is fetched.
MODELS = {
    "whisper": {"repo": "mobiuslabsgmbh/faster-whisper-large-v3-turbo"},
    "voiceprint": {"repo": "pyannote/wespeaker-voxceleb-resnet34-LM"},
    "separator": {
        "repo": "alibabasglab/MossFormer2_SS_16K",
        "patterns": ["last_best_checkpoint*", "hyperparams.yaml", "*.ckpt"],
    },
    "overlap": {"repo": "pyannote/speaker-diarization-community-1"},
    "demucs": {"demucs": "htdemucs"},
}


def emit(payload):
    print(json.dumps(payload), flush=True)


def fetch(name):
    spec = MODELS[name]
    if "demucs" in spec:
        from demucs.pretrained import get_model

        get_model(spec["demucs"])
        return

    from huggingface_hub import snapshot_download

    wanted = {"repo_id": spec["repo"]}
    if spec.get("patterns"):
        wanted["allow_patterns"] = spec["patterns"]
    snapshot_download(**wanted)


def main():
    raw = sys.argv[1] if len(sys.argv) > 1 else ""
    try:
        names = json.loads(raw) if raw else list(MODELS)
    except Exception:
        # Accept a plain list too, so the command can be typed by hand.
        names = [part.strip().strip("\"'") for part in raw.strip("[]").split(",") if part.strip().strip("\"'")]
    if not isinstance(names, list) or not names:
        names = list(MODELS)

    failed = []
    for name in names:
        if name not in MODELS:
            continue
        emit({"model": name, "state": "start"})
        try:
            fetch(name)
        except Exception as error:
            detail = " ".join(str(error).split())[:600]
            emit({"model": name, "state": "error", "error": detail})
            failed.append(name)
            traceback.print_exc(file=sys.stderr)
        else:
            emit({"model": name, "state": "done"})

    if failed:
        print(
            "Could not download: " + ", ".join(failed) + ". "
            "For a gated model, accept its terms on its Hugging Face page and sign in first.",
            file=sys.stderr,
        )
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
