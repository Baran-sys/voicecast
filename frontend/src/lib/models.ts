import { t } from "./i18n.svelte";

export type { LocalModel } from "../../bindings/voicecast/internal/studio";

export function defaultThreshold(modelId: string): number {
  const lower = modelId.toLowerCase();
  if (["wespeaker", "ecapa", "eres2net", "campplus", "speechbrain"].some((m) => lower.includes(m))) {
    return 0.7;
  }
  return 0.8;
}

export const LANGUAGES = [
  { id: "" },
  { id: "tr" },
  { id: "en" },
  { id: "de" },
  { id: "fr" },
  { id: "es" },
  { id: "it" },
  { id: "ja" },
  { id: "ko" },
];

/** The display name of a language id; called while rendering so it follows the locale. */
export function languageLabel(id: string): string {
  switch (id) {
    case "tr":
      return t("Turkish", "Türkçe");
    case "en":
      return t("English", "İngilizce");
    case "de":
      return t("German", "Almanca");
    case "fr":
      return t("French", "Fransızca");
    case "es":
      return t("Spanish", "İspanyolca");
    case "it":
      return t("Italian", "İtalyanca");
    case "ja":
      return t("Japanese", "Japonca");
    case "ko":
      return t("Korean", "Korece");
    default:
      return t("Detect automatically", "Otomatik algıla");
  }
}
