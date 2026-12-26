export const languages = { "zh-CN": "简体中文", en: "English" } as const;
export type Locale = keyof typeof languages;
export type Language = "system" | Locale;

export function resolveLanguage(language: Language, system: string): Locale {
  if (language !== "system") return language;
  return /^zh(?:[-_]|$)/i.test(system) ? "zh-CN" : "en";
}

export type Preferences = {
  language: Language;
  theme: "system" | "light" | "dark";
  includeWSL: boolean;
  checkAppUpdates: boolean;
  collapsed: boolean;
};

export const preferencesKey = "fennec.preferences.v1";

export function readPreferences(
  storage: Pick<Storage, "getItem">,
): Preferences {
  const legacy = storage.getItem("theme");
  const defaults: Preferences = {
    language: "system",
    theme: legacy === "dark" || legacy === "light" ? legacy : "system",
    includeWSL: true,
    checkAppUpdates: true,
    collapsed: false,
  };
  try {
    const saved = JSON.parse(storage.getItem(preferencesKey) ?? "null");
    if (!saved || typeof saved !== "object") return defaults;
    const flag = (key: "includeWSL" | "checkAppUpdates" | "collapsed") =>
      typeof saved[key] === "boolean" ? saved[key] : defaults[key];
    return {
      language:
        typeof saved.language === "string" &&
        Object.hasOwn(languages, saved.language)
          ? saved.language
          : defaults.language,
      theme: ["light", "dark", "system"].includes(saved.theme)
        ? saved.theme
        : defaults.theme,
      includeWSL: flag("includeWSL"),
      checkAppUpdates: flag("checkAppUpdates"),
      collapsed: flag("collapsed"),
    };
  } catch {
    return defaults;
  }
}
