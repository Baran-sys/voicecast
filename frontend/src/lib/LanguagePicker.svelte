<script lang="ts">
  // The interface language: English (default) or Turkish.
  import { i18n, setLocale, t } from "./i18n.svelte";

  const label = $derived(t("Interface language", "Arayüz dili"));
</script>

<select
  class="language"
  value={i18n.locale}
  title={label}
  aria-label={label}
  onchange={(event) => setLocale(event.currentTarget.value as "en" | "tr")}
>
  <option value="en">English</option>
  <option value="tr">Türkçe</option>
</select>

<style>
  .language {
    height: 32px;
    width: 96px;
    flex: none;
    padding: 0 8px;
    font-size: 13px;
    --wails-draggable: no-drag;
  }
</style>
