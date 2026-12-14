# VoiceCast

Dublaj sanatçıları için yerel çalışan masaüstü stüdyosu. Go, [Wails 3](https://v3.wails.io) ve Svelte 5 ile geliştirildi; tüm ses işleme doğrudan bilgisayarınızda yapılır.

## Özellikler

- **Aralık seçimi:** Videonun veya sesin yalnızca seçtiğiniz bölümünü analiz eder.
- **Ses ayrıştırma ve transkript:** Arka plan sesini ayırır, konuşmaları metne döker ve karakterleri otomatik gruplar.
- **Aynı anda konuşanları ayırma:** Çakışan konuşmaları karakter kanallarına böler; tek bir karakteri videoyla senkron dinleyebilirsiniz.
- **Manuel düzenleme:** Replik aralığı, metin ve karakter atamalarını düzenleyebilir, karakter ekleyip birleştirebilirsiniz.
- **Kayıt, benzerlik ve ses dönüştürme:** Canlı seviye göstergesiyle kayıt alır ya da harici ses yükler, karakterlere ses benzerliğini ölçer ve sesi hedef karaktere dönüştürür.
- **Ses düzenleme ve dışa aktarma:** Kırpma, hız, perde, yankı, gürültü azaltma gibi efektlerle dublajlı video/ses, zaman damgalı metin ve karakter seslerini dışa aktarır.
- **Proje paketleme (.zip):** Seçilen sahneyi, sesleri, kayıtları, metinleri ve kullanılan model bilgisini tek `.zip` dosyasında paylaşır.

## İndirme ve Kurulum

### 1. Uygulamayı İndir

- **macOS:** [voicecast.dmg indir](https://github.com/Rhaluk/voicecast/releases/latest/download/voicecast.dmg) — açıp `voicecast.app` uygulamasını **Uygulamalar (`Applications`)** klasörüne sürükleyin.
- **Windows:** [voicecast.exe indir](https://github.com/Rhaluk/voicecast/releases/latest/download/voicecast.exe) — indirip doğrudan çalıştırın.

### 2. Ses Motoru (Python) Kurulumu

Uygulama ses işleme için yerel Python ortamı ve `ffmpeg` kullanır. Proje klasöründe bir kez aşağıdaki komutları çalıştırın:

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

> Uygulamayı proje klasörü dışına (`Applications` vb.) taşırsanız `VOICECAST_HOME` ortam değişkenini bu proje klasörünün yoluna ayarlayın.

## Geliştirme ve Paketleme

Kaynak koddan çalıştırmak veya kendi `.dmg` / `.exe` paketinizi üretmek için Go 1.26+, Node 20+ ve [Wails 3 CLI](https://v3.wails.io) gerekir:

```sh
wails3 dev                       # geliştirme modunda çalıştır
wails3 task darwin:package:dmg   # macOS için bin/voicecast.dmg üret
wails3 task windows:build        # Windows için bin/voicecast.exe üret
```

## Modeller

Varsayılan modeller ilk analizde otomatik indirilir (Hugging Face onayı gerekmez). İsterseniz **Ayarlar** ekranından farklı Hugging Face modellerini veya yerel klasördeki harici modelleri seçebilirsiniz.

| İş | Varsayılan / Desteklenen Araçlar |
| --- | --- |
| Arka plan ayrıştırma | [Demucs](https://github.com/adefossez/demucs) (`htdemucs`) |
| Transkript | [faster-whisper](https://github.com/SYSTRAN/faster-whisper), Hugging Face Transformers (Whisper) |
| Ses izi ve benzerlik | [WeSpeaker ResNet34](https://huggingface.co/pyannote/wespeaker-voxceleb-resnet34-LM), `pyannote/embedding`, [SpeechBrain](https://github.com/speechbrain/speechbrain), ONNX |
| Çakışma ayırma | [MossFormer2](https://huggingface.co/alibabasglab/MossFormer2_SS_16K), [SpeechBrain SepFormer](https://github.com/speechbrain/speechbrain) |
| Ses dönüştürme | [coqui-tts](https://github.com/idiap/coqui-ai-TTS) (kNN-VC, OpenVoice v2, FreeVC) |
| Kesme, efekt, miks | `ffmpeg` |

> İsteğe bağlı `pyannote/speaker-diarization-community-1` ayırma hattı ve eski `pyannote/embedding` modeli Hugging Face onayı gerektirir (`hf auth login` sonrası indirilebilir).

## Lisans

Bu proje [MIT Lisansı](LICENSE) ile lisanslanmıştır.
