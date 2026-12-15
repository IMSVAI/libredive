package app

import (
	"html"
	"net/url"
	"strings"
)

func external(page, link string) string {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	if base, err := url.Parse(page); err == nil && base.Host != "" && strings.EqualFold(u.Host, base.Host) && u.Scheme == base.Scheme {
		return ""
	}
	return u.String()
}

const shim = `(() => {
  window.immerseApp = true;
  const send = (Method, Value) => chrome.webview.postMessage(JSON.stringify({Method, Value}));
  window.immerseOpenExternal = (value) => send("immerseOpenExternal", value);
  const toBrowser = (href) => {
    try {
      const u = new URL(href, location.href);
      if ((u.protocol === "http:" || u.protocol === "https:") && u.origin !== location.origin) return u.href;
    } catch (e) {}
    return "";
  };
  const open = window.open;
  window.open = function (href, target, features) {
    const away = href ? toBrowser(String(href)) : "";
    if (away) { window.immerseOpenExternal(away); return null; }
    return open.call(window, href, target, features);
  };
  document.addEventListener("click", (event) => {
    const link = event.target && event.target.closest ? event.target.closest("a[href]") : null;
    if (!link) return;
    const away = toBrowser(link.href);
    if (away) { event.preventDefault(); window.immerseOpenExternal(away); }
  }, true);
})();`

func waitingPage(lang, text, detail string) string {
	return `<!doctype html><html lang="` + html.EscapeString(lang) + `"><head><meta charset="utf-8"><title>Libredive</title>
<style>body{margin:0;height:100vh;display:flex;align-items:center;justify-content:center;font-family:"Segoe UI","Malgun Gothic",system-ui,sans-serif;word-break:keep-all;color:#222;background:#fff}
main{max-width:520px;padding:24px;text-align:center}h1{font-size:20px;font-weight:600}p{color:#666;line-height:1.6;white-space:pre-line}</style></head>
<body><main><h1>` + html.EscapeString(text) + `</h1><p>` + html.EscapeString(detail) + `</p></main></body></html>`
}

// placeWindow is the window's place on a screen's work area: 1280×860 at
// the screen's scaling, no larger than the area, in its middle.
func placeWindow(left, top, areaWidth, areaHeight, dpi int) (x, y, width, height int) {
	width, height = 1280*dpi/96, 860*dpi/96
	if areaWidth > 0 {
		width = min(width, areaWidth)
		left += (areaWidth - width) / 2
	}
	if areaHeight > 0 {
		height = min(height, areaHeight)
		top += (areaHeight - height) / 2
	}
	return left, top, width, height
}
