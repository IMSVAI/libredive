# libredive

Give your AI agent a task by voice on Windows. It can see your screen and use your mouse and keyboard to carry out your request.

## Install

On Windows 10 or 11 (x64), open PowerShell and run:

```powershell
irm https://libredive.imsv.co.kr/install.ps1 | iex
```

The [install script](site/public/install.ps1) downloads the latest stable installer and checks its SHA-256 hash against the release’s `SHA256SUMS` before opening it. You can also [download the x64 installer](https://github.com/IMSVAI/libredive/releases/latest/download/libredive-setup-x64.exe) directly. The installer is unsigned, so Windows SmartScreen may show a warning.

## Try voice mode

1. Open libredive, set up a coding harness, and sign in if prompted. Choose **Claude Code**, **Codex**, **OpenCode**, or **Antigravity**.
2. In **Settings → Speech**, choose **Local Whisper** and download a model, or select **GPT Live Transcribe**, enter your OpenAI API key and save.
3. Open a chat, select the microphone, and say “Open Notepad and type a short packing list.” When you pause, libredive sends the transcript to that chat. Select **Exit voice mode** to stop listening.

You can also type a request in chat without downloading a speech model.

## How it works

- **Speech recognition.** [whisper.cpp](https://github.com/ggml-org/whisper.cpp) transcribes microphone audio on your PC. Models download on demand. libredive uses Vulkan GPU acceleration when available and falls back to the CPU. If you choose [GPT Live Transcribe](https://developers.openai.com/api/docs/guides/realtime-transcription/), libredive sends speech to OpenAI for transcription. API charges may apply. Windows DPAPI protects the saved key for your user account.
- **Agent sessions.** A coding harness runs the agent that works on your request. libredive starts [paddock](https://github.com/jmbyun/paddock), a local daemon and CLI that manages agents through the Agent Client Protocol (ACP). libredive talks to the daemon over a Windows named pipe to start or resume sessions and stream replies into the chat.
- **Desktop control.** libredive starts UltraVNC in your Windows session. Its VNC listener uses a temporary port on `127.0.0.1` and a fresh password. The app’s `libredive.exe mcp` process connects to that server and exposes desktop actions to the agent through the Model Context Protocol (MCP). For example, the agent can call `screenshot` to locate a text field, `click` to focus it, and `type_text` to enter text.

**Privacy:** The agent acts on your current desktop. Depending on your harness and provider, transcripts and screenshots may be sent to a remote model. Close sensitive windows before giving the agent a task.

The design notes (in Korean) are in [docs/DESIGN.md](docs/DESIGN.md).

### macOS permissions

On a Mac, Libredive (bundle ID `kr.co.imsvai.libredive`) needs **Screen & System Audio Recording** and **Accessibility** in System Settings → Privacy & Security; Accessibility also covers Input Monitoring, and the microphone is asked for on first use. Settings → General in the app walks through it. Test builds before the bundle ID was settled used `com.imsvai.libredive`, and ad hoc builds change identity on every build, so a list can show Libredive twice or an entry that is on but has no effect. Select the stale entry and click −, then add Libredive again. In Terminal, `tccutil reset All com.imsvai.libredive` removes every grant of the old ID at once (it does not touch `kr.co.imsvai.libredive`).

## Build from source

Use PowerShell on x64 Windows with Git, Go 1.27.5 or later, Node.js 22.12+ with npm, `curl.exe`, and `tar.exe` on your PATH. Install Visual Studio Build Tools with the x64 C++ toolchain, Windows SDK, CMake, and Ninja. The [Vulkan build script](third_party/whisper/vulkan.ps1) expects Build Tools at `C:\Program Files (x86)\Microsoft Visual Studio\18\BuildTools`.

The build requires the exact paddock revision pinned in [build.ps1](build.ps1). Git must be able to fetch it from the URL in [.gitmodules](.gitmodules). If your checkout points to GitLab over SSH, you need SSH access to that repository.

```powershell
git clone https://github.com/IMSVAI/libredive.git
cd libredive
.\build.ps1
```

The script initializes the paddock submodule, builds the web UI and Go binaries, downloads UltraVNC and the whisper.cpp CPU runtime, and builds the Vulkan runtime. It caches the whisper.cpp source and Vulkan SDK in `..\tools\whisper-b5907`. The installer and checksums are written to `build\libredive-setup-x64.exe` and `build\SHA256SUMS`.

## License

libredive is licensed under the [GNU GPL v3](LICENSE). The installer bundles:

- [UltraVNC 1.8.3.2](third_party/ultravnc/README.md) — GPL-3.0-or-later. Each [release](https://github.com/IMSVAI/libredive/releases) includes the corresponding source archive.
- [whisper.cpp](third_party/whisper/LICENSE.txt) — MIT.
- [paddock](https://github.com/jmbyun/paddock) — MIT.
