import type {ConfigOption} from "./AgentConfigMenu";
import type {ChatMessage} from "./AgentMessage";
export type Instance = {
  name:string;title:string;channel:boolean;image:string;sessionId:string;cwd:string;
  bot:string;state:string;preview:string;updatedAt:string;configOptions?:ConfigOption[];autoApprove:boolean;
};
export type Catalog = {channels:Instance[];sessions:Instance[];images:string[];defaultCwd:string;next?:string};
export type Update = {sequence:number;id?:string;type:string;instance?:Instance;title?:string;text?:string;
  kind?:string;status?:ChatMessage["toolStatus"];details?:string;image?:string;requestId?:string|number;options?:ChatMessage["options"]};
const token = location.hash.slice(1) || sessionStorage.token;
sessionStorage.token = token;
history.replaceState(null,"","/");
export async function request(path:string, body?:unknown,signal?:AbortSignal,method=body?"POST":"GET"){
  const response=await fetch("/api"+path,{signal,method,
    headers:{Authorization:"Bearer "+token,"Content-Type":"application/json"},
    body:body?JSON.stringify(body):undefined});
  if(!response.ok)throw Error(await response.text());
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

