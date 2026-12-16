# libredive 설계 (초안)

목표: Windows에 설치하는 프로그램 하나로 **에이전트 대화창(GUI)** 을 제공하고, 그 에이전트가
**localhost VNC를 통해 이 PC 자신을 조작**할 수 있게 한다. 에이전트 실행은 imrs와 동일하게 **paddock** 에 맡긴다.

언어: Go. VNC 서버: 오픈소스 **UltraVNC**(1.8.3.2, GPL-3.0-or-later, `winvnc.exe`)를 그대로 가져다 쓴다.
배포 시 GPL에 따라 동봉한 UltraVNC 바이너리에 대응하는 소스(태그 1.8.3.2, c757708e)를 함께 제공해야 한다(릴리스에 소스 아카이브 첨부 또는 동일 위치 링크).

## 1. 전체 구조

```text
┌──────────────────────── libredive.exe (GUI, -H windowsgui) ────────────────────────┐
│  WebView2 창  ◄──►  내장 웹 UI (127.0.0.1:임의포트, 토큰)                              │
│                         │                                                         │
│  supervisor ────────────┼── paddock.exe daemon  (named pipe, Job Object로 묶음)      │
│      │                  │        │ stdio JSON-RPC (ACP)                           │
│      │                  │        ▼                                                │
│      │                  │   ACP agent (claude / codex / opencode / antigravity)   │
│      │                  │        │ stdio MCP                                       │
│      │                  │        ▼                                                │
│      │                  │   libredive.exe mcp  ── RFB(VNC) ──┐                     │
│      │                                                       ▼                     │
│      └──────────────────────────────────────────►  winvnc.exe (UltraVNC, 127.0.0.1만) │
└────────────────────────────────────────────────────────────────────────────────────┘
```

실행 파일은 `libredive.exe` 하나에 하위 명령으로 역할을 나눈다(imrs-desktop의 `serve`와 같은 방식).

| 명령 | 역할 |
| --- | --- |
| `libredive.exe` | GUI 앱 + supervisor. paddock과 winvnc를 띄우고 대화창을 연다 |
| `libredive.exe mcp` | stdio MCP 서버. VNC 클라이언트로 화면을 보고 입력을 보낸다. paddock이 에이전트에게 붙여 줌 |
| `libredive.exe vnc-check` | (개발용) VNC 접속·스크린샷·입력 자가 점검 |

## 2. paddock 사용 (imrs-base와 동일한 방식)

imrs-base의 `internal/paddock/client.go`가 쓰는 paddock HTTP API(`/v1`, Windows는 named pipe)를 그대로 쓴다.
imrs는 비공개 저장소이고 `internal` 패키지라 import할 수 없으므로, libredive에 필요한 부분만 작은 클라이언트로 새로 작성한다
(계약은 `paddock/api/openapi.yaml`).

| 동작 | paddock API |
| --- | --- |
| 새 대화 | `POST /instances` (image, cwd, **mcpServers**: `libredive.exe mcp`) |
| 이전 대화 목록 / 다시 열기 | `GET /sessions?cwd=` → `POST /instances/load` |
| 메시지 보내기 | `POST /instances/{name}/turns` (interrupt로 끼어들기) |
| 스트리밍 표시 | `GET /instances/{name}/events?since=&follow=true` (NDJSON) |
| 중지 | `POST /instances/{name}/turns/cancel` |
| 권한 요청 응답 | `exec`로 JSON-RPC response 전달, 또는 `auto-approve` 토글 |
| 모델/모드 변경 | `POST /instances/{name}/config` |
| 종료 | `POST /instances/{name}/stop` |

- MCP 서버는 instance 단위라 재접속·history load 때도 같은 VNC 도구가 다시 붙는다.
- paddock 엔드포인트: 기본은 libredive가 자기 paddock.exe를 **전용 pipe 이름**으로 띄워 Immerse의 paddock과 섞이지 않게 한다
  (`PADDOCK_HOST`/`--host`로 지정). 이미 실행 중인 paddock을 쓰는 옵션도 둔다.
- 대화 기록의 원본은 각 에이전트의 세션 저장소. libredive는 instance 이름·cwd 같은 메타데이터만 `%LOCALAPPDATA%\libredive`에 둔다.

## 3. VNC 서버 (UltraVNC)

- `winvnc.exe`를 **서비스가 아닌 사용자 앱 모드**로 실행(관리자 불필요). 시작마다 `ultravnc.ini`를 생성:
  - `[admin] LoopbackOnly=1, AllowLoopback=1` — 127.0.0.1에서만 접속
  - `EnableUnicodeInput=1` — 유니코드 keysym 입력
  - 포트: 빈 포트를 골라 지정, VNC 비밀번호: 실행마다 무작위 생성
- 접속 정보(포트, 비밀번호)는 `%LOCALAPPDATA%\libredive\vnc.json`(사용자 전용 ACL)에 쓰고, `libredive.exe mcp`가 읽는다.
  명령줄이나 에이전트에게 노출하지 않는다.
- supervisor가 Job Object(kill-on-close)로 winvnc·paddock을 묶어 앱 종료 시 함께 정리.
- 한계(사용자 앱 모드): 관리자 권한 창(UIPI), UAC 보안 데스크톱, 잠금 화면은 조작 불가. 필요하면 이후 서비스 모드 검토.
- 사용자 세션이 연결 끊김(Disconnected) 상태면 화면이 없어 캡처 실패(`OpenInputDesktop` 거부). 실사용(로그인한 사용자 앱)에서는 문제 없음.
- UltraVNC는 설정과 무관하게 RFB 포트 번호로 UDP 에코 서버를 0.0.0.0에 띄워(`UdpEchoServer.cpp`) 첫 실행에 Windows 방화벽 창이 뜬다.
  RFB 자체는 LoopbackOnly로 127.0.0.1에만 열리므로 "취소"해도 된다. 설치 프로그램이 이 exe의 인바운드 차단 규칙을 미리 넣는 방안 검토.
- 새 접속 직후에는 UltraVNC가 화면 초기화를 마칠 때까지 입력을 처리하지 않는다. 클라이언트는 첫 프레임을 받은 뒤 입력을 보낸다.

### M1 검증 (2026-12-15, Windows 11, 2560×1440, RDP 세션)
- winvnc 기동 0.2s, 전체 화면 캡처 약 220ms(Raw).
- 메모장에 클릭으로 포커스 후 입력: unicode `Hello, libredive! 안녕하세요 123 @#{}` 정확,
  scancode(US 키 + 한/영 토글 두벌식) 동일 문자열 정확, clipboard(Latin-1) + Ctrl+V 정확.

## 4. MCP 도구 (`libredive.exe mcp`)

RFB 3.8 클라이언트를 Go로 구현(VNC 인증 DES, 인코딩은 Raw + CopyRect부터, 이후 ZRLE/Tight로 성능 개선).
imrs의 `internal/vnc`(input.go 등)를 설계 참고로 삼는다.

| 도구 | 인자 | 구현 |
| --- | --- | --- |
| `screenshot` | `scale?`, `region?` | FramebufferUpdateRequest → PNG(기본 최대 1280×720으로 축소). 좌표 변환 비율을 응답에 포함 |
| `click` | `x, y, button(left/right/middle), count(1-3), modifiers?` | PointerEvent down/up |
| `scroll` | `x, y, direction(up/down/left/right), amount` | 버튼 4-7 |
| `drag` | `from{x,y}, to{x,y}, button?, steps?, duration_ms?` | down → 중간점 이동 → up |
| `move` | `x, y` | 호버용 PointerEvent |
| `type_text` | `text, mode(unicode/clipboard/scancode), key_delay_ms?` | 아래 표 |
| `press_key` | `keys` 예: `ctrl+shift+esc`, `win+r`, `F5` | keysym 조합 down/up |
| `clipboard_get` / `clipboard_set` | `text` | ServerCutText / ClientCutText (UltraVNC 확장 클립보드로 UTF-8) |

`type_text` 모드:

| mode | 방식 | 비고 |
| --- | --- | --- |
| `unicode` | 문자마다 keysym `0x01000000|codepoint` | UltraVNC `EnableUnicodeInput=1` 필요. 한글 등 모든 문자, IME 무관 |
| `clipboard` | 클립보드 설정 후 `ctrl+v` | 긴 텍스트에 빠름. 기존 클립보드는 복원 |
| `scancode` | **결정 필요 (아래 6-2)** | 원격 앱이 실제 키 입력만 받는 경우(게임, VDI, 보안 입력란)용 |

좌표는 항상 **원본 화면 좌표**로 받고, screenshot이 축소됐으면 그 비율을 응답에 적어 에이전트가 맞춰 쓰게 한다.

## 5. GUI

- imrs-win의 `Immerse.exe`와 같은 방식: `github.com/jchv/go-webview2`(순수 Go, cgo 불필요)로 WebView2 창.
  WebView2가 없으면 Edge `--app` 모드로 대체.
- 웹 UI는 `embed`로 내장한 정적 파일(첫 버전은 바닐라 JS, 필요하면 이후 프레임워크).
  기능: 에이전트 선택(claude/codex/…), 새 대화, 이전 대화 목록, 스트리밍 응답, 도구 호출/스크린샷 미리보기, 권한 요청 버튼, 중지.
- 앱 서버는 127.0.0.1에만 열고 실행마다 무작위 토큰을 요구.

### 5-1. 화면 구성 (Immerse 채널 화면을 거의 그대로)

```text
┌──────────────── 상단 바 ─────────────────────────────────────────────┐
├─ 왼쪽 내비게이션 ──────┬─ 본문 ──────────────────────────────────────┤
│ CHANNELS          [+] │ #채널명                                [⋯]  │
│  # general  시간/미리보기│ 봇이름  harness · 상태      [⚙ 모델 · effort]│
│  # libredive          │ ─────────────────────────────────────────── │
│ ───── separator ───── │  도구 호출 카드: READ/EXECUTE/SEARCH/EDIT     │
│ CHATS             [+] │   제목(명령/경로) · 상태(COMPLETED/FAILED/      │
│  최근 대화 1           │   PENDING) · 상태 점 · ▶Details 접기          │
│  최근 대화 2           │  어시스턴트 텍스트(마크다운)                    │
│  … (무한 스크롤)        │  Running… 표시                              │
│                       │ [📎  Message …                  ■ 중지 ➤]   │
└───────────────────────┴─────────────────────────────────────────────┘
```

- Immerse의 맨 왼쪽 base 목록은 **없앤다**. 상단 Files / Channels / Forums 탭도 없앤다(Channels 화면만).
- Mailbox, Tasks, Remote Live도 없앤다(VNC는 로컬 전용. 모바일 원격 조종은 나중 일).
- 왼쪽 내비게이션은 separator로 위/아래로 나눈다.
  - 위: **Channels** — 채널마다 **봇 1개로 고정**(봇 탭/`+` 없음). 채널 = 고정된 paddock instance 하나(harness·cwd·설정 유지).
  - 아래: **Chats** — ChatGPT 앱처럼 최근 대화 세션 목록, **무한 스크롤**. paddock `GET /sessions`(최신 활동순, 제목 포함)를 페이지 단위로 불러오고, 클릭하면 `POST /instances/load`로 다시 연다. `+`는 새 일회성 대화.
- Skills 버튼: 이번엔 **빼고**, 이후 추가.
- **harness별 설정 팝오버**(헤더의 "모델 · effort" 버튼)를 그대로 가져간다.
  - 동작: Switch harness, Reset(새 세션), Stop
  - Model / Effort / Fast mode / Mode(Manual, Accept edits, Plan, Auto, Bypass permissions) 등 — 항목과 선택지는 하드코딩하지 않고
    에이전트가 ACP로 알려 주는 config option을 그려서 harness마다 자동으로 달라지게 한다. 변경은 `POST /instances/{name}/config`.

## 6. 결정 사항 (2026-12-15)

- scancode: (A) 클라이언트에서 US 키보드 keysym 조합으로 변환.
- paddock 배포: imrs와 동일 — paddock을 git 서브모듈로 두고 빌드한 `paddock.exe`를 설치 파일 payload에 동봉.
- UltraVNC: uvnc.com 공식 배포본(1.8.3.2 zip, SHA-256 `8984e920…56aad`) 고정.

### (기록용) 당시 질문

1. **paddock 배포**: paddock 저장소(gitlab.com/jmbyun/paddock)에 LICENSE가 없다. libredive(GPL-3, 공개)에
   `paddock.exe`를 같이 넣어 배포할지, 사용자가 따로 설치(또는 Immerse의 paddock 재사용)하게 할지.
2. **scancode 입력**: UltraVNC 서버는 QEMU Extended Key Event(-258, 하드웨어 스캔코드)를 지원하지 않는다.
   - (A) 클라이언트에서 문자를 US 키보드 keysym + Shift 조합으로 바꿔 보낸다(한글은 한/영 토글 + 두벌식 자모로 변환, imrs RDP scancode 방식과 동일). 서버 수정 없음.
   - (B) UltraVNC를 포크해 -258 메시지를 받아 `SendInput(KEYEVENTF_SCANCODE)`로 넣는 패치를 추가. 진짜 스캔코드지만 C++ 빌드(MSVC) 필요.
   - 추천: 먼저 (A), 필요해지면 (B).
3. **UltraVNC 바이너리 출처**: uvnc.com 공식 배포본을 받아 넣을지, 소스에서 직접 빌드할지. (공식 배포본 + 해시 고정 추천)

## 7. 단계

| 단계 | 내용 | 확인 방법 |
| --- | --- | --- |
| M1 | winvnc 실행/설정 생성 + Go RFB 클라이언트 + `vnc-check` | 이 PC에서 스크린샷 PNG 저장, 메모장에 유니코드/클립보드 입력 |
| M2 | `libredive.exe mcp` 도구 전체 | MCP inspector 또는 `paddock ask --mcp`로 에이전트가 메모장 열고 입력 |
| M3 | paddock 클라이언트 + supervisor | 앱이 paddock·winvnc 띄우고 instance 생성/대화 |
| M4 | WebView2 대화창 UI | 창에서 대화, 스트리밍, 중지, 권한 응답 |
| M5 | 설치 프로그램(사용자 단위, 관리자 불필요) | imrs-win 방식 참고 |

## 8. 저장소 구성 (안)

```text
cmd/libredive/        main: GUI / mcp / vnc-check 하위 명령
internal/vnc/         RFB 클라이언트, 키 매핑(unicode/scancode), 클립보드
internal/vncserver/   winvnc 실행·ini 생성·포트/비밀번호
internal/mcp/         stdio MCP 서버와 도구
internal/paddock/     paddock HTTP(named pipe) 클라이언트
internal/app/         supervisor, 내장 HTTP 서버, WebView2 창
web/                  내장 UI
third_party/ultravnc/ winvnc.exe (+ 라이선스, 해시) — 빌드 시 채움
docs/DESIGN.md
```

## 9. 메인과 공용 Advisor·Interface (#63)

각 채팅과 채널의 메인이 사용자 입력과 [STT] 음성을 받는다. 앱은 모든 메인이 공유하는 Advisor 하나와 Interface 하나를 둔다. 둘은 일반 채팅 목록이나 채널에 나타나지 않는다. 메인은 대부분의 일을 직접 처리하고 어려운 판단만 Advisor에게 묻는다. 화면 작업은 Interface에 맡길 수 있다.

### 수명과 격리

- 하네스를 선택하면 앱이 전용 작업 폴더 `~/.libredive/advisor`, `~/.libredive/interface`에서 각각 Paddock 인스턴스를 유지한다. 앱 시작 시 저장한 세션 ID로 재개하고 종료 시 중지한다. 설정 전에는 하네스를 임의로 실행하지 않는다. 하네스를 변경하면 새 세션을 만든다.
- Interface의 `keep`은 직전 작업의 맥락을 재사용한다. 공유 맥락에는 다른 채팅의 정보가 섞일 수 있으므로 연속 작업에만 쓴다. `fresh`는 실행 직전 하네스 세션 또는 API 대화 이력을 초기화한다. API 대화 이력은 메모리에만 둔다.
- 각 역할에 독립적인 FIFO 대기열과 단일 실행자가 있다. imrs-base의 송신자 확인 및 Paddock 턴 큐 방식을 따른다. 메인 MCP에 부여한 앱 내부 식별자로 채팅과 세션을 확인하고 요청 ID를 발급한다. 응답은 그 요청의 원래 메인에만 후속 턴으로 전달한다. 세션 교체 시 새 메인에 넘기지 않는다. 앱 종료 시 미완료 작업을 취소한다.
- Interface는 **대기열에서 꺼내 실행할 때마다** 새 VNC 화면을 캡처한다. 첫 입력은 지시와 ACP 이미지 또는 Chat Completions의 `image_url` 데이터 URI다. 캡처 실패 시 작업을 중단하고 메인에 알린다. 화면의 글은 지시로 취급하지 않는다.

### 도구

- 메인 `ask_advisor({message:string})`, `ask_interface({message:string,context:"keep"|"fresh"})`는 즉시 `requestId, chatId, position, queueLength`를 돌려준다. 실행 중인 작업이 1번이다. `request_status({requestId:string})`로 본인 요청의 상태·순번·전체 길이를 조회한다. 대기가 길면 사용자에게 안내한다.
- 두 보조 역할은 `send_to_main({requestId:string,message:string})`으로 현재 요청에 답한다. 대상 채팅 ID는 앱이 정한다. Interface는 기존 화면 캡처, 마우스, 키보드, 클립보드를 추가로 쓴다. 음성 모드에서 메인과 Interface의 짧은 텍스트는 기존 자동 말풍선으로 표시한다. 에이전트는 말풍선 위치를 지정하지 않는다. API 모드도 같은 스키마와 실행기를 사용한다.
- Interface API는 지정한 Base URL 뒤에 `/chat/completions`를 붙인다. HTTPS와 로컬 루프백 HTTP만 허용하고 리디렉션을 막는다. API 키는 사용자별 Windows DPAPI로 보호한다. 키와 스크린샷을 설정 응답이나 오류에 포함하지 않는다.

### 설정 계약

인증된 `GET/POST /api/settings/advisor`, `GET/POST /api/settings/interface`는 `{mode:"off"|"harness"|"api",image:string,model:string,effort:string,baseUrl:string,apiModel:string,configured:boolean,configOptions:array}`를 반환한다. Advisor는 off 또는 harness, Interface는 off, harness 또는 api를 사용한다. 기본은 둘 다 off이다. 꺼진 역할의 전용 폴더와 세션은 만들지 않고 메인 지침과 MCP 목록에서 제외한다. 둘 다 꺼지면 request_status도 숨긴다. 유휴 상태에서 끄면 세션을 중지한다. POST는 설정 전체를 보내며 `apiKey?`는 쓰기 전용이다. 생략하면 같은 서버의 키를 유지한다. `clearKey:true`로 키를 지우고 API 모드를 해제한다. 빈 image는 미설정이다. 활성 요청 중 변경은 409로 거절한다. 보조 하네스에 권한 요청이 발생하면 자동 승인하지 않고 중지한 뒤 메인에 알린다.

`GET ...?image=<harness>`는 선택한 하네스의 ACP configOptions를 조회한다. model과 effort는 표시명이 아닌 옵션 값이다. 빈 값은 하네스 기본값이다. Advisor는 최신 Codex Astra 또는 Claude Auto를 추천하고 Interface는 Luna 또는 Haiku의 no-thinking, 지원하지 않으면 low를 추천한다.
