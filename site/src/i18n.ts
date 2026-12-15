export type Lang = "en" | "ko";

export const REPO = "https://github.com/IMSVAI/libredive";
export const DOWNLOADS = {
  windows: "irm https://libredive.imsv.co.kr/install.ps1 | iex",
  winX64: REPO + "/releases/latest/download/libredive-setup-x64.exe",
};

export function pathIn(lang: Lang, page: "") {
  return (lang === "ko" ? "/ko/" : "/") + page;
}

const en = {
  home: {
    title: "Control your PC with your voice",
    lead: "Tell your AI agent what to do in chat or voice mode. With libredive, it can see your Windows desktop and use your mouse and keyboard through a local VNC server.",
  },
  nav: {
    download: "Download",
    skip: "Skip to content",
  },
  footer: {
    language: "Language",
    theme: "Theme",
    light: "Light",
    dark: "Dark",
  },
  download: {
    win: {
      name: "Windows",
      need: "x64 · Windows 10 (1803 or later) or 11",
      x64: "x64 (most PCs)",
      run: "Press ⊞ Win + R, type powershell, then press Enter. In the PowerShell window that opens, paste the command, then press Enter.",
      help: "Trouble installing?",
      alternative: "Download the EXE instead",
      unsigned: "The EXE is currently unsigned. Windows SmartScreen may warn or block it.",
      copy: "Copy",
      copied: "Copied",
    },
  },
};

const ko: typeof en = {
  home: {
    title: "말 한마디로 PC를 움직이세요",
    lead: "libredive에서 채팅이나 음성으로 AI 에이전트에게 작업을 맡기세요. 에이전트가 이 PC의 로컬 VNC 서버를 통해 화면을 보고 마우스와 키보드를 조작합니다.",
  },
  nav: {
    download: "다운로드",
    skip: "본문으로 건너뛰기",
  },
  footer: {
    language: "언어",
    theme: "테마",
    light: "라이트",
    dark: "다크",
  },
  download: {
    win: {
      name: "Windows",
      need: "x64 · Windows 10(1803 이상) 또는 11",
      x64: "x64 (대부분의 PC)",
      run: "⊞ Win + R을 누르고 powershell을 입력한 뒤 Enter를 누르세요. 열린 PowerShell 창에 명령을 붙여넣고 Enter를 누르세요.",
      help: "설치가 잘 안되나요?",
      alternative: "EXE 직접 다운로드",
      unsigned: "EXE는 현재 미서명 상태이며 Windows SmartScreen에서 경고하거나 차단할 수 있습니다.",
      copy: "복사",
      copied: "복사됨",
    },
  },
};

export const dict = { en, ko };
