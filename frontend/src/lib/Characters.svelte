<script lang="ts">
  import { onDestroy } from "svelte";
  import Icon from "./Icon.svelte";
  import { Service, app, apply, character, clock, errorText, media, notify } from "./app.svelte";
  import { player } from "./player.svelte";
  import { Recorder } from "./recorder";

  let { onreanalyze }: { onreanalyze: () => void } = $props();

  let list: HTMLUListElement;

  // Collapsible voice-similarity test (never placed on any scene line).
  const recorder = new Recorder();
  let recording = $state(false);
  let starting = $state(false);
  let elapsed = $state(0);
  let decibels = $state(-60);
  let recentPeak = $state(0);
  let speechSeconds = $state(0);
  let maxPeakDb = $state(-120);
  let metered = $state(false);
  let startedAt = 0;
  let activeTestId = $state("");

  const count = (id: string) => app.project!.lines.filter((l) => l.characterId === id).length;
  const freeTakes = $derived(app.project!.takes.filter((t) => !t.lineId));
  const activeTest = $derived(freeTakes.find((t) => t.id === activeTestId) ?? freeTakes.at(-1));
  const advice = $derived.by(() => {
    if (!recording || !metered) return { text: "", level: "" as "" | "warn" | "hot" | "ok" };
    if (recentPeak > 0.97) return { text: "Ses patlıyor, biraz uzaklaşın.", level: "hot" as const };
    if (elapsed >= 0.8 && maxPeakDb < -52) return { text: "Ses gelmiyor — mikrofonu kontrol edin.", level: "hot" as const };
    if (elapsed >= 0.8 && maxPeakDb < -30) return { text: "Ses çok kısık, mikrofona yaklaşın.", level: "warn" as const };
    if (elapsed >= 0.4 && speechSeconds < 0.5) return { text: "Biraz daha konuşun (en az 0,5 sn).", level: "warn" as const };
    if (speechSeconds >= 0.5) return { text: "Ses seviyesi iyi", level: "ok" as const };
    return { text: "", level: "" as const };
  });

  /** Asks which character the lines of this one should go to. */
  function offerMove(id: string) {
    player.pause();
    player.endSolo();
    app.moving = id;
  }

  /** For a voice the analysis missed or put together with another one. */
  async function add() {
    player.pause();
    player.endSolo();
    const before = app.project!.characters.length;
    const project = await apply("Karakter ekleniyor", () => Service.AddCharacter(app.project!.id));
    const id = project && project.characters.length > before ? project.characters.at(-1)!.id : "";
    // Scroll the new row into view and select its name, so it can be typed over.
    requestAnimationFrame(() => {
      const row = id ? list?.querySelector<HTMLElement>(`[data-who="${id}"]`) : null;
      row?.scrollIntoView({ block: "nearest" });
      row?.querySelector<HTMLInputElement>("input")?.select();
    });
  }

  async function remove(id: string) {
    await apply("Karakter siliniyor", () => Service.DeleteCharacter(app.project!.id, id));
  }

  function discardTest() {
    recording = false;
    recorder.release();
  }

  onDestroy(discardTest);

  async function toggleTestRecord() {
    if (recording) return stopTestRecord();
    if (starting || app.busy) return;
    starting = true;
    player.pause();
    player.stopClip();
    try {
      const deviceId = localStorage.getItem("mic") ?? "";
      const autoGain = (localStorage.getItem("autoGain") ?? "1") === "1";
      elapsed = 0;
      decibels = -60;
      recentPeak = 0;
      speechSeconds = 0;
      maxPeakDb = -120;
      metered = false;
      startedAt = performance.now();
      await recorder.start({ deviceId, autoGain }, (level) => {
        elapsed = (performance.now() - startedAt) / 1000;
        recentPeak = level.peak;
        decibels = level.peak > 0 ? Math.max(-60, 20 * Math.log10(level.peak)) : -60;
        speechSeconds = level.speechSeconds;
        maxPeakDb = level.maxPeakDb;
        metered = level.metered;
      });
      startedAt = performance.now();
      recording = true;
    } catch (error) {
      discardTest();
      notify(errorText(error), true);
    } finally {
      starting = false;
    }
  }

  async function stopTestRecord() {
    if (!recording) return;
    recording = false;
    const result = await recorder.stop();
    if (result.duration < 0.5) {
      notify("Kayıt çok kısa (en az 0,5 sn olmalı). Tekrar deneyin.", true);
      return;
    }
    if (result.metered && (result.loudDb < -62 || result.maxPeakDb < -52)) {
      notify("Kayıtta ses duyulmadı (seviye çok düşük). Mikrofonu kontrol edin.", true);
      return;
    }
    if (result.metered && result.speechSeconds < 0.25) {
      notify("Kayıtta yeterli konuşma algılanmadı. Tekrar deneyin.", true);
      return;
    }
    if (result.metered && result.maxPeakDb < -30) {
      notify("Ses seviyesi kısık, yükseltilerek ölçülüyor...");
    }
    const project = await apply("Benzerlik ölçülüyor", () =>
      Service.SaveRecording(app.project!.id, "", "", result.data, false, "knnvc"),
    );
    const newest = project?.takes.at(-1);
    if (newest) {
      activeTestId = newest.id;
      if (newest.warning) notify(newest.warning, true);
    }
  }

  async function uploadTestFile() {
    if (recording || app.busy) return;
    try {
      const path = await Service.PickAudio();
      if (!path) return;
      const project = await apply("Benzerlik ölçülüyor", () =>
        Service.AddTakeFromFile(app.project!.id, "", "", path, false, "knnvc"),
      );
      const newest = project?.takes.at(-1);
      if (newest) {
        activeTestId = newest.id;
        if (newest.warning) notify(newest.warning, true);
      }
    } catch (error) {
      notify(errorText(error), true);
    }
  }

  async function removeTest(id: string) {
    player.stopClip();
    await apply("Test kaydı siliniyor", () => Service.DeleteTake(app.project!.id, id));
  }
</script>

<aside>
  <div class="row head">
    <Icon name="users-three" size={18} />
    <h2 class="grow">{app.project!.characters.length} karakter</h2>
    <button class="quiet icon" onclick={add} title="Yeni karakter ekle" aria-label="Yeni karakter ekle">
      <Icon name="plus" />
    </button>
    <button class="quiet icon" onclick={onreanalyze} title="Yeniden analiz et" aria-label="Yeniden analiz et">
      <Icon name="arrow-counter-clockwise" />
    </button>
  </div>

  <ul bind:this={list}>
    {#each app.project!.characters as c (c.id)}
      <li style:--who={c.color} data-who={c.id}>
        <button
          class="quiet icon sample"
          disabled={count(c.id) === 0}
          onclick={() => (player.solo === c.id ? player.toggle() : player.playSolo(c.id))}
          title="Videoyla birlikte yalnız bu karakteri dinle"
          aria-label="{c.name} repliklerini videoyla dinle"
        >
          <Icon name={player.solo === c.id && player.playing ? "pause-fill" : "play-fill"} size={12} />
        </button>
        <div class="grow">
          <input
            type="text"
            value={c.name}
            aria-label="Karakter adı"
            onchange={(e) => apply("Ad kaydediliyor", () => Service.RenameCharacter(app.project!.id, c.id, e.currentTarget.value))}
            onkeydown={(e) => e.key === "Enter" && e.currentTarget.blur()}
          />
          <span class="dim num">
            {count(c.id) ? `${count(c.id)} replik, ${clock(c.seconds)}` : "henüz replik yok"}
          </span>
        </div>
        {#if count(c.id) === 0}
          <button
            class="quiet icon"
            onclick={() => remove(c.id)}
            title="Boş karakteri sil"
            aria-label="{c.name} karakterini sil"
          >
            <Icon name="trash" />
          </button>
        {:else}
          <button
            class="quiet icon"
            onclick={() => offerMove(c.id)}
            title="Bütün repliklerini başka bir karaktere taşı"
            aria-label="{c.name} karakterinin bütün repliklerini başka karaktere taşı"
          >
            <Icon name="git-merge" />
          </button>
        {/if}
      </li>
    {/each}
  </ul>

  <details class="probe">
    <summary><Icon name="user-sound" />Ses benzerliği testi</summary>
    <div class="probe-body">
      <p class="dim hint">Sahneye eklenmez; yalnızca karakterlere benzerliği ölçer.</p>
      <div class="row probe-actions">
        <button class="grow" class:rec={recording} disabled={starting} onclick={toggleTestRecord}>
          <Icon name={recording ? "stop-fill" : "microphone-fill"} size={13} />
          {recording ? `Bitir (${elapsed.toFixed(1)}s)` : "Kayıt al"}
        </button>
        {#if recording}
          <button onclick={discardTest} aria-label="İptal"><Icon name="x" /></button>
        {:else}
          <button class="grow" onclick={uploadTestFile}>
            <Icon name="upload-simple" />Dosya yükle
          </button>
        {/if}
      </div>
      {#if recording}
        <div class="meter">
          <div style:width="{((decibels + 60) / 60) * 100}%" class:hot={decibels > -3} class:low={decibels < -30}></div>
        </div>
        <p class="live-status num">
          {#if metered}
            <span class="dim">{Math.round(decibels)} dB</span>
          {/if}
          {#if advice.text}
            <span class="advice" class:hot={advice.level === "hot"} class:ok={advice.level === "ok"}>
              {metered ? " · " : ""}{advice.text}
            </span>
          {/if}
        </p>
      {/if}

      {#if freeTakes.length}
        <div class="tests">
          {#each freeTakes as t, i (t.id)}
            {@const url = media(t.rendered, t.revision)}
            <div class="test-row" class:on={t.id === activeTest?.id}>
              <button class="quiet icon" onclick={() => player.toggleClip(url, null)} aria-label="Test kaydını dinle">
                <Icon name={player.clipUrl === url && player.clipPlaying ? "pause-fill" : "play-fill"} size={11} />
              </button>
              <button class="quiet grow test-name" onclick={() => (activeTestId = t.id)}>
                <span class="ellipsis">Test {i + 1}</span>
                <span class="dim num">{t.duration.toFixed(1)} sn</span>
              </button>
              <button class="quiet icon" onclick={() => removeTest(t.id)} aria-label="Test kaydını sil">
                <Icon name="trash" size={12} />
              </button>
            </div>
          {/each}
        </div>
      {/if}

      {#if activeTest}
        {#if activeTest.matches.length}
          <div class="matches">
            {#if activeTest.matches[0].score < 0.3}
              <p class="dim hint">Hiçbir karaktere belirgin bir benzerlik yok.</p>
            {/if}
            {#each activeTest.matches as m, i (m.characterId)}
              {@const c = character(m.characterId)}
              {#if c}
                {@const best = i === 0 && m.score >= 0.3}
                <div class="match" style:--who={c.color}>
                  <span class="ellipsis" class:best>{c.name}{best ? " ★" : ""}</span>
                  <span class="num">%{Math.round(m.score * 100)}</span>
                  <div class="bar"><div style:width="{m.score * 100}%"></div></div>
                </div>
              {/if}
            {/each}
          </div>
        {:else}
          <p class="dim hint">Bu kayıtta konuşma bulunamadı.</p>
        {/if}
      {/if}
    </div>
  </details>

  <button class="again" onclick={() => (app.settingsOpen = true)}>
    <Icon name="users-three" />Karakterleri yeniden ayır
  </button>
</aside>

<style>
  aside { display: flex; flex-direction: column; min-height: 0; border-right: 1px solid var(--edge); }
  .head { padding: 12px 8px 8px 14px; flex: none; }
  ul { margin: 0; padding: 0 8px 12px; list-style: none; overflow-y: auto; flex: 1; min-height: 0; }
  .again { margin: 8px 10px 12px; flex: none; }
  li { display: flex; align-items: center; gap: 4px; padding: 8px 2px 8px 0; border-bottom: 1px solid var(--edge); }
  .sample { background: var(--who) !important; color: #11131c !important; border-radius: 50%; width: 30px; height: 30px; margin-right: 4px; }
  li input { width: 100%; height: 24px; padding: 0 4px; border-color: transparent; background: transparent; font-weight: 600; }
  li span { display: block; padding-left: 5px; font-size: 12px; }

  .probe { flex: none; border-top: 1px solid var(--edge); padding: 10px 10px 4px; }
  .probe summary { display: flex; align-items: center; gap: 6px; font-weight: 600; font-size: 13px; list-style: none; cursor: pointer; }
  .probe summary::-webkit-details-marker { display: none; }
  .probe-body { display: flex; flex-direction: column; gap: 8px; margin-top: 8px; max-height: 290px; overflow-y: auto; }
  .hint { font-size: 11px; line-height: 1.35; }
  .probe-actions { gap: 6px; }
  .probe-actions button { height: 30px; padding: 0 8px; font-size: 12px; }
  .probe-actions button.rec { background: var(--rec); border-color: var(--rec); color: #fff; }
  .meter { height: 5px; border-radius: 3px; overflow: hidden; background: var(--raised); flex: none; }
  .meter div { height: 100%; background: #4fd69c; }
  .meter div.low { background: var(--lamp); }
  .meter div.hot { background: var(--rec); }
  .live-status { font-size: 11px; line-height: 1.35; }
  .advice { color: var(--lamp); }
  .advice.hot { color: var(--rec); }
  .advice.ok { color: #4fd69c; }
  .tests { display: flex; flex-direction: column; gap: 2px; }
  .test-row { display: flex; align-items: center; gap: 2px; border-radius: 7px; border: 1px solid transparent; }
  .test-row.on { border-color: var(--edge); background: var(--booth); }
  .test-name { display: flex; align-items: center; justify-content: space-between; gap: 6px; height: 28px; padding: 0 4px; font-size: 12px; color: var(--ink) !important; }
  .matches { display: flex; flex-direction: column; gap: 6px; }
  .match { display: grid; grid-template-columns: 1fr auto; gap: 2px 6px; font-size: 12px; }
  .best { font-weight: 700; }
  .bar { grid-column: 1 / -1; height: 5px; border-radius: 3px; background: var(--booth); overflow: hidden; }
  .bar div { height: 100%; background: var(--who); }
</style>
