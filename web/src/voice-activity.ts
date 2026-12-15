import type {Update} from "./api";

// ACP updates can carry just a status or just the missing command/path.
// Keep each call until its own terminal update or the turn ends.
export class VoiceActivity {
  private calls = new Map<string,Update>();
  update(event:Update) {
    if (event.type==="state" && event.instance && event.instance.state!=="running") this.calls.clear();
    if (event.type!=="tool" || !event.id) return;
    if (event.status==="completed" || event.status==="failed") {
      this.calls.delete(event.id);
      return;
    }
    const prior=this.calls.get(event.id);
    const kind=event.kind || prior?.kind;
    if (kind!=="execute" && kind!=="edit") {this.calls.delete(event.id);return}
    this.calls.set(event.id,{...prior,...event,kind,
        command:event.command||prior?.command, paths:event.paths?.length?event.paths:prior?.paths});
  }
  snapshot() {
    return [...this.calls.values()].map(call=>({
      kind:call.kind,
      text:(call.kind==="execute"?call.command:call.paths?.join("\n"))?.trim() || ""
    })).filter(call=>call.text);
  }
}