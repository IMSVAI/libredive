# Desktop UI API

## Source and build

The UI is a trimmed copy of imrs commit `1bc823e61074af910f49cd1ed2e6e3d0b0c369fa`, from `apps/imrs-base/web` and `apps/imrs-win/app`. The operator confirmed ownership and permission to reuse this source in libredive. Original React components retain the channel list, conversation markup, Markdown, tool and permission cards, composer, configuration menu, switch dialog, settings tabs, theme styles and usage cards. The Windows host retains the Win32 message loop, WebView2 controller, single-instance mutex, DPI placement, waiting screen, browser shim, recovery and icons. The host uses the in-process server address in place of Base discovery and waits for the Edge fallback to exit.

Run `npm ci` then `npm run build` under `web/` before building Go. Vite writes `web/dist` for embedding. The desktop app uses no Vite development server.

## Transport mapping

The page uses the local adapter agreed with the Paddock backend. The original Immerse calls below are replaced at the transport boundary.

| Original /v1 resource | Desktop equivalent |
| --- | --- |
| channels, crews, crews/{crew}/agents | sessions catalog and instances create/load |
| events, agent events, last-session, state | instance NDJSON replay and state snapshots |
| crew messages, agent turns/cancel, exec | turns including files, turns/cancel and permission |
| agent config, auto-approve, PATCH image, reset, start, stop | corresponding instance actions and switch |
| drafts | local draft state |
| settings/appearance | GET and PUT /api/settings/appearance |
| health, usage | GET /api/health and GET /api/usage?refresh=1 via DesktopSettings |

Settings retains General (daemon and live updates), Preferences (appearance), AI Harness (agent installation and sign-in), Speech (recognition provider and local models) and Usage (provider limits). The supported list does not assert installation or sign-in status. Base account, Hub, installer updates, remote approvals, Forums, queue preferences, secret storage, managed login, model accounts, connectors, channel administration, mailbox and API history are omitted.

## HTTP contract

The window opens the embedded static shell at `http://127.0.0.1:<port>/#<random-token>`. The page removes the fragment, stores the key in session storage for reloads and sends `Authorization: Bearer <token>` on every API call. Host and any supplied Origin must match the listener. No CORS. Static files contain no session data.

The Go contract lives in `internal/app/backend.go`. Use `app.Run(args)` for the in-memory demo or `app.RunWithBackend(args, backend)` for the Paddock adapter. The adapter owns instance names, persistent channel metadata, MCP setup, history reconstruction and permission correlation. JSON field names follow the Go tags. Errors use HTTP 400 with displayable text, 401 for missing or invalid authorization, 403 for origin or host mismatch. POST bodies are limited to 16 MiB.

| Method and path | Request | Response |
| --- | --- | --- |
| GET /api/settings/appearance | none | Saved theme or an empty string in the theme field |
| PUT /api/settings/appearance | theme, optional ifUnset for browser migration | Saved theme in the theme field |
| GET /api/sessions | optional opaque cursor query | Catalog with channels, sessions (20 per page), next, images and defaultCwd |
| POST /api/instances | channel, name (channel only), image, cwd | Instance |
| POST /api/instances/load | sessionId, image, cwd | Instance, reused if active |
| GET /api/instances/{name}/events | since (exclusive sequence, initially 0) | following NDJSON |
| POST /api/instances/{name}/turns | text, interrupt, attachments array of name, mimeType, base64 data | Instance |
| POST /api/instances/{name}/turns/cancel | {} | Instance |
| POST /api/instances/{name}/config | configId, value | Instance with updated ACP configOptions |
| POST /api/instances/{name}/auto-approve | enabled | Instance |
| POST /api/instances/{name}/permission | requestId, optionId | Instance |
| POST /api/instances/{name}/start | {} | reconnected Instance |
| POST /api/instances/{name}/stop | {} | stopped Instance |
| POST /api/instances/{name}/reset | {} | fresh Instance |
| POST /api/instances/{name}/switch | image | fresh Instance |

The desktop server persists the validated theme in `%LOCALAPPDATA%/libredive/appearance.theme` using the Immerse appearance handler. The per-run token and listener port remain ephemeral.

Instance state is the display state (idle, running, stopped). Supply a display title, bot name, image, cwd, sessionId, channel flag, preview and RFC3339 updatedAt. Use ACP select options with id, name, description, currentValue and options containing name/value pairs or groups. Boolean values render as toggles.

Each event is one flushed JSON line with an increasing positive sequence. Reconnect after the last applied sequence. Reset and switch start again at zero. Disconnect cancels the subscription only.

- user and assistant carry text. Stable id replaces a previous item. delta appends text to an assistant id.
- tool upserts by id with kind, title, status (pending, completed, failed), details and optional image data URL.
- permission carries title, requestId and options with optionId and name. Forward the selected option through the matching Paddock exec response.
- state carries a full instance snapshot and optional turn failure text. error carries displayable text.

The mock simulates tools and replies without executing commands or persisting attachments. Real Paddock integration belongs to the adapter.


## Speech recognition

The desktop backend registers these routes through `RegisterDictationRoutes(*http.ServeMux)`.
All HTTP requests use the existing per-run bearer token.

- GET /api/settings/whisper/provider returns `{provider,configured}`. The provider is `local` or `openai-realtime`. The boolean `configured` indicates whether a protected key is saved.
- POST /api/settings/whisper/provider accepts `{provider,apiKey?,clearKey?}` and returns the same fields as GET. Select `openai-realtime` to save or reuse a key. Sending `clearKey:true` removes it and selects local. Changes during recording return 409. Legacy provider settings reset to local.
- GPT Live Transcribe uses local voice activity detection. The backend resamples each speech segment to 24 kHz mono PCM16 and streams it to OpenAI over a [Realtime transcription session](https://developers.openai.com/api/docs/guides/realtime-transcription/). Only the completed transcript matching the committed item is eligible for automatic sending.
- GET /api/settings/whisper/models returns `{active:string,recommended:string,reason?:string,models:[{id:string,label:string,sizeBytes:number,ramBytes:number,installed:boolean,downloading?:boolean,downloadedBytes?:number,error?:string}]}`. Empty active means no model selected. The backend supplies the hardware recommendation.
- POST /api/settings/whisper/models/{id}/download starts an asynchronous download. Poll the list while downloading.
- POST /api/settings/whisper/models/{id}/select activates an installed model.
- DELETE /api/settings/whisper/models/{id} removes the model and clears active if selected. Mutations take empty bodies and return 2xx on success. Refresh the list after each mutation.
- GET /api/dictation returns `{available:boolean,preparing:boolean}` when queried by the composer.
- WS /api/dictation/ws accepts the same loopback Origin and Host as the page. The browser offers protocols `dictation` and `bearer.<token>`. The app validates and strips the credential before the backend accepts `dictation`. Never include the credential in a URL.
- Client sends binary signed PCM16 little-endian, 16 kHz mono, and JSON control frames with type `flush` (request final) or `stop` (release). Server JSON types follow imrs. Send `ready`, then `speech.start` before each utterance, optional `partial` frames and a `final` frame with text. Send `error` with message on failure. Each final includes numeric `utteranceId` and `reason`. A natural `pause` sends only the finalized utterance once through the current turn endpoint with `stt:true` and keeps listening. The backend annotates the agent prompt with [STT]. Explicit exit requests a `flush` and appends remaining speech to the draft without sending. Keyboard messages omit stt.
