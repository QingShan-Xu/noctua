import { Check, ChevronDown, Copy, Moon, Sun, X } from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";

export function ThemeButton() {
  const key = "noctua.charts.theme";
  const [theme, set] = useState(() => {
    try {
      return localStorage.getItem(key) || "auto";
    } catch {
      return "auto";
    }
  });
  const [systemDark, follow] = useState(() => matchMedia("(prefers-color-scheme: dark)").matches);
  const dark = theme === "auto" ? systemDark : theme === "dark";
  useEffect(() => {
    const preference = matchMedia("(prefers-color-scheme: dark)");
    const sync = () => follow(preference.matches);
    preference.addEventListener("change", sync);
    return () => preference.removeEventListener("change", sync);
  }, []);
  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
    document.documentElement.style.colorScheme = dark ? "dark" : "light";
  }, [dark]);
  function choose(value: string) {
    try {
      localStorage.setItem(key, value);
    } catch {}
    set(value);
  }
  const label = dark ? "切换至浅色模式" : "切换至深色模式";
  return (
    <button
      className="icon"
      aria-label={label}
      title={label + " · Shift 点击恢复跟随系统"}
      onContextMenu={(e) => {
        e.preventDefault();
        choose("auto");
      }}
      onClick={(e) => choose(e.shiftKey ? "auto" : dark ? "light" : "dark")}
    >
      {dark ? <Sun size={18} /> : <Moon size={18} />}
    </button>
  );
}

export function Segments<T extends string>({
  label,
  options,
  disabled,
  value,
  onChange,
}: {
  label: string;
  options: Record<T, string>;
  disabled?: Partial<Record<T, string>>;
  value: T;
  onChange: (value: T) => void;
}) {
  return (
    <div className="segments" role="group" aria-label={label}>
      {(Object.keys(options) as T[]).map((id) => (
        <button
          key={id}
          title={disabled?.[id]}
          disabled={!!disabled?.[id]}
          aria-pressed={id === value}
          onClick={() => onChange(id)}
        >
          {options[id]}
        </button>
      ))}
    </div>
  );
}

export function Picker<T extends string>({
  value,
  onChange,
  options,
  label,
}: {
  value: T;
  onChange: (v: T) => void;
  options: Record<string, string>;
  label: string;
}) {
  return (
    <label className="picker">
      {options[value]}
      <ChevronDown size={13} />
      <select aria-label={label} value={value} onChange={(e) => onChange(e.target.value as T)}>
        {Object.entries(options).map(([id, text]) => (
          <option key={id} value={id}>
            {text}
          </option>
        ))}
      </select>
    </label>
  );
}
export function CopyISBN({ value }: { value: string }) {
  const [note, set] = useState("");
  useEffect(() => {
    if (note) {
      const t = setTimeout(() => set(""), 1800);
      return () => clearTimeout(t);
    }
  }, [note]);
  return (
    <button
      type="button"
      className="isbn"
      title={note || "复制 ISBN"}
      aria-label={"复制 ISBN " + value}
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(value);
          set("已复制");
        } catch {
          set("复制失败");
        }
      }}
    >
      {value}
      {note === "已复制" ? <Check size={14} /> : <Copy size={14} />}
      {note && (
        <span role="status" className="copy-note">
          {note}
        </span>
      )}
    </button>
  );
}
export function Drawer({
  children,
  title,
  close,
}: {
  children: ReactNode;
  title: string;
  close: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const el = dialog.current!;
    const top = window.scrollY;
    el.showModal();
    return () => {
      el.close();
      window.scrollTo(0, top);
    };
  }, []);
  return (
    <dialog
      ref={dialog}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault();
        close();
      }}
      onClick={(e) => {
        if (e.target === dialog.current) close();
      }}
    >
      <div className="sheet">
        <header className="drawer-heading">
          <h2>{title}</h2>
          <button className="icon" aria-label="关闭" onClick={close}>
            <X size={20} />
          </button>
        </header>
        {children}
      </div>
    </dialog>
  );
}
export function Empty({ title }: { title: string }) {
  return (
    <section className="empty" role="status">
      <h2>{title}</h2>
    </section>
  );
}
