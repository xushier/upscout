import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";

export type ThemeMode = "light" | "dark" | "system";
export type ThemeColor = "blue" | "cyan" | "emerald" | "violet" | "orange" | "rose";

export const themeColors: { value: ThemeColor; label: string; preview: string }[] = [
  { value: "blue", label: "海蓝", preview: "oklch(0.55 0.19 255)" },
  { value: "cyan", label: "青碧", preview: "oklch(0.6 0.13 210)" },
  { value: "emerald", label: "森绿", preview: "oklch(0.6 0.15 155)" },
  { value: "violet", label: "星紫", preview: "oklch(0.56 0.2 295)" },
  { value: "orange", label: "暖橙", preview: "oklch(0.65 0.18 55)" },
  { value: "rose", label: "玫红", preview: "oklch(0.6 0.2 10)" },
];

const MODE_KEY = "upscout.mode";
const THEME_KEY = "upscout.theme";

interface ThemeContextValue {
  mode: ThemeMode;
  theme: ThemeColor;
  dark: boolean;
  setMode: (mode: ThemeMode) => void;
  setTheme: (theme: ThemeColor) => void;
  applyServer: (mode: ThemeMode, theme: ThemeColor) => void;
}

const ThemeContext = createContext<ThemeContextValue | null>(null);

function readMode(): ThemeMode {
  const v = localStorage.getItem(MODE_KEY);
  return v === "light" || v === "dark" || v === "system" ? v : "system";
}

function readTheme(): ThemeColor {
  const v = localStorage.getItem(THEME_KEY);
  return themeColors.some((t) => t.value === v) ? (v as ThemeColor) : "blue";
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [mode, setModeState] = useState<ThemeMode>(readMode);
  const [theme, setThemeState] = useState<ThemeColor>(readTheme);
  const [systemDark, setSystemDark] = useState(() => window.matchMedia("(prefers-color-scheme: dark)").matches);

  useEffect(() => {
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);

  const dark = mode === "dark" || (mode === "system" && systemDark);

  useEffect(() => {
    document.documentElement.setAttribute("data-theme", theme);
    document.documentElement.classList.toggle("dark", dark);
    localStorage.setItem(MODE_KEY, mode);
    localStorage.setItem(THEME_KEY, theme);
  }, [mode, theme, dark]);

  const setMode = useCallback((next: ThemeMode) => setModeState(next), []);
  const setTheme = useCallback((next: ThemeColor) => setThemeState(next), []);
  const applyServer = useCallback((nextMode: ThemeMode, nextTheme: ThemeColor) => {
    setModeState(nextMode);
    setThemeState(themeColors.some((t) => t.value === nextTheme) ? nextTheme : "blue");
  }, []);

  const value = useMemo(
    () => ({ mode, theme, dark, setMode, setTheme, applyServer }),
    [mode, theme, dark, setMode, setTheme, applyServer],
  );

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

export function useTheme() {
  const ctx = useContext(ThemeContext);
  if (!ctx) throw new Error("useTheme 必须在 ThemeProvider 内使用");
  return ctx;
}
