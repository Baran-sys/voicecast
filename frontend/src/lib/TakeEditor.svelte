<script lang="ts">
  import type { Edits } from "../../bindings/voicecast/internal/studio";
  import Icon from "./Icon.svelte";
  import Waveform from "./Waveform.svelte";
  import { Service, app, apply, media, type Take } from "./app.svelte";
  import { t } from "./i18n.svelte";
  import { player } from "./player.svelte";

  let { take, vcEngine }: { take: Take; vcEngine: string } = $props();

  let edits = $state<Edits>(null!);
  let target = $state("");

  // Reload the controls whenever another take, or a new render, arrives.
  $effect.pre(() => {
    take.revision;
    edits = { ...take.edits };
    target = take.targetId;
  });

  const changed = $derived(JSON.stringify(edits) !== JSON.stringify(take.edits));
  const source = $derived(edits.useConverted && take.converted ? take.converted : take.raw);

  async function save() {
    await apply(t("Processing the take", "Kayıt işleniyor"), () => Service.UpdateTake(app.project!.id, take.id, edits));
    player.refresh();
  }

  async function convert() {
    await apply(t("Converting the voice", "Ses dönüştürülüyor"), () => Service.ConvertTake(app.project!.id, take.id, target, vcEngine));
    player.refresh();
  }

  function reset() {
    edits = {
      useConverted: take.converted !== "", trimStart: 0, trimEnd: 0, offset: 0, gainDb: 0, pitch: 0,
      speed: 1, fitLine: false, denoise: false, compress: false, normalize: false, echo: 0,
    };
  }

  type Slider = {
    key: "trimStart" | "trimEnd" | "offset" | "gainDb" | "pitch" | "speed" | "echo";
    label: string;
    min: number;
    max?: number;
    step: number;
    unit: string;
  };

  // $derived so the labels follow the interface language.
  const sliders = $derived.by((): Slider[] => [
    { key: "trimStart", label: t("Trim start", "Baştan kes"), min: 0, step: 0.01, unit: t("s", "sn") },
    { key: "trimEnd", label: t("Trim end", "Sondan kes"), min: 0, step: 0.01, unit: t("s", "sn") },
    { key: "offset", label: t("Offset", "Kaydır"), min: -2, max: 2, step: 0.01, unit: t("s", "sn") },
    { key: "gainDb", label: t("Level", "Ses düzeyi"), min: -18, max: 18, step: 0.5, unit: "dB" },
    { key: "pitch", label: t("Pitch", "Perde"), min: -12, max: 12, step: 0.5, unit: t("half step", "yarım ses") },
    { key: "speed", label: t("Speed", "Hız"), min: 0.5, max: 2, step: 0.01, unit: "×" },
    { key: "echo", label: t("Echo", "Yankı"), min: 0, max: 1, step: 0.05, unit: "" },
  ]);
</script>

<section>
  <div class="row">
    <span class="grow dim">{t("Trimmed parts are shown darker.", "Kesilen kısımlar koyu görünür.")}</span>
    <button class="quiet" onclick={reset}>{t("Reset", "Sıfırla")}</button>
  </div>

  <Waveform url={media(source, take.revision)} trimStart={edits.trimStart} trimEnd={edits.trimEnd} />

  <div class="row">
    <select class="grow" bind:value={target} aria-label={t("Character to convert to", "Dönüştürülecek karakter")}>
      {#each app.project!.characters as c (c.id)}
        <option value={c.id}>{c.name}</option>
      {/each}
    </select>
    <button disabled={!target} onclick={convert}><Icon name="magic-wand" />{t("Convert to this voice", "Bu sese çevir")}</button>
  </div>

  {#each sliders as s (s.key)}
    <label class="slider">
      <span class="row">
        <span class="grow">{s.label}</span>
        <span class="dim num">{edits[s.key].toFixed(2)} {s.unit}</span>
      </span>
      <input
        type="range"
        min={s.min}
        max={"max" in s ? s.max : Math.max(0.1, take.rawLength)}
        step={s.step}
        bind:value={edits[s.key]}
        disabled={s.key === "speed" && edits.fitLine}
      />
    </label>
  {/each}

  <div class="checks">
    <label><input type="checkbox" bind:checked={edits.useConverted} disabled={!take.converted} />{t("Character voice", "Karakter sesi")}</label>
    <label><input type="checkbox" bind:checked={edits.fitLine} disabled={!take.lineId} />{t("Fit to line", "Repliğe sığdır")}</label>
    <label><input type="checkbox" bind:checked={edits.denoise} />{t("Noise reduction", "Gürültü azalt")}</label>
    <label><input type="checkbox" bind:checked={edits.compress} />{t("Compressor", "Kompresör")}</label>
    <label><input type="checkbox" bind:checked={edits.normalize} />{t("Normalize level", "Düzeyi eşitle")}</label>
  </div>

  <button class="primary" disabled={!changed} onclick={save}>{t("Apply changes", "Değişiklikleri uygula")}</button>
</section>

<style>
  section { display: flex; flex-direction: column; gap: 10px; }
  .slider { display: block; }
  .checks { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
  .checks label { display: flex; align-items: center; gap: 7px; }
</style>
