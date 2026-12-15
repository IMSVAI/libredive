import { useCallback, useEffect, useRef, useState } from "react";
import { api, errorText } from "./api";
import { themes } from "./ui";

const defaultTheme = "github-light";
const endpoint = "/settings/appearance";

function validTheme(theme: string | null | undefined) {
  return themes.some(([id]) => id === theme);
}

function legacyTheme() {
  try {
    const value = localStorage.getItem("libredive-theme");
    return value && validTheme(value) ? value : "";
  } catch {
    return "";
  }
}

function setDocumentTheme(theme: string) {
  document.documentElement.dataset.theme = theme;
}

export function initializeTheme() {
  const initial = document.documentElement.dataset.theme;
  if (!validTheme(initial)) setDocumentTheme(legacyTheme() || defaultTheme);
}

type Preferences = {theme:string};
export type Appearance = {
  theme: string;
  saving: boolean;
  error: string;
  save: (theme: string) => Promise<void>;
};

export function useAppearance(active: boolean) {
  const [theme, setTheme] = useState(() => document.documentElement.dataset.theme || defaultTheme);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const migrate = useRef(legacyTheme());
  const request = useRef(0);

  const apply = useCallback((value: string) => {
    const next = validTheme(value) ? value : defaultTheme;
    setDocumentTheme(next);
    setTheme(next);
  }, []);

  const refresh = useCallback(async () => {
    if (!active) return;
    const id = ++request.current;
    try {
      let settings = await api<Preferences>(endpoint);
      if (id !== request.current) return;
      if (!settings.theme && migrate.current) {
        settings = await api<Preferences>(endpoint, {theme:migrate.current,ifUnset:true}, "PUT");
      }
      if (id !== request.current) return;
      migrate.current = "";
      apply(settings.theme);
    } catch {
      if (id === request.current) setError("Could not load appearance settings.");
    }
  }, [active, apply]);

  useEffect(() => {
    if (!active) return;
    void refresh();
    return () => {
      request.current++;
    };
  }, [active, refresh]);

  const savePreference = async (next: Partial<Preferences>) => {
    setSaving(true);
    setError("");
    try {
      request.current++;
      const settings = await api<Preferences>(endpoint, next, "PUT");
      apply(settings.theme);
    } catch (err) {
      setError(errorText(err, "Could not save the preference"));
    } finally {
      setSaving(false);
    }
  };

  return {
    theme, saving, error,
    save: (next: string) => savePreference({ theme: next }),
  };
}
