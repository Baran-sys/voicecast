# VoiceCast

[English](README.md) | **Türkçe**

Dublaj sanatçıları için yerel çalışan masaüstü stüdyosu. Go, [Wails 3](https://v3.wails.io) ve Svelte 5 ile geliştirildi; tüm ses işleme doğrudan bilgisayarınızda yapılır.

> **Arayüz dili:** Varsayılan olarak İngilizce. Uygulamayı Türkçe kullanmak için üst çubuktaki seçiciden **Türkçe**'yi seçin; seçim hatırlanır. İngilizce README: [README.md](README.md).

![VoiceCast stüdyosu, varsayılan İngilizce arayüz](docs/voicecast.png)

*Stüdyo, varsayılan İngilizce arayüzle. Sağ üstteki seçiciden **Türkçe**'yi seçerek tüm uygulamayı Türkçe kullanabilirsiniz.*

## Özellikler

- **Aralık seçimi:** Videonun veya sesin yalnızca seçtiğiniz bölümünü analiz eder.
- **Ses ayrıştırma ve transkript:** Arka plan sesini ayırır, konuşmaları metne döker ve karakterleri otomatik gruplar.
- **Aynı anda konuşanları ayırma:** Çakışan konuşmaları karakter kanallarına böler; tek bir karakteri videoyla senkron dinleyebilirsiniz.
- **Manuel düzenleme:** Replik aralığı, metin ve karakter atamalarını düzenleyebilir, karakter ekleyip birleştirebilirsiniz.
- **Kayıt, benzerlik ve ses dönüştürme:** Canlı seviye göstergesiyle kayıt alır ya da harici ses yükler, karakterlere ses benzerliğini ölçer ve sesi hedef karaktere dönüştürür.
- **Ses düzenleme ve dışa aktarma:** Kırpma, hız, perde, yankı, gürültü azaltma gibi efektlerle dublajlı video/ses, zaman damgalı metin ve karakter seslerini dışa aktarır.
- **Proje paketleme (.zip):** Seçilen sahneyi, sesleri, kayıtları, metinleri ve kullanılan model bilgisini tek `.zip` dosyasında paylaşır.

## İndirme ve Kurulum

İndirilen pakette **yalnızca uygulama** vardır. Ses motoru bu depodaki Python kodudur; bu yüzden uygulama ile proje klasörü birlikte gerekir.

### 1. Uygulamayı İndir

- **macOS:** [voicecast.dmg indir](https://github.com/Rhaluk/voicecast/releases/latest/download/voicecast.dmg) — açıp `voicecast.app` uygulamasını **Uygulamalar (`Applications`)** klasörüne sürükleyin.
- **Windows:** [voicecast.exe indir](https://github.com/Rhaluk/voicecast/releases/latest/download/voicecast.exe) — indirip doğrudan çalıştırın.

### 2. Proje Klasörünü Edinin (Python Motoru)

```sh
git clone https://github.com/Rhaluk/voicecast.git
cd voicecast
```

İndirdiğiniz uygulamayı bu klasöre de koyabilirsiniz; o zaman uygulama motoru kendisi bulur. Uygulamayı `Applications` (veya başka bir yerde) tutuyorsanız `VOICECAST_HOME` değişkenini bu klasöre yönlendirin — 4. adıma bakın.

### 3. Ses Motoru (Python) Kurulumu

Uygulama ses işleme için yerel Python ortamı ve `ffmpeg` kullanır. Kopyaladığınız proje klasöründe aşağıdaki komutları bir kez çalıştırın:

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

Yaklaşık 4 GB boş disk alanı ayırın: Python ortamı ve önbellekleri yaklaşık 1,5–3 GB tutar; ilk analizde kullanılan modeller isteğe bağlı olarak (yaklaşık 2,5 GB'a kadar) indirilir.

### 4. Uygulamayı Proje Klasörüne Yönlendirin

Uygulama `engine/worker.py` dosyasını çalışma klasöründe, uygulamanın yanında ve `VOICECAST_HOME` ile belirtilen klasörde arar. Terminaldeki `export` komutu Finder'dan veya Başlat menüsünden açılan uygulama tarafından **görülmez**; şunlardan birini kullanın:

- **Önerilen:** `voicecast.app` (veya `voicecast.exe`) dosyasını kopyaladığınız proje klasörünün içinde tutun.
- **macOS, uygulama `/Applications` içindeyse:** değişkeni GUI uygulamaları için ayarlayıp uygulamayı yeniden açın:
  ```sh
  launchctl setenv VOICECAST_HOME "$HOME/voicecast"
  ```
- **Windows, uygulama başka bir yerdeyse:**
  ```powershell
  setx VOICECAST_HOME "C:\path\to\voicecast"
  ```
  ardından oturumu kapatıp açın (veya Explorer'ı yeniden başlatın) ve uygulamayı çalıştırın.

Motor klasörü veya `.venv` bulunamazsa uygulama açılış ekranında bir mesaj gösterir.

### 5. İlk Açılış

Mevcut sürüm henüz imzalanmamış ve noterlenmemiştir:

- **macOS:** çift tıklama Gatekeeper tarafından engellenebilir. Uygulamaya sağ tıklayıp **Aç**'ı seçin veya şu komutu çalıştırın:
  ```sh
  xattr -dr com.apple.quarantine /Applications/voicecast.app
  ```
- **Windows:** SmartScreen uyarabilir. **Daha fazla bilgi → Yine de çalıştır** seçin.

## Geliştirme ve Paketleme

Kaynak koddan çalıştırmak veya kendi `.dmg` / `.exe` paketinizi üretmek için Go 1.26+, Node 20.19+ (veya 22.12+) ve [Wails 3 CLI](https://v3.wails.io) gerekir:

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@latest
wails3 dev                       # geliştirme modunda çalıştır
wails3 task darwin:package:dmg   # macOS için bin/voicecast.dmg üret
wails3 task windows:build        # Windows için bin/voicecast.exe üret
```

## Modeller

Modeller ilk analizde otomatik indirilir; elle kurulacak bir şey yoktur:

- **Demucs** (`htdemucs`, ~84 MB) arka planı ayrıştırır.
- **faster-whisper** (`large-v3-turbo`, ~1,6 GB) konuşmaları metne döker.
- **WeSpeaker ResNet34** (~27 MB) ses izlerini ve ses benzerliğini oluşturur.
- **MossFormer2** (~640 MB) aynı anda konuşanları ayırır.

Bir varsayılan farklıdır: çakışma dedektörü `pyannote/speaker-diarization-community-1` (~34 MB) Hugging Face'te **onay gerektiren (gated)** bir modeldir. Onsuz da analiz çalışır; ancak o zaman yalnızca çakışan yerler değil, konuşmanın her saniyesi ayrılır — çok daha yavaştır ve kimse aynı anda konuşmasa bile ~640 MB'lık MossFormer2 indirilir.

Çakışma dedektörünü kullanmak için [huggingface.co/pyannote/speaker-diarization-community-1](https://huggingface.co/pyannote/speaker-diarization-community-1) sayfasında modelin koşullarını kabul edin, ardından proje klasöründeki CLI ile giriş yapın:

```sh
.venv/bin/hf auth login            # Windows: .venv\Scripts\hf auth login
```

İsterseniz **Ayarlar** ekranından farklı Hugging Face modellerini veya yerel klasördeki harici modelleri seçebilirsiniz.

| İş | Varsayılan / Desteklenen Araçlar |
| --- | --- |
| Arka plan ayrıştırma | [Demucs](https://github.com/adefossez/demucs) (`htdemucs`) |
| Transkript | [faster-whisper](https://github.com/SYSTRAN/faster-whisper), Hugging Face Transformers (Whisper) |
| Ses izi ve benzerlik | [WeSpeaker ResNet34](https://huggingface.co/pyannote/wespeaker-voxceleb-resnet34-LM), `pyannote/embedding`, [SpeechBrain](https://github.com/speechbrain/speechbrain), ONNX |
| Çakışma ayırma | [MossFormer2](https://huggingface.co/alibabasglab/MossFormer2_SS_16K), [SpeechBrain SepFormer](https://github.com/speechbrain/speechbrain) |
| Ses dönüştürme | [coqui-tts](https://github.com/idiap/coqui-ai-TTS) (kNN-VC, OpenVoice v2, FreeVC) |
| Kesme, efekt, miks | `ffmpeg` |

> Eski `pyannote/embedding` modeli (yalnızca siz seçerseniz kullanılır) de Hugging Face onayı gerektirir.

## Katkıda bulunma

Hata bildirimi, özellik önerisi ve kod katkıları memnuniyetle karşılanır. Hata bildirirken veya özellik önerirken nelerin gerektiğini ve eklenebilecek popüler modelleri [CONTRIBUTING.md](CONTRIBUTING.md) sayfasında bulabilirsiniz. İngilizce veya Türkçe açılan issue ve pull request'ler kabul edilir.

## Lisans

Bu proje [MIT Lisansı](LICENSE) ile lisanslanmıştır.
