package main

import "os"

func main() {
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
	in := &installer{sys: newSystem(), version: "0.1.0"}
	in.probe = func() func() { return firewallStep(in.defaultDir(), in.sys.localAppData()) }
	code := runGUI(in, opts)
	in.stopFirewall()
	os.Exit(code)
}
