import { useRef, useState, type ReactNode } from "react";
import { useDetailsDismiss } from "./use-dismiss";

export type ConfigOption = {
  id: string;
  name: string;
  description?: string;
  type: "select" | "boolean";
  currentValue: string | boolean;
  options?: Array<{ value: string; name: string; description?: string }>;
};

export type AgentSnapshot = {
  name: string;
  turn: "idle" | "running" | "cancelling";
  activeTurnId?: string;
  queue: Array<{ id: string; params: unknown; createdAt: string }>;
  pendingRequests: Array<{ id: string; payload: any }>;
  lastSequence: number;
  promptCapabilities?: Record<string, boolean>;
  modes?: {
    availableModes?: Array<{ id: string; name: string; description?: string }>;
    currentModeId?: string;
  };
  configOptions?: ConfigOption[];
  autoApprove?: boolean;
};

// Booleans are picked with the same choice buttons as selects, so every setting
// in the panel reads and works the same way. Off comes first so that the
// enabled side is always the right-hand one, as it is on the switches in
// Settings.
const BOOLEAN_CHOICES = [
  { value: false, name: "Off" },
  { value: true, name: "On" },
];

const OFF_CHOICE = /^(off|no|none|never|false|disabled?)$/i;
const ON_CHOICE = /^(on|yes|always|true|enabled?)$/i;

// An agent picks its own order for the choices it offers, so a two-state option
// coming from one would otherwise sit the opposite way round to YOLO mode and
// to every other toggle in the app. Order it here rather than trust it.
function orderedChoices<T extends { value: string; name: string }>(
  choices: T[],
): T[] {
  if (choices.length !== 2) return choices;
  const matches = (choice: T, pattern: RegExp) =>
    pattern.test(choice.value) || pattern.test(choice.name);
  const reversed =
    matches(choices[0], ON_CHOICE) && matches(choices[1], OFF_CHOICE);
  return reversed ? [choices[1], choices[0]] : choices;
}

export default function AgentConfigMenu({
  snapshot,
  onChange,
  onAutoApproveChange = async () => {},
  onReset,
  resetting,
  resetIcon,
  onToggleRunning,
  running,
  onSwitchHarness,
}: {
  snapshot?: AgentSnapshot;
  onChange: (option: ConfigOption, value: string | boolean) => Promise<void>;
  onAutoApproveChange?: (enabled: boolean) => Promise<void>;
  onReset?: () => void;
  resetting?: boolean;
  resetIcon: ReactNode;
  onToggleRunning?: () => void;
  running?: boolean;
  onSwitchHarness: () => void;
}) {
  const [saving, setSaving] = useState("");
  const menuRef = useRef<HTMLDetailsElement>(null);
  useDetailsDismiss(menuRef);
  const options: ConfigOption[] = snapshot?.configOptions?.length
    ? snapshot.configOptions
    : snapshot?.modes?.availableModes?.length
      ? [
          {
            id: "mode",
            name: "Mode",
            type: "select",
            currentValue: snapshot.modes.currentModeId || "",
            options: snapshot.modes.availableModes.map((mode) => ({
              value: mode.id,
              name: mode.name,
              description: mode.description,
            })),
          },
        ]
      : [];
  // imrs-base turns paddock's auto-approve on for every bot, so a teammate's
  // imrs_base_send never waits on a person. There is no switch to show.
  const showAutoApprove = false;
  function closeMenu() {
    if (menuRef.current) {
      menuRef.current.open = false;
      menuRef.current.querySelector<HTMLElement>(":scope > summary")?.focus();
    }
  }
  async function change(option: ConfigOption, value: string | boolean) {
    setSaving(option.id);
    try {
      await onChange(option, value);
    } finally {
      setSaving("");
    }
  }
  async function changeAuto(enabled: boolean) {
    setSaving("auto-approve");
    try {
      await onAutoApproveChange(enabled);
    } finally {
      setSaving("");
    }
  }
  const summary = options
    .map(
      (option) =>
        option.options?.find((item) => item.value === option.currentValue)
          ?.name,
    )
    .filter(Boolean)
    .slice(0, 2)
    .join(" · ");
  const label = summary;
  return (
    <>
    <details className="agent-config" ref={menuRef}>
      <summary title="Agent menu" aria-label={label ? `Agent menu, ${label}` : "Agent menu"}>
        <i className="fa fa-sliders" aria-hidden="true" />
        <span>{label}</span>
      </summary>
      <div className="agent-config-panel">
        <section className="agent-menu-actions" aria-label="Agent actions">
          {onReset && <button type="button" disabled={resetting} onClick={() => { closeMenu(); onReset(); }}>
            {resetting ? <i className="fa fa-circle-o-notch fa-spin" aria-hidden="true" /> : resetIcon}
            {resetting ? "Resetting…" : "Reset"}
          </button>}
          <button type="button" disabled={resetting} onClick={() => { closeMenu(); onSwitchHarness(); }}>
            <i className="fa fa-exchange" aria-hidden="true" /> Switch harness
          </button>
          {onToggleRunning && <button type="button" onClick={() => { closeMenu(); onToggleRunning(); }}>
            <i className={`fa ${running ? "fa-power-off" : "fa-play"}`} aria-hidden="true" /> {running ? "Stop" : "Start"}
          </button>}
        </section>
        {options.map((option) => (
          <section className="config-option" key={option.id}>
            <header>
              <strong>{option.name}</strong>
              {option.description && <small>{option.description}</small>}
            </header>
            {option.type === "boolean" ? (
              <div className="config-choices" role="group">
                {BOOLEAN_CHOICES.map((choice) => (
                  <button
                    key={String(choice.value)}
                    className={
                      choice.value === Boolean(option.currentValue)
                        ? "selected"
                        : ""
                    }
                    aria-pressed={choice.value === Boolean(option.currentValue)}
                    disabled={!!saving}
                    onClick={() => void change(option, choice.value)}
                  >
                    {choice.name}
                    {choice.value === Boolean(option.currentValue) && (
                      <i className="fa fa-check" />
                    )}
                  </button>
                ))}
              </div>
            ) : (
              <ConfigChoices choices={orderedChoices(option.options ?? [])} current={option.currentValue}
                disabled={!!saving} onChange={value=>void change(option,value)} />
            )}
          </section>
        ))}
        {showAutoApprove && (
          <section className="config-option" key="auto-approve">
            <header>
              <strong>YOLO mode</strong>
              <small>Approves every permission request automatically.</small>
            </header>
            <div className="config-choices" role="group" aria-label="YOLO mode">
              {BOOLEAN_CHOICES.map((choice) => (
                <button
                  key={String(choice.value)}
                  className={[
                    choice.value === Boolean(snapshot?.autoApprove)
                      ? "selected"
                      : "",
                    // Only the armed side gets the warning colour.
                    choice.value ? "risky" : "",
                  ]
                    .filter(Boolean)
                    .join(" ")}
                  aria-pressed={choice.value === Boolean(snapshot?.autoApprove)}
                  disabled={!!saving}
                  onClick={() => void changeAuto(choice.value)}
                >
                  {choice.name}
                  {choice.value === Boolean(snapshot?.autoApprove) && (
                    <i className="fa fa-check" />
                  )}
                </button>
              ))}
            </div>
          </section>
        )}
      </div>
    </details>
    </>
  );
}

export function ConfigChoices({choices,current,disabled,onChange}:{
  choices:Array<{value:string;name:string;description?:string;disabled?:boolean}>;
  current:string|boolean;disabled:boolean;onChange:(value:string)=>void;
}) {
  return (
    <div className="config-choices">
      {choices.map((choice) => (
        <button
          key={choice.value}
          className={
            choice.value === current ? "selected" : ""
          }
          type="button"
          aria-pressed={choice.value===current}
          disabled={disabled || choice.disabled}
          title={choice.description}
          onClick={() => onChange(choice.value)}
        >
          {choice.name}
          {choice.value === current && (
            <i className="fa fa-check" />
          )}
        </button>
      ))}
    </div>
  );
}