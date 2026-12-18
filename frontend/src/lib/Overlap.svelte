<script lang="ts">
  // The overlap detector is a gated Hugging Face model: the user has to accept
  // its terms with their own account. It is optional; without it every second
  // of speech is separated instead of only the overlapping parts.
  import { Browser } from "@wailsio/runtime";
  import Icon from "./Icon.svelte";
  import { Service, app, errorText, notify } from "./app.svelte";
  import { t } from "./i18n.svelte";

  let { onclose }: { onclose: () => void } = $props();

  const modelURL = "https://huggingface.co/pyannote/speaker-diarization-community-1";
  const tokenURL = "https://huggingface.co/settings/tokens";

  let token = $state("");
  let busy = $state(false);
  let showHelp = $state(false);
  let copied = $state("");

  const setup = $derived(app.setup);
  const running = $derived(setup?.overlap === "running");
  const ready = $derived(setup?.overlap === "ready");
  const failed = $derived(setup?.overlap === "error");
  // A 401 from Hugging Face means the account has not accepted the model's
  // conditions yet; that is worth saying in plain words.
  const accessDenied = $derived(/401|gated|restricted|authenticat/i.test(setup?.overlapMessage ?? ""));
  const failureText = $derived(
    accessDenied
      ? t(
          "Hugging Face says this account has no access yet. Open the model page, accept the conditions with the same account, then press Download again.",
          "Hugging Face bu hesabın henüz erişimi olmadığını söylüyor. Model sayfasını açıp aynı hesapla koşulları kabul edin, sonra yeniden İndir'e basın.",
        )
      : setup?.overlapMessage || t("The download failed.", "İndirme başarısız oldu."),
  );

  async function later() {
    try {
      await Service.DismissOverlapPrompt();
      app.setup = await Service.SetupStatus();
    } catch (error) {
      notify(errorText(error), true);
    }
    onclose();
  }

  async function install() {
    if (busy) return;
    busy = true;
    try {
      await Service.InstallOverlapModel(token.trim());
    } catch (error) {
      notify(errorText(error), true);
    } finally {
      busy = false;
    }
  }

  async function openPage(url: string) {
    try {
      await Browser.OpenURL(url);
    } catch (error) {
      notify(errorText(error), true);
    }
  }

  async function copy(text: string, which: string) {
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      copied = which;
      setTimeout(() => (copied = ""), 1800);
    } catch (error) {
      notify(errorText(error), true);
    }
  }
</script>

<div class="overlay" role="dialog" aria-modal="true" aria-label={t("Overlap detector", "Çakışma dedektörü")}>
  <div class="card">
    <div class="row">
      <Icon name="users-three" size={20} />
      <strong class="grow">{t("Separate overlapping speech better", "Çakışan konuşmaları daha iyi ayır")}</strong>
      <button class="quiet icon" onclick={later} aria-label={t("Close", "Kapat")}><Icon name="x" /></button>
    </div>

    {#if ready}
      <p class="dim">
        {t("The overlap detector is installed. Overlapping speech is now found first and only those parts are separated.",
          "Çakışma dedektörü kurulu. Artık önce çakışan konuşmalar bulunuyor ve yalnız o kısımlar ayrılıyor.")}
      </p>
      <div class="actions"><span class="grow"></span><button class="primary" onclick={onclose}>{t("Done", "Tamam")}</button></div>
    {:else if running}
      <p>{t("Downloading the overlap detector…", "Çakışma dedektörü indiriliyor…")}</p>
      <div class="bar"><div style:width="{Math.round((setup?.modelPct ?? 0) * 100)}%"></div></div>
      <div class="actions"><span class="grow"></span><span class="num dim">%{Math.round((setup?.modelPct ?? 0) * 100)}</span></div>
    {:else}
      <p class="dim small">
        {t(
          "This is an optional Hugging Face model. It needs your own account: accept its terms once on the model page, then download it here. Without it, the app still works — it separates every second of speech, which is slower.",
          "Bu isteğe bağlı bir Hugging Face modelidir. Kendi hesabınız gerekir: model sayfasında koşulları bir kez kabul edin, sonra buradan indirin. Onsuz da uygulama çalışır; her saniye konuşmayı ayırdığı için daha yavaştır.",
        )}
      </p>

      <ol class="steps">
        <li>
          <span>{t("Open the model page and accept the conditions (log in if asked).", "Model sayfasını açıp koşulları kabul edin (istenirse giriş yapın).")}</span>
          <button class="quiet small-btn" onclick={() => openPage(modelURL)}>
            <Icon name="arrow-counter-clockwise" />{t("Open model page", "Model sayfasını aç")}
          </button>
        </li>
        <li>
          <span>{t("If the download asks for a token, create one and paste it here.", "İndirme token isterse bir tane oluşturup buraya yapıştırın.")}</span>
          <button class="quiet small-btn" onclick={() => openPage(tokenURL)}>
            {t("Create a token", "Token oluştur")}
          </button>
        </li>
      </ol>

      <input type="password" bind:value={token} placeholder="hf_…" aria-label={t("Hugging Face token", "Hugging Face token")} />
      <p class="dim tiny">
        {t("The token is stored on this computer only, and is used only to download this model.",
          "Token yalnızca bu bilgisayarda saklanır ve yalnızca bu modeli indirmek için kullanılır.")}
      </p>

      {#if failed}
        <div class="error">
          <Icon name="warning-circle" size={18} />
          <span class="grow">{failureText}</span>
        </div>
        {#if accessDenied && setup?.overlapMessage}
          <details class="raw">
            <summary class="dim tiny">{t("Technical detail", "Teknik ayrıntı")}</summary>
            <p class="dim tiny">{setup.overlapMessage}</p>
          </details>
        {/if}
        <button class="quiet small-btn" onclick={() => (showHelp = !showHelp)}>
          <Icon name={showHelp ? "caret-left" : "arrow-counter-clockwise"} />
          {t("Do it in Terminal instead", "Bunun yerine Terminal'de yap")}
        </button>
        {#if showHelp}
          <div class="help">
            <p>
              {t(
                "If the download keeps failing, these two lines do exactly the same thing. Run them in Terminal, then press Download again.",
                "İndirme sürekli başarısız olursa bu iki satır aynı işi yapar. Terminal'de çalıştırıp yeniden İndir'e basın.",
              )}
            </p>

            <div class="step">
              <span class="dim tiny">{t("1. Sign in (paste the token you created above):", "1. Giriş yap (yukarıda oluşturduğunuz tokeni yapıştırın):")}</span>
              <div class="cmd">
                <code>{setup?.loginCommand || "hf auth login"}</code>
                <button class="quiet small-btn" onclick={() => copy(setup?.loginCommand ?? "", "login")}>
                  {copied === "login" ? t("Copied", "Kopyalandı") : t("Copy", "Kopyala")}
                </button>
              </div>
            </div>

            <div class="step">
              <span class="dim tiny">{t("2. Download the model:", "2. Modeli indir:")}</span>
              <div class="cmd">
                <code>{setup?.downloadCommand || ""}</code>
                <button class="quiet small-btn" onclick={() => copy(setup?.downloadCommand ?? "", "download")}>
                  {copied === "download" ? t("Copied", "Kopyalandı") : t("Copy", "Kopyala")}
                </button>
              </div>
            </div>

            <p class="dim tiny">
              {t("You can also skip this and add the model later from Settings → Audio engine.",
                "Bunu atlayıp modeli daha sonra Ayarlar → Ses motoru'ndan ekleyebilirsiniz.")}
            </p>
          </div>
        {/if}
      {/if}

      <div class="actions">
        <button class="quiet" onclick={later}>{t("Later", "Daha sonra")}</button>
        <span class="grow"></span>
        <button class="primary" onclick={install} disabled={busy}>
          <Icon name={busy ? "circle-notch" : "waveform"} spin={busy} />
          {t("Download", "İndir")}
        </button>
      </div>
    {/if}
  </div>
</div>

<style>
  .overlay { position: fixed; inset: 0; z-index: 25; display: grid; place-items: center; padding: 24px; background: rgba(15, 17, 26, 0.72); }
  .card {
    width: min(480px, 94vw);
    max-height: 88vh;
    overflow: auto;
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 20px;
    border: 1px solid var(--edge);
    border-radius: 14px;
    background: var(--panel);
  }
  .small { font-size: 12px; line-height: 1.5; }
  .tiny { font-size: 11px; line-height: 1.45; }
  .steps { margin: 0; padding-left: 18px; display: flex; flex-direction: column; gap: 8px; font-size: 13px; }
  .steps li { display: flex; flex-direction: column; gap: 6px; }
  .bar { height: 6px; border-radius: 3px; background: var(--booth); overflow: hidden; }
  .bar div { height: 100%; background: var(--lamp); transition: width 0.3s; }
  .actions { display: flex; align-items: center; gap: 10px; }
  .error { display: flex; gap: 8px; padding: 10px; border: 1px solid var(--rec); border-radius: 10px; font-size: 12px; user-select: text; }
  .help { display: flex; flex-direction: column; gap: 6px; padding: 10px; border-radius: 10px; background: var(--booth); font-size: 12px; }
  code { display: block; padding: 8px; border-radius: 8px; background: var(--panel); font: 11px/1.4 var(--mono, monospace); user-select: all; word-break: break-all; }
  .step { display: flex; flex-direction: column; gap: 4px; }
  .cmd { display: flex; align-items: flex-start; gap: 6px; }
  .cmd code { flex: 1; }
  .small-btn { height: 26px; padding: 0 10px; font-size: 12px; }
</style>
