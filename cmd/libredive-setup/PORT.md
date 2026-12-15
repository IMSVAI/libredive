Based on apps/imrs-win and packages/go/i18n at 1bc823e61074af910f49cd1ed2e6e3d0b0c369fa.
The single GUI executable owns the child processes, so setup does not register scheduled tasks or ship a separate daemon launcher.
The Windows driver build.ps1 prepares web assets, builds the GUI and Paddock, packs the verified x64 server files and icon, and links the original icon with an asInvoker manifest.
The WebView2 and native wizards share the same fixed per-user destination, language catalogs, and firewall step. Close the application before updating or removing it.
