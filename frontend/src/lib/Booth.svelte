<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import AudioPlayer from "./AudioPlayer.svelte";
  import Icon from "./Icon.svelte";
  import LiveWave from "./LiveWave.svelte";
  import TakeEditor from "./TakeEditor.svelte";
  import { Service, app, apply, character, clock, errorText, notify, media } from "./app.svelte";
  import { player } from "./player.svelte";
  import { Recorder } from "./recorder";

  let { selected }: { selected: string } = $props();

  const saved = (key: string, fallback: string) => localStorage.getItem(key) ?? fallback;

  let target = $state(""); // empty: automatic
  let auto = $state(saved("auto", "0") === "1");
  let vcEngine = $state(saved("vcEngine", "knnvc"));
  let deviceId = $state(saved("mic", ""));
  let autoGain = $state(saved("autoGain", "1") === "1");
  let devices = $state<MediaDeviceInfo[]>([]);

  let recording = $state(false);
  let starting = $state(false);
  let peaks = $state<number[]>([]);
  let elapsed = $state(0);
  let speechSeconds = $state(0);
  let maxPeakDb = $state(-120);
  let metered = $state(false);
  let takeId = $state("");
  let source = $state<"original" | "raw" | "voice" | "final">("final");
  let original = $state("");

  const recorder = new Recorder();
  let startedAt = 0;

  const line = $derived(app.project!.lines.find((l) => l.id === selected));
  const takes = $derived(line ? app.project!.takes.filter((t) => t.lineId === line.id) : []);
  const take = $derived(
    takes.find((t) => t.id === takeId) ?? takes.find((t) => t.id === line?.takeId) ?? takes.at(-1),
  );
  // A take longer than its line can run into the one spoken after it.
  const spill = $derived.by(() => {
    if (!line || !take) return 0;
    const until = line.start + take.edits.offset + take.duration;
    const next = app.project!.lines.find((l) => l.id !== line.id && l.start >= line.end - 0.05);
    return next ? Math.max(0, until - next.start) : 0;
  });
  // Live level in dBFS and immediate feedback while recording.
  const recentPeak = $derived(Math.max(0, ...peaks.slice(-8)));
  const decibels = $derived(recentPeak > 0 ? Math.max(-60, 20 * Math.log10(recentPeak)) : -60);
  const advice = $derived.by(() => {
    if (!recording || !metered) return { text: "", level: "" as "" | "warn" | "hot" | "ok" };
    if (recentPeak > 0.97) return { text: "Ses patlıyor, biraz uzaklaşın.", level: "hot" as const };
    if (elapsed >= 0.8 && maxPeakDb < -52) return { text: "Ses gelmiyor — mikrofonu kontrol edin.", level: "hot" as const };
    if (elapsed >= 0.8 && maxPeakDb < -30) return { text: "Ses çok kısık, mikrofona yaklaşın.", level: "warn" as const };
    if (elapsed >= 0.4 && speechSeconds < 0.5) return { text: "Biraz daha konuşun (en az 0,5 sn).", level: "warn" as const };
    if (speechSeconds >= 0.5) return { text: "Ses seviyesi iyi", level: "ok" as const };
    return { text: "", level: "" as const };
  });

  const tabs = $derived(
    [
      { id: "original" as const, label: "Orijinal", url: line && original ? media(original) : "" },
      { id: "raw" as const, label: "Kaydım", url: take ? media(take.raw, take.revision) : "" },
      { id: "voice" as const, label: "Karakter sesi", url: take?.converted ? media(take.converted, take.revision) : "" },
      { id: "final" as const, label: "Son hali", url: take ? media(take.rendered, take.revision) : "" },
    ],
  );
  const shown = $derived(tabs.find((t) => t.id === source && t.url) ?? tabs.findLast((t) => t.url));
  // Where in the film the shown file begins, so the picture can play along.
  const shownAt = $derived(
    !line || !shown ? null : shown.id === "original" ? line.start : take ? line.start + take.edits.offset : null,
  );

  $effect(() => {
    localStorage.setItem("auto", auto ? "1" : "0");
    localStorage.setItem("vcEngine", vcEngine);
    localStorage.setItem("mic", deviceId);
    localStorage.setItem("autoGain", autoGain ? "1" : "0");
  });

  $effect(() => {
    const id = line?.id;
    original = "";
    if (!id) return;
    let stale = false;
    Service.LineClip(app.project!.id, id).then(
      (file) => !stale && (original = file),
      (error) => notify(errorText(error), true),
    );
    return () => (stale = true);
  });

  // Finding the characters again can remove the chosen target.
  $effect(() => {
    if (target && !character(target)) target = "";
  });

  // A character added by hand has no voice to convert to yet.
  const voices = $derived(app.project!.characters.filter((c) => c.reference));

  async function listDevices() {
    devices = await Recorder.devices().catch(() => []);
  }

  onMount(listDevices);

  export async function toggleRecord() {
    if (recording) return stop();
    if (starting || app.busy || !line) return;
    starting = true;
    player.pause();
    player.stopClip();
    try {
      peaks = [];
      elapsed = 0;
      speechSeconds = 0;
      maxPeakDb = -120;
      metered = false;
      startedAt = performance.now();
      await recorder.start({ deviceId, autoGain }, (level) => {
        peaks = [...peaks.slice(-139), level.peak];
        elapsed = (performance.now() - startedAt) / 1000;
        speechSeconds = level.speechSeconds;
        maxPeakDb = level.maxPeakDb;
        metered = level.metered;
      });
      startedAt = performance.now();
      recording = true;
      listDevices();
    } catch (error) {
      discard();
      notify(errorText(error), true);
    } finally {
      starting = false;
    }
  }

  async function stop() {
    if (!recording) return;
    recording = false;
    const lineId = line?.id ?? "";
    const result = await recorder.stop();
    if (result.duration < 0.5) {
      notify("Kayıt çok kısa (en az 0,5 sn olmalı). Tekrar deneyin.", true);
      return;
    }
    if (result.metered && (result.loudDb < -62 || result.maxPeakDb < -52)) {
      notify("Kayıtta ses duyulmadı (seviye çok düşük). Doğru mikrofonun seçili olduğunu kontrol edin.", true);
      return;
    }
    if (result.metered && result.speechSeconds < 0.25) {
      notify("Kayıtta yeterli konuşma algılanmadı (çok kısa veya çok kısık). Tekrar deneyin.", true);
      return;
    }
    if (result.metered && result.maxPeakDb < -30) {
      notify("Ses seviyesi kısık, yükseltilerek işleniyor...");
    }
    const project = await apply(auto ? "Kayıt dublaja hazırlanıyor" : "Kayıt kaydediliyor", () =>
      Service.SaveRecording(app.project!.id, lineId, target, result.data, auto, vcEngine),
    );
    if (project) added(project.takes.at(-1)!);
  }

  /** Throws away the recording in progress. */
  export function discard() {
    recording = false;
    recorder.release();
  }

  async function addFile() {
    try {
      const path = await Service.PickAudio();
      if (!path) return;
      const lineId = line?.id ?? "";
      const project = await apply("Ses dosyası ekleniyor", () =>
        Service.AddTakeFromFile(app.project!.id, lineId, target, path, auto, vcEngine),
      );
      if (project) added(project.takes.at(-1)!);
    } catch (error) {
      notify(errorText(error), true);
    }
  }

  async function added(newest: { id: string; warning: string; converted: string }) {
    takeId = newest.id;
    source = newest.converted ? "final" : "raw";
    if (newest.warning) notify(newest.warning, true);
    if (line) {
      await player.ensureDub();
    } else {
      await player.refresh();
    }
  }

  onDestroy(discard);

  async function syncMixAfterChange() {
    const anyDubbed = app.project?.lines.some((l) => l.takeId) ?? false;
    if (anyDubbed) {
      await player.ensureDub();
    } else if (player.monitor === "dub") {
      await player.setMonitor("original");
    }
  }

  async function use(id: string) {
    if (!line) return;
    if (id) takeId = id;
    const updated = await apply("Ses seçiliyor", () => Service.SelectTake(app.project!.id, line.id, id));
    if (updated) await syncMixAfterChange();
  }

  async function remove(id: string) {
    player.stopClip();
    const updated = await apply("Kayıt siliniyor", () => Service.DeleteTake(app.project!.id, id));
    if (updated) await syncMixAfterChange();
  }

  /** Plays the selected line interval with whichever audio (original or take) is active for it. */
  async function playCurrentLine() {
    if (!line) return;
    player.unlock();
    const { start, end, takeId: activeTake } = line;
    const anyDubbed = app.project?.lines.some((l) => l.takeId) ?? false;
    if (activeTake || anyDubbed) {
      if (player.monitor !== "dub" || !player.keepOriginal) await player.ensureDub();
    } else if (player.monitor !== "original") {
      await player.setMonitor("original");
    }
    await player.playRange(start, end).catch((e) => notify(errorText(e), true));
  }

  /** Plays the selected line with its original voice for easy A/B comparison. */
  async function watchOriginal() {
    if (!line) return;
    player.unlock();
    const { start, end } = line;
    await player.setMonitor("original");
    await player.playRange(Math.max(0, start - 0.5), end + 0.5).catch((e) => notify(errorText(e), true));
  }

  /** Puts the shown take on the line and plays that moment of the film with it. */
  async function watch() {
    if (!line || !take) return;
    player.unlock();
    const { start, end } = line;
    if (line.takeId !== take.id) await use(take.id);
    else if (player.monitor !== "dub" || !player.keepOriginal) await player.ensureDub();
    await player.playRange(Math.max(0, start - 0.6), end + 0.8).catch((e) => notify(errorText(e), true));
  }
</script>

<aside>
  {#if line}
    <blockquote style:--who={character(line.characterId)?.color}>
      <div class="row">
        <strong class="grow">{character(line.characterId)?.name}</strong>
        <span class="dim num">{clock(line.start)}, {(line.end - line.start).toFixed(1)} sn</span>
      </div>
      <p>{line.text}</p>
      <div class="row line-actions">
        <button class="grow primary" disabled={recording} onclick={playCurrentLine}>
          <Icon name="play-fill" size={13} />Kesiti oynat
        </button>
        <button class="grow" disabled={recording} onclick={addFile}>
          <Icon name="upload-simple" />Ses yükle
        </button>
      </div>
    </blockquote>

    <section class="choices">
      <div class="row">
        <h2 class="grow">Bu aralıkta çalacak ses</h2>
        <span class="dim small">{line.takeId ? "Değiştirilmiş" : "Orijinal"}</span>
      </div>
      <div class="take" class:on={!line.takeId}>
        <input
          type="radio"
          name="line-audio"
          checked={!line.takeId}
          disabled={recording}
          onchange={() => use("")}
          aria-label="Orijinal ses"
        />
        {#if original}
          {@const origUrl = media(original)}
          <button
            class="quiet icon"
            onclick={() => player.toggleClip(origUrl, line.start)}
            aria-label="Orijinal sesi dinle"
          >
            <Icon name={player.clipUrl === origUrl && player.clipPlaying ? "pause-fill" : "play-fill"} size={12} />
          </button>
        {/if}
        <button class="quiet grow name" disabled={recording} onclick={() => use("")}>
          <span class="ellipsis">Orijinal ses</span>
          <span class="dim ellipsis">{(line.end - line.start).toFixed(1)} sn</span>
        </button>
      </div>
      {#each takes as t, i (t.id)}
        {@const url = media(t.rendered, t.revision)}
        <div class="take" class:on={line.takeId === t.id}>
          <input
            type="radio"
            name="line-audio"
            checked={line.takeId === t.id}
            disabled={recording}
            onchange={() => use(t.id)}
            aria-label={`Eklediğim ses ${i + 1}`}
          />
          <button
            class="quiet icon"
            onclick={() => player.toggleClip(url, line.start + t.edits.offset)}
            aria-label={`Eklediğim ses ${i + 1} dinle`}
          >
            <Icon name={player.clipUrl === url && player.clipPlaying ? "pause-fill" : "play-fill"} size={12} />
          </button>
          <button class="quiet grow name" disabled={recording} onclick={() => use(t.id)}>
            <span class="ellipsis">Eklediğim ses {i + 1}</span>
            <span class="dim ellipsis">{t.duration.toFixed(1)} sn{t.converted ? `, ${character(t.targetId)?.name ?? ""}` : ""}</span>
          </button>
          <button class="quiet icon" disabled={recording} onclick={() => remove(t.id)} aria-label="Sesi sil">
            <Icon name="trash" />
          </button>
        </div>
      {/each}
      {#if spill > 0.15}
        <p class="advice row">
          <Icon name="warning-circle" />Bu ses sonraki replikle {spill.toFixed(1)} sn çakışıyor.
        </p>
      {/if}
      {#if take?.warning}
        <p class="advice row"><Icon name="warning-circle" />{take.warning}</p>
      {/if}
    </section>
  {:else}
    <p class="dim">Dublajlamak için bir replik seçin.</p>
  {/if}

  <div class="deck" class:live={recording}>
    <div class="screen">
      <LiveWave {peaks} />
      {#if !recording}
        <span class="idle dim">
          {starting ? "Mikrofon açılıyor" : "Kayda başlayınca sesiniz burada görünür"}
        </span>
      {/if}
    </div>

    <div class="meter" title="Mikrofon seviyesi">
      <div style:width="{recording ? ((decibels + 60) / 60) * 100 : 0}%" class:hot={decibels > -3} class:low={decibels < -30}></div>
    </div>
    <p class="status num">
      {#if recording}
        <span>Kayıtta, {elapsed.toFixed(1)} sn</span>
        {#if metered}
          <span class="dim"> · {Math.round(decibels)} dB</span>
        {/if}
        {#if advice.text}
          <span class="advice" class:hot={advice.level === "hot"} class:ok={advice.level === "ok"}> · {advice.text}</span>
        {/if}
      {:else}
        <span class="dim row center"><Icon name="microphone-fill" />R kaydı başlatır/bitirir, Esc iptal eder.</span>
      {/if}
    </p>

    <div class="tabs mode" role="tablist" aria-label="Yerleştirme biçimi">
      <button role="tab" aria-selected={!auto} class:on={!auto} disabled={recording} onclick={() => (auto = false)}>
        Doğrudan yerleştir
      </button>
      <button role="tab" aria-selected={auto} class:on={auto} disabled={recording} onclick={() => (auto = true)}>
        Karakter sesine çevir
      </button>
    </div>

    <div class="controls">
      {#if recording}
        <button onclick={discard}><Icon name="x" />İptal</button>
      {/if}
      <button
        class="mic"
        disabled={!line || starting}
        onclick={toggleRecord}
        aria-label={recording ? "Kaydı bitir" : "Kayda başla"}
      >
        <Icon name={recording ? "stop-fill" : "microphone-fill"} size={28} />
      </button>
    </div>
  </div>

  {#if shown}
    <section class="listen">
      <div class="tabs four" role="tablist">
        {#each tabs as t (t.id)}
          <button role="tab" aria-selected={shown.id === t.id} class:on={shown.id === t.id} disabled={!t.url} onclick={() => (source = t.id)}>
            {t.label}
          </button>
        {/each}
      </div>
      {#key shown.url}
        <AudioPlayer url={shown.url} at={shownAt} color={shown.id === "original" ? character(line!.characterId)?.color : undefined} />
      {/key}
      {#if take && line}
        <div class="row">
          <button class="grow" onclick={watchOriginal}><Icon name="film-strip" />Orijinal sahne</button>
          <button class="grow primary" onclick={watch}><Icon name="user-sound" />Değişmiş sahne</button>
        </div>
      {/if}
    </section>
  {/if}

  <details>
    <summary><Icon name="user-sound" />Dönüştürme ayarları</summary>
    <div class="settings">
      <label for="target">Hedef ses</label>
      <select id="target" bind:value={target}>
        <option value="">Repliğin karakteri</option>
        {#each voices as c (c.id)}
          <option value={c.id}>{c.name}</option>
        {/each}
      </select>
      <label for="engine">Yöntem</label>
      <select id="engine" bind:value={vcEngine}>
        <option value="knnvc">kNN-VC: hedefe en yakın tını</option>
        <option value="openvoice">OpenVoice: oyunculuğu korur</option>
        <option value="freevc">FreeVC</option>
      </select>
    </div>
  </details>

  <details>
    <summary><Icon name="microphone-fill" />Kayıt ayarları</summary>
    <div class="settings">
      <label for="mic">Mikrofon</label>
      <select id="mic" bind:value={deviceId}>
        <option value="">Sistem varsayılanı</option>
        {#each devices as d (d.deviceId)}
          <option value={d.deviceId}>{d.label}</option>
        {/each}
      </select>
    </div>
    <label class="row"><input type="checkbox" bind:checked={autoGain} />Mikrofon seviyesini otomatik ayarla</label>
  </details>

  {#if take}
    <details>
      <summary><Icon name="sliders-horizontal" />Sesi düzenle</summary>
      <TakeEditor {take} {vcEngine} />
    </details>
  {/if}
</aside>

<style>
  aside {
    display: flex;
    flex-direction: column;
    gap: 14px;
    min-height: 0;
    overflow-y: auto;
    padding: 12px 14px 20px;
    border-left: 1px solid var(--edge);
    background: var(--panel);
  }
  aside > :global(*) { flex-shrink: 0; }
  .tabs { display: grid; grid-template-columns: 1fr 1fr; gap: 4px; padding: 3px; border-radius: 10px; background: var(--booth); }
  .tabs.mode { background: var(--panel); }
  .tabs.four { grid-template-columns: repeat(4, auto); }
  .tabs button { border: 0; background: transparent; color: var(--dim); height: 28px; padding: 0 6px; }
  .tabs button.on { background: var(--raised); color: var(--ink); }
  blockquote { margin: 0; padding-left: 12px; border-left: 4px solid var(--who); }
  blockquote strong { color: var(--who); }
  blockquote p { font-size: 18px; line-height: 1.4; user-select: text; }
  .line-actions { margin-top: 8px; gap: 6px; }
  .choices .small { font-size: 11px; }
  .take input[type="radio"] { accent-color: var(--lamp); margin: 0 2px 0 8px; flex: none; }

  .deck { display: flex; flex-direction: column; gap: 8px; padding: 12px; border: 1px solid var(--edge); border-radius: 12px; background: var(--booth); }
  .deck.live { border-color: var(--rec); }
  .screen { position: relative; }
  .idle { position: absolute; inset: 0; display: grid; place-items: center; text-align: center; }
  .meter { height: 6px; border-radius: 3px; overflow: hidden; background: var(--raised); }
  .meter div { height: 100%; background: #4fd69c; }
  .meter div.low { background: var(--lamp); }
  .meter div.hot { background: var(--rec); }
  .status { text-align: center; min-height: 19px; }
  .center { justify-content: center; }
  .advice { color: var(--lamp); }
  .advice.hot { color: var(--rec); }
  .advice.ok { color: #4fd69c; }
  .controls { display: flex; align-items: center; justify-content: center; gap: 12px; padding: 2px 0; }
  .mic { width: 64px; height: 64px; padding: 0; border-radius: 50%; border: 0; background: var(--rec); color: #fff; flex: none; }

  section { display: flex; flex-direction: column; gap: 8px; }
  .take { display: flex; align-items: center; gap: 2px; border-radius: 9px; border: 1px solid transparent; padding-right: 4px; }
  .take.on { border-color: var(--lamp); background: var(--booth); }
  .name { flex-direction: column; align-items: flex-start; gap: 0; height: 40px; padding: 0 4px; line-height: 1.3; color: var(--ink) !important; }
  .name span { max-width: 100%; }

  details { border-top: 1px solid var(--edge); padding-top: 10px; }
  summary { display: flex; align-items: center; gap: 8px; font-weight: 600; list-style: none; cursor: pointer; }
  summary::-webkit-details-marker { display: none; }
  details[open] summary { margin-bottom: 10px; }
  .settings { display: grid; grid-template-columns: auto 1fr; align-items: center; gap: 8px 10px; margin-bottom: 10px; }
</style>
