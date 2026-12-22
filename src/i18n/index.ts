import {
  createContext,
  useContext,
  useLayoutEffect,
  useSyncExternalStore,
} from "react";
import { isMyGo, locale as desktopLocale, onLocaleChange } from "mygo-runtime";
import {
  resolveLanguage,
  type Language,
  type Locale,
} from "@/features/settings/preferences";
import { english } from "./en";
import { translateMessage } from "./messages";

export type Translator = (
  key: keyof typeof english,
  values?: Record<string, string | number>,
) => string;
function createLanguage(locale: Locale) {
  const t: Translator = (key, values) => {
    const text = locale === "en" ? english[key] : key;
    return values
      ? text.replace(/\{(\w+)\}/g, (token, name) =>
          String(values[name] ?? token),
        )
      : text;
  };
  // Keep the original messages in state so cached scan results switch languages too.
  const msg = (value?: string) =>
    locale === "en" && value ? translateMessage(value) : (value ?? "");
  return { t, msg, locale };
}
const locales = { "zh-CN": createLanguage("zh-CN"), en: createLanguage("en") };
export const LanguageContext = createContext(locales["zh-CN"]);
export function useI18n() {
  return useContext(LanguageContext);
}
function subscribe(notify: () => void) {
  if (isMyGo()) return onLocaleChange(notify);
  window.addEventListener("languagechange", notify);
  return () => window.removeEventListener("languagechange", notify);
}
export function useLanguage(language: Language) {
  const locale = useSyncExternalStore(subscribe, () =>
    resolveLanguage(language, isMyGo() ? desktopLocale() : navigator.language),
  );
  useLayoutEffect(() => {
    document.documentElement.lang = locale;
  }, [locale]);
  return locales[locale];
}
