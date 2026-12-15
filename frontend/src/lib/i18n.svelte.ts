// The language of the interface. English is the default; Turkish is the other
// option and is remembered between runs.
import { Service } from "../../bindings/voicecast/internal/studio";

export type Locale = "en" | "tr";

const STORAGE_KEY = "locale";

export const i18n = $state({ locale: "en" as Locale });

/** Gives the text for the current interface language: `t("English", "Türkçe")`. */
export function t(en: string, tr: string): string {
  return i18n.locale === "tr" ? tr : en;
}

/** The noun for a count in the current language: "1 line", "2 lines", "1 replik", "2 replik". */
export function plural(n: number, enOne: string, enMany: string, tr: string): string {
  if (i18n.locale === "tr") return tr;
  return n === 1 ? enOne : enMany;
}

function apply(locale: Locale) {
  i18n.locale = locale;
  if (typeof document !== "undefined") document.documentElement.lang = locale;
  try {
    localStorage.setItem(STORAGE_KEY, locale);
  } catch {
    // Without storage the choice still holds for this run.
  }
}

/** Picks the remembered language before the first render. */
export function initLocale() {
  let saved: string | null = null;
  try {
    saved = localStorage.getItem(STORAGE_KEY);
  } catch {
    // Keep the default.
  }
  apply(saved === "tr" ? "tr" : "en");
}

/** Tells the backend in which language to write its messages. */
export function syncLocale() {
  Service.SetUILanguage(i18n.locale).catch(() => {
    // The interface works even when the backend cannot be reached yet.
  });
}

/** Switches the whole app, including the messages the backend sends. */
export function setLocale(locale: Locale) {
  if (locale === i18n.locale) return;
  apply(locale);
  syncLocale();
}
