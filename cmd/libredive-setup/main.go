package main

import "os"

var version = "dev"

func main() {
	if len(os.Args) == 3 && (os.Args[1] == "--update" || os.Args[1] == "--update-ready") {
		in := &installer{sys: newSystem(), version: version}
		shown = newLanguage(in.sys, options{})
		if err := in.update(os.Args[2], os.Args[1] == "--update-ready"); err != nil {
			if os.Args[1] == "--update-ready" {
				os.Stdout.Close()
			}
			messageBox(0, shown.tr("Update failed: {error}", "error", err.Error()), mbOK|mbIconError)
			os.Exit(1)
		}
		return
	}
	var opts options
	for i := 1; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--native":
			opts.native = true
		case "--uninstall":
			opts.uninstall = true
		case "--language":
			i++
			if i >= len(os.Args) {
				os.Exit(2)
			}
			opts.language = os.Args[i]
		default:
			os.Exit(2)
		}
	}
	in := &installer{sys: newSystem(), version: version}
	in.probe = func() func() { return firewallStep(in.defaultDir(), in.sys.localAppData()) }
	code := runGUI(in, opts)
	in.stopFirewall()
	os.Exit(code)
}
