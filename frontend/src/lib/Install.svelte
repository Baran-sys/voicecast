<script lang="ts">
  // The first launch installs the audio engine: Python, the libraries and
  // ffmpeg land in the app's own folder, so nothing has to be done in a
  // terminal. This screen shows that one-time download.
  import Icon from "./Icon.svelte";
  import { Service, app, errorText, notify } from "./app.svelte";
  import { i18n, setLocale, t, type Locale } from "./i18n.svelte";

  const stepOrder = ["engine", "python", "uv", "venv", "deps", "ffmpeg"] as const;

  const labels = $derived<Record<string, string>>({
    engine: t("Unpacking the audio engine", "Ses motoru açılıyor"),
    python: t("Downloading Python", "Python indiriliyor"),
    uv: t("Downloading the installer", "Kurulum aracı indiriliyor"),
    venv: t("Creating the Python environment", "Python ortamı oluşturuluyor"),
    deps: t("Downloading the audio libraries", "Ses kütüphaneleri indiriliyor"),
    ffmpeg: t("Installing ffmpeg", "ffmpeg kuruluyor"),
  });

  let withModels = $state(true);
  let starting = $state(false);
  let showLog = $state(false);
  let log = $state("");

  const setup = $derived(app.setup);
  const currentIndex = $derived(Math.max(0, stepOrder.indexOf((setup?.step ?? "") as (typeof stepOrder)[number])));
  const modelsRunning = $derived(setup?.state === "ready" && setup.models === "running");

  const gb = (bytes: number) => (bytes / 1024 ** 3).toFixed(1);
  const mb = (bytes: number) => Math.round(bytes / 1024 ** 2);

  async function start() {
    if (starting) return;
    starting = true;
    showLog = false;
    try {
      await Service.RunSetup(withModels);
    } catch (error) {
      notify(errorText(error), true);
    } finally {
      starting = false;
    }
  }

  async function cancel() {
    try {
      await Service.CancelSetup();
    } catch (error) {
      notify(errorText(error), true);
    }
  }

  async function openLog() {
    try {
      log = (await Service.SetupLog()) || t("The log is empty.", "Kayıt boş.");
      showLog = true;
    } catch (error) {
      notify(errorText(error), true);
    }
  }
</script>

<div class="install">
  <div class="card" role="dialog" aria-modal="true" aria-label={t("Install VoiceCast", "VoiceCast'ı kur")}>
    <div class="head">
      <Icon name="waveform" size={30} />
      <div class="grow">
        <div class="title-row">
          <h1 class="grow">{t("Set up the audio engine", "Ses motorunu kur")}</h1>
          <select
            class="lang"
            value={i18n.locale}
            aria-label={t("Interface language", "Arayüz dili")}
            onchange={(e) => setLocale(e.currentTarget.value as Locale)}
          >
            <option value="en">EN</option>
            <option value="tr">TR</option>
          </select>
        </div>
        <p class="dim small">
          {t(
            "VoiceCast keeps its audio engine inside the app. It is downloaded and installed once, here, so you never need a terminal.",
            "VoiceCast ses motorunu uygulamanın içinde tutar. Bir kez burada indirilip kurulur; terminale hiç ihtiyacınız olmaz.",
          )}
        </p>
      </div>
    </div>

    {#if modelsRunning}
      <p class="lead">{t("The engine is ready. Models are downloading in the background.", "Motor hazır. Modeller arka planda indiriliyor.")}</p>
      <div class="bar"><div style:width="{Math.round((setup?.modelPct ?? 0) * 100)}%"></div></div>
      <p class="dim small">{setup?.modelLabel || t("Downloading the models", "Modeller indiriliyor")}</p>
      <div class="actions">
        <button class="quiet" onclick={cancel}>{t("Skip for now", "Şimdilik atla")}</button>
        <span class="grow"></span>
        <span class="num dim">%{Math.round((setup?.modelPct ?? 0) * 100)}</span>
      </div>
      <p class="dim tiny">
        {t(
          "Skipped models are downloaded automatically during the first analysis.",
          "Atlanan modeller ilk analizde kendiliğinden indirilir.",
        )}
      </p>
    {:else if setup?.state === "error"}
      <div class="error">
        <Icon name="warning-circle" size={18} />
        <span class="grow">{setup.error}</span>
      </div>
      <p class="dim small">
        {t(
          "The installation stopped. Check your internet connection and try again; what was already downloaded is kept.",
          "Kurulum durdu. İnternet bağlantınızı denetleyip yeniden deneyin; indirilenler korunur.",
        )}
      </p>
      <div class="actions">
        <button class="quiet" onclick={openLog}>{t("Show log", "Kaydı göster")}</button>
        <span class="grow"></span>
        <button class="primary" onclick={start} disabled={starting}>
          <Icon name="arrow-counter-clockwise" />{t("Try again", "Tekrar dene")}
        </button>
      </div>
      {#if showLog}
        <pre class="log">{log}</pre>
      {/if}
    {:else if setup?.state === "running"}
      <p class="lead">{setup.label}</p>
      <div class="bar"><div style:width="{Math.round((setup.pct ?? 0) * 100)}%"></div></div>
      <ul class="steps">
        {#each stepOrder as id, index (id)}
          <li class:done={index < currentIndex} class:active={index === currentIndex}>
            <span class="dot">{#if index < currentIndex}<Icon name="check" size={11} />{/if}</span>
            <span class="grow">{labels[id]}</span>
            {#if index === currentIndex && setup.total > 0}
              <span class="num dim">{mb(setup.downloaded)} / {mb(setup.total)} MB</span>
            {/if}
          </li>
        {/each}
      </ul>
      <div class="actions">
        <span class="grow"></span>
        <span class="num dim">%{Math.round((setup.pct ?? 0) * 100)}</span>
        <button class="quiet" onclick={cancel}>{t("Cancel", "İptal et")}</button>
      </div>
    {:else}
      <ul class="facts">
        <li>
          <strong>{t("Python and the audio libraries", "Python ve ses kütüphaneleri")}</strong>
          <span class="dim">— {t("about 1 GB", "yaklaşık 1 GB")}</span>
        </li>
        <li>
          <strong>{t("ffmpeg (audio and video tools)", "ffmpeg (ses ve video araçları)")}</strong>
          <span class="dim">— {t("about 120 MB", "yaklaşık 120 MB")}</span>
        </li>
        <li>
          <strong>{t("Models", "Modeller")}</strong>
          <span class="dim">— {t("about 2.4 GB", "yaklaşık 2,4 GB")}</span>
        </li>
      </ul>
      <label class="check row">
        <input type="checkbox" bind:checked={withModels} />
        {t("Download the models now (recommended)", "Modelleri şimdi indir (önerilir)")}
      </label>
      <p class="dim tiny">
        {t(
          "Python and ffmpeg are installed in the app's own folder; models go to the standard Hugging Face cache, so ones downloaded before are reused. A working internet connection is needed for this one-time step; about 4 GB of free disk space is enough.",
          "Python ve ffmpeg uygulamanın kendi klasörüne kurulur; modeller standart Hugging Face önbelleğine gider, böylece daha önce indirdikleriniz yeniden kullanılır. Bu tek seferlik adım için internet bağlantısı gerekir; yaklaşık 4 GB boş alan yeterlidir.",
        )}
      </p>
      <div class="actions">
        <span class="grow"></span>
        <button class="primary" onclick={start} disabled={starting}>
          <Icon name={starting ? "circle-notch" : "waveform"} spin={starting} />
          {t("Install", "Kur")}
        </button>
      </div>
    {/if}
  </div>
</div>

<style>
  .install {
    position: fixed;
    inset: 0;
    z-index: 30;
    display: grid;
    place-items: center;
    padding: 24px;
    background: var(--booth);
  }
  .card {
    width: min(520px, 94vw);
    max-height: 88vh;
    overflow: auto;
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 22px;
    border: 1px solid var(--edge);
    border-radius: 16px;
    background: var(--panel);
  }
  .head { display: flex; gap: 14px; align-items: flex-start; }
  .title-row { display: flex; align-items: center; gap: 8px; margin: 0 0 4px; }
  h1 { font-size: 20px; margin: 0; }
  .lang { width: auto; height: 26px; padding: 0 8px; font-size: 12px; }
  .lead { font-size: 14px; }
  .small { font-size: 12px; line-height: 1.5; }
  .tiny { font-size: 11px; line-height: 1.45; }
  .bar { height: 7px; border-radius: 4px; background: var(--booth); overflow: hidden; }
  .bar div { height: 100%; background: var(--lamp); transition: width 0.3s; }
  .steps { list-style: none; display: flex; flex-direction: column; gap: 8px; margin: 2px 0; padding: 0; }
  .steps li { display: flex; align-items: center; gap: 10px; font-size: 13px; color: var(--dim); }
  .steps li.active { color: var(--ink); }
  .steps li.done { color: var(--dim); }
  .dot {
    width: 16px;
    height: 16px;
    flex: none;
    display: grid;
    place-items: center;
    border-radius: 50%;
    border: 1px solid var(--edge);
  }
  .done .dot { background: var(--lamp); border-color: var(--lamp); color: #12141d; }
  .active .dot { border-color: var(--lamp); }
  .facts { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 6px; font-size: 13px; }
  .facts li { display: flex; gap: 4px; flex-wrap: wrap; }
  .actions { display: flex; align-items: center; gap: 10px; }
  .check { font-size: 13px; gap: 8px; align-items: center; }
  .error {
    display: flex;
    gap: 10px;
    padding: 10px 12px;
    border: 1px solid var(--rec);
    border-radius: 10px;
    font-size: 13px;
    user-select: text;
  }
  .log {
    max-height: 160px;
    overflow: auto;
    margin: 0;
    padding: 10px;
    border-radius: 10px;
    background: var(--booth);
    font: 11px/1.45 var(--mono, monospace);
    white-space: pre-wrap;
    user-select: text;
  }
</style>
