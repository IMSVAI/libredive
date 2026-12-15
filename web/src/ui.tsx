export function Spinner({
  label = "Loading…",
  compact = false,
  iconOnly = false,
}: {
  label?: string;
  compact?: boolean;
  iconOnly?: boolean;
}) {
  return (
    <span
      className={`loading-indicator ${compact ? "compact" : ""}`}
      role="status"
      aria-label={iconOnly ? label : undefined}
    >
      <i className="fa fa-circle-o-notch fa-spin" aria-hidden="true" />
      {!iconOnly && <span>{label}</span>}
    </span>
  );
}

export const themes = [
  ["github-light", "GitHub Light", "light"],
  ["light-plus", "Light+", "light"],
  ["solarized-light", "Solarized Light", "light"],
  ["github-dark", "GitHub Dark", "dark"],
  ["dark-plus", "Dark+", "dark"],
  ["one-dark-pro", "One Dark Pro", "dark"],
  ["dracula", "Dracula", "dark"],
  ["monokai", "Monokai", "dark"],
  ["solarized-dark", "Solarized Dark", "dark"],
  ["nord", "Nord", "dark"],
] as const;
