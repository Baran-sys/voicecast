<script lang="ts">
  import Icon from "./Icon.svelte";
  import { Service, app, notify, run } from "./app.svelte";
  import { t } from "./i18n.svelte";
  import { player } from "./player.svelte";

  let root: HTMLElement;
  let open = $state(false);

  async function exportDub() {
    open = false;
    const path = await run(t("Exporting the dub", "Dublaj dışa aktarılıyor"), () =>
      Service.ExportDub(app.project!.id, player.keepOriginal),
    );
    if (path) notify(`${t("Saved", "Kaydedildi")}: ${path}`);
  }
</script>

<svelte:window
  onclick={(e) => !root.contains(e.target as Node) && (open = false)}
  onkeydown={(e) => e.key === "Escape" && (open = false)}
/>

<div class="export" bind:this={root}>
  <button class="primary" onclick={() => (open = !open)} aria-haspopup="dialog" aria-expanded={open}>
    <Icon name="export" />{t("Export dub", "Dublajı dışa aktar")}
  </button>
  {#if open}
    <div class="pop" role="dialog" aria-label={t("Export dub", "Dublajı dışa aktar")}>
      <label class="row option" title={t("Lines without a take keep the original voice", "Kaydı olmayan repliklerde orijinal ses kalır")}>
        <input type="checkbox" bind:checked={player.keepOriginal} onchange={() => player.refresh()} />
        <span class="grow">{t("Keep original on missing lines", "Eksikte orijinal")}</span>
      </label>
      <p class="dim hint">
        {t("Lines without a take keep the original voice.", "Kaydı olmayan repliklerde orijinal ses kalır.")}
      </p>
      <button class="primary" onclick={exportDub}>
        <Icon name="export" />{t("Export", "Dışa aktar")}
      </button>
    </div>
  {/if}
</div>

<style>
  .export { position: relative; --wails-draggable: no-drag; }
  .pop {
    position: absolute;
    right: 0;
    top: calc(100% + 6px);
    z-index: 9;
    width: 250px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 10px;
    border: 1px solid var(--edge);
    border-radius: 10px;
    background: var(--raised);
    box-shadow: 0 8px 24px rgba(0, 0, 0, 0.35);
  }
  .pop button { --wails-draggable: no-drag; justify-content: center; }
  .option { gap: 8px; padding: 2px; cursor: pointer; font-weight: 500; }
  .hint { font-size: 12px; line-height: 1.35; }
</style>
