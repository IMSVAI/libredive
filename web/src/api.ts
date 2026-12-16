import type {ConfigOption} from "./AgentConfigMenu";
import type {ChatMessage} from "./AgentMessage";
export type Instance = {
  name:string;title:string;channel:boolean;image:string;sessionId:string;cwd:string;
  bot:string;state:string;preview:string;updatedAt:string;configOptions?:ConfigOption[];autoApprove:boolean;
};
export type Catalog = {channels:Instance[];sessions:Instance[];images:string[];defaultCwd:string;next?:string};
export type Update = {replay?:boolean;sequence:number;id?:string;type:string;instance?:Instance;title?:string;text?:string;
  kind?:string;command?:string;paths?:string[];status?:ChatMessage["toolStatus"];details?:string;image?:string;requestId?:string|number;options?:ChatMessage["options"]};
const token = location.hash.slice(1) || sessionStorage.token;
sessionStorage.token = token;
history.replaceState(null,"","/");
export async function request(path:string, body?:unknown,signal?:AbortSignal,method=body?"POST":"GET"){
  const response=await fetch("/api"+path,{signal,method,
    headers:{Authorization:"Bearer "+token,"Content-Type":"application/json"},
    body:body?JSON.stringify(body):undefined});
  if (!response.ok) {
    const text = await response.text();
    let message = text;
    try {
      message = JSON.parse(text).message || text;
    } catch {
      // The desktop API also returns plain-text errors.
    }
    throw Object.assign(Error(message || response.statusText),{status:response.status});
  }
  return response;
}
export async function api<T>(path:string,body?:unknown,method?:string):Promise<T>{
  return (await request(path,body,undefined,method)).json();
}
export const agentPath=(name:string)=>"/instances/"+encodeURIComponent(name);
export function imageLabel(image: string) {
  if (image === "kilo") return "Kilo Code";
  if (image === "copilot") return "GitHub Copilot";
  if (image === "grok") return "Grok Build";
  return image === "opencode"
    ? "OpenCode"
    : image
      ? image[0].toUpperCase() + image.slice(1)
      : "";
}

export function errorText(error: unknown, fallback: string) {
  return error instanceof Error ? error.message : fallback;
}

const timeFormat = new Intl.DateTimeFormat(undefined, {
  month: "short",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
});
export function when(iso?: string) {
  if (!iso) return "";
  const at = new Date(iso);
  return Number.isNaN(at.getTime()) ? "" : timeFormat.format(at);
}


export type AgentLoginImage = "opencode" | "codex" | "claude" | "antigravity";
/** A sign-in in progress. The link and code live only in the daemon's memory and on screen. */
export type AgentLogin = {
  state: "pending" | "done" | "failed";
  url?: string;
  code?: string;
  pastes: boolean;
  /** What is pasted is the address the browser ended on after sign-in. */
  pasteAddress?: boolean;
  error?: string;
};
export type AgentAccount = {
  ready: boolean;
  managedReady?: boolean;
  version?: string;
  canLogin?: boolean;
  installed: boolean;
  loggedIn: boolean;
  detail?: string;
  login?: AgentLogin;
  /** Install is offered: the agent, or what its bots need to start, is missing. */
  canInstall?: boolean;
  managedVersion?: string;
  updateVersion?: string;
  /** The CLI is there, but its bots cannot start without Node.js and the adapter. */
  needsRuntime?: boolean;
  install?: AgentInstall;
  /** About what Install downloads. */
  downloadMB?: number;
  /** An agent with nothing to sign in to: it is ready once installed. */
  noSignIn?: boolean;
};
/** An install from the page, as the daemon reports it. */
export type AgentInstall = {
  state: "queued" | "running" | "done" | "failed";
  step?: "node" | "package" | "download" | "unpack" | "check";
  percent?: number;
  error?: string;
};
export const AGENT_LOGINS: AgentLoginImage[] = ["opencode", "codex", "claude", "antigravity"];
export const agentLoginLabel: Record<AgentLoginImage, string> = {
  codex: "Codex",
  claude: "Claude Code",
  antigravity: "Antigravity",
  opencode: "OpenCode",
};
/** What a pasted sign-in asks for: a code the page showed, or the address the browser ended on. */
export function pasteText(login: AgentLogin, label: string) {
  return login.pasteAddress
    ? {
        after: `, sign in, then copy the whole address the browser ends on (it starts with http://127.0.0.1 and may not load) and paste it here. libredive opens it on this computer to finish.`,
        placeholder: "http://127.0.0.1:…",
        name: `Address after ${label} sign-in`,
      }
    : { after: ", sign in, and paste the code it shows here.", placeholder: "Authentication code", name: "Authentication code" };
}