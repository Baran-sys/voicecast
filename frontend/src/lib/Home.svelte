<script lang="ts">
  import { onMount } from "svelte";
  import type { Summary } from "../../bindings/voicecast/internal/studio";
  import Icon from "./Icon.svelte";
  import { Service, app, asProject, clock, errorText, exportProject, notify, run } from "./app.svelte";
  import { plural, t } from "./i18n.svelte";

  let { onimport }: { onimport: (path: string) => void } = $props();

  let projects = $state<Summary[]>([]);
  let deleting = $state("");
  let renaming = $state("");
  let renameDraft = $state("");

  async function load() {
    try {
      projects = (await Service.ListProjects()) ?? [];
    } catch (error) {
      notify(errorText(error), true);
    }
  }

  onMount(load);

  async function pick() {
    try {
      const path = await Service.PickMedia();
      if (path) onimport(path);
    } catch (error) {
      notify(errorText(error), true);
    }
  }

  async function open(id: string) {
    const project = await run(t("Opening project", "Proje açılıyor"), () => Service.OpenProject(id));
    if (!project) return;
    app.project = asProject(project);
    if (project.notice) notify(project.notice, true);
  }

  async function remove(id: string) {
    deleting = "";
    await run(t("Deleting project", "Proje siliniyor"), () => Service.DeleteProject(id));
    load();
  }

  function startRename(p: Summary) {
    deleting = "";
    renaming = p.id;
    renameDraft = p.name;
  }

  async function saveRename(id: string) {
    if (renaming !== id) return;
    renaming = "";
    const next = renameDraft.trim();
    if (!next) return;
    try {
      await Service.RenameProject(id, next);
      await load();
    } catch (error) {
      notify(errorText(error), true);
    }
  }
</script>

<div class="home">
  <div class="inner">
    <h1>{t("Which scene will you voice?", "Hangi sahneyi seslendireceksiniz?")}</h1>

    {#each app.problems as problem}
      <p class="problem row"><Icon name="warning-circle" />{problem}</p>
    {/each}

    <button class="drop" data-file-drop-target onclick={pick}>
      <Icon name="film-strip" size={40} />
      <strong>{t("Drop a video, an audio file or a project zip", "Video, ses dosyası ya da proje zip'i bırakın")}</strong>
      <span class="dim">{t(
        "or click to choose: mp4, mov, mkv, wav, mp3, zip (an exported project)",
        "ya da seçmek için tıklayın: mp4, mov, mkv, wav, mp3, zip (dışa aktarılmış proje)",
      )}</span>
    </button>

    {#if projects.length}
      <h2>{t("Projects", "Projeler")}</h2>
      <ul>
        {#each projects as p (p.id)}
          <li class="row">
            {#if renaming === p.id}
              <input
                class="grow rename-input"
                type="text"
                bind:value={renameDraft}
                aria-label={t("Project name", "Proje adı")}
                onkeydown={(e) => {
                  if (e.key === "Enter") saveRename(p.id);
                  else if (e.key === "Escape") renaming = "";
                }}
              />
              <button class="primary" onclick={() => saveRename(p.id)}>{t("Save", "Kaydet")}</button>
              <button class="quiet icon" onclick={() => (renaming = "")} aria-label={t("Cancel", "Vazgeç")}><Icon name="x" /></button>
            {:else}
              <button class="quiet grow open" onclick={() => open(p.id)}>
                <Icon name={p.hasVideo ? "file-video" : "file-audio"} size={20} />
                <span class="grow ellipsis name">{p.name}</span>
                <span class="dim num"
                  >{p.characters ? `${p.characters} ${plural(p.characters, "character", "characters", "karakter")}, ` : ""}{clock(p.duration)}</span
                >
              </button>
              <button
                class="quiet icon"
                onclick={() => startRename(p)}
                title={t("Rename project", "Proje adını değiştir")}
                aria-label={t("Rename project", "Proje adını değiştir")}
              >
                <Icon name="pencil-simple" />
              </button>
              <button
                class="quiet icon"
                onclick={() => exportProject(p.id)}
                title={t("Pack as zip", "Zip olarak paketle")}
                aria-label={t("Pack the project as a zip", "Projeyi zip olarak paketle")}
              >
                <Icon name="file-zip" />
              </button>
              {#if deleting === p.id}
                <button class="danger" onclick={() => remove(p.id)}>{t("Delete with recordings", "Kayıtlarla birlikte sil")}</button>
                <button class="quiet icon" onclick={() => (deleting = "")} aria-label={t("Cancel", "Vazgeç")}><Icon name="x" /></button>
              {:else}
                <button class="quiet icon" onclick={() => (deleting = p.id)} aria-label={t("Delete project", "Projeyi sil")}
                  ><Icon name="trash" /></button
                >
              {/if}
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
  </div>
</div>

<style>
  .home { flex: 1; overflow-y: auto; }
  .inner { max-width: 680px; margin: 0 auto; padding: 48px 24px; display: flex; flex-direction: column; gap: 18px; }
  h1 { font: 700 38px/1.1 var(--narrow); }
  .problem { color: var(--lamp); }
  .drop {
    height: 210px;
    flex-direction: column;
    gap: 10px;
    border: 2px dashed var(--edge);
    border-radius: 16px;
    background: var(--panel);
  }
  .drop strong { font-size: 17px; }
  .drop:hover, .drop:global(.file-drop-target-active) { border-color: var(--lamp) !important; color: var(--lamp); }
  ul { margin: 0; padding: 0; list-style: none; }
  li { border-bottom: 1px solid var(--edge); padding: 4px 0; }
  .open { height: 44px; justify-content: flex-start; text-align: left; }
  .name { color: var(--ink); font-size: 14px; }
  .rename-input { height: 34px; margin: 5px 0; font-size: 14px; }
</style>
