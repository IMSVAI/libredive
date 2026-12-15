package agentinstall

// The files of the agents that are one program each, with the digest and
// size their own registry gave: npm for OpenCode 1.19.6 and Grok Build 1.0.92,
// the ACP registry for Antigravity 1.5.2, and GitHub Releases for Copilot and Kilo.
// To move one, replace its rows from
// the same registries.
var artifacts = map[string]map[string]artifact{
	"kilo": {
		"darwin-arm64":            {url: "https://github.com/Kilo-Org/kilocode/releases/download/v7.8.32/kilo-darwin-arm64.zip", digest: "sha256:aab60d9e3b9e0e6a67c55e0bc4d044eb4eb14a905991c59f76b64a0a11d44029", size: 74581627},
		"darwin-x64-baseline":     {url: "https://github.com/Kilo-Org/kilocode/releases/download/v7.8.32/kilo-darwin-x64-baseline.zip", digest: "sha256:b51f3ac7f2ea02027b82aaf7e8c7af79f03184fb99067b3cedc1b869ada41fc8", size: 76263011},
		"darwin-x64":              {url: "https://github.com/Kilo-Org/kilocode/releases/download/v7.8.32/kilo-darwin-x64.zip", digest: "sha256:0bdd23fd01bf6063d58533d5b2605bfaf039bfb2b65afdfbf5bb9cfdb7737ef0", size: 76263011},
		"linux-arm64-musl":        {url: "https://github.com/Kilo-Org/kilocode/releases/download/v7.8.32/kilo-linux-arm64-musl.tar.gz", digest: "sha256:0c4afe8c23f603938d9863be7cc5b41924dec3862243fd74b9be1e6328ed855d", size: 83005437},
		"linux-arm64":             {url: "https://github.com/Kilo-Org/kilocode/releases/download/v7.8.32/kilo-linux-arm64.tar.gz", digest: "sha256:f24e3be855255aefd5c691100de6af35c7c5fae3fb16dfdb661ea1ff501c2cd9", size: 85005138},
		"linux-x64-baseline-musl": {url: "https://github.com/Kilo-Org/kilocode/releases/download/v7.8.32/kilo-linux-x64-baseline-musl.tar.gz", digest: "sha256:6e019b87dd72f568dee3b9725cd57f71686674173e3e6bb4f9a539b7f3c83f87", size: 83837044},
		"linux-x64-baseline":      {url: "https://github.com/Kilo-Org/kilocode/releases/download/v7.8.32/kilo-linux-x64-baseline.tar.gz", digest: "sha256:ab7a008a2c0ca6e035b96cd1dc5712a8466a14a45992291a8f0b4b549b94136e", size: 85512099},
		"linux-x64-musl":          {url: "https://github.com/Kilo-Org/kilocode/releases/download/v7.8.32/kilo-linux-x64-musl.tar.gz", digest: "sha256:c956d6a3fabc4ff1e6511855aa8f2e55a3288cb127842eace3266c8b411f21eb", size: 83837085},
		"linux-x64":               {url: "https://github.com/Kilo-Org/kilocode/releases/download/v7.8.32/kilo-linux-x64.tar.gz", digest: "sha256:88bd622110ec61ae92661b208d495e2d53f72b43c4c6bc9b6fa5380c8d3447a4", size: 85512007},
		"windows-arm64":           {url: "https://github.com/Kilo-Org/kilocode/releases/download/v7.8.32/kilo-windows-arm64.zip", digest: "sha256:807573802dce0b33231044d31a8178471943533911824a95fbd39ef8faba85f8", size: 84106175},
		"windows-x64-baseline":    {url: "https://github.com/Kilo-Org/kilocode/releases/download/v7.8.32/kilo-windows-x64-baseline.zip", digest: "sha256:4f1f542baa28f21fbb4801dd01be661f4a164c27042c8156b3237ff15c7e4c59", size: 89462917},
		"windows-x64":             {url: "https://github.com/Kilo-Org/kilocode/releases/download/v7.8.32/kilo-windows-x64.zip", digest: "sha256:5efa1066b4667d43aeb6a6719ff9310ada03b793ad9bc20c6bcbdff6affebf72", size: 89462922},
	},
	"copilot": {
		"darwin-arm64":     {url: "https://github.com/github/copilot-cli/releases/download/v1.0.116/copilot-darwin-arm64.tar.gz", digest: "sha256:acaa227712860978d8a73a7a64395f64dba2c77fcab2304fa21a995f12355584", size: 151753143},
		"darwin-x64":       {url: "https://github.com/github/copilot-cli/releases/download/v1.0.116/copilot-darwin-x64.tar.gz", digest: "sha256:86ed34686e86e6685e21e7fc318c0aaaea30a6a214926925a4665b7ed7ec7682", size: 161377020},
		"linux-arm64":      {url: "https://github.com/github/copilot-cli/releases/download/v1.0.116/copilot-linux-arm64.tar.gz", digest: "sha256:ba3207afd858a93b63c5ccd83c53f43fdb20fc00fd43260a532fb14b5f8d0776", size: 158407409},
		"linux-x64":        {url: "https://github.com/github/copilot-cli/releases/download/v1.0.116/copilot-linux-x64.tar.gz", digest: "sha256:ffea833980a9767a18aff7fd8459085a044266c26ca6a9edafe59cdcff718c79", size: 164131993},
		"linux-arm64-musl": {url: "https://github.com/github/copilot-cli/releases/download/v1.0.116/copilot-linuxmusl-arm64.tar.gz", digest: "sha256:78b42cb2772a0e029be994e236b732e2a26c064b111bddddc1ca9d77ed72c6c2", size: 157644378},
		"linux-x64-musl":   {url: "https://github.com/github/copilot-cli/releases/download/v1.0.116/copilot-linuxmusl-x64.tar.gz", digest: "sha256:466d07c1b22582be025c4ef61d0eb47446a3c988ea029609f0bb465a9713452b", size: 171932132},
		"windows-arm64":    {url: "https://github.com/github/copilot-cli/releases/download/v1.0.116/copilot-win32-arm64.zip", digest: "sha256:977f63d1f5e8c1df433d01c6258974ee7dc0bcf905b74962465d132baebd43b8", size: 146895685},
		"windows-x64":      {url: "https://github.com/github/copilot-cli/releases/download/v1.0.116/copilot-win32-x64.zip", digest: "sha256:5de1c201158582252f915cd375badfde7d54ff247cf15dc97db97f71d4a4e1a7", size: 144471775},
	},
	"antigravity": {
		"darwin-arm64": {
			url:    "https://dl.google.com/agy-extensions/releases/macos/agy-acp-server-1.5.2-darwin-arm64.zip",
			digest: "sha256:123a16d5c40a8ac99e20f01a62b68dd860fd96b1c528dfb8eaa37ca8733d4845",
			size:   100309778,
		},
		"darwin-x64": {
			url:    "https://dl.google.com/agy-extensions/releases/macos/agy-acp-server-1.5.2-darwin-x86_64.zip",
			digest: "sha256:92addb5580577b5356d35484d72d1a113d9c5312ad766bcb304983aa8e3fbb06",
			size:   106351992,
		},
		"linux-arm64": {
			url:    "https://dl.google.com/agy-extensions/releases/linux/agy-acp-server-1.5.2-linux-arm64.zip",
			digest: "sha256:e729e05ef54ef0763e48900032466b47fa7c9939cde257f93ba49410ab577acb",
			size:   264270419,
		},
		"linux-x64": {
			url:    "https://dl.google.com/agy-extensions/releases/linux/agy-acp-server-1.5.2-linux-x86_64.zip",
			digest: "sha256:99dd8612450805011619d7b8447ce374c289e00549d8557f36790e1dd6256852",
			size:   273964075,
		},
		"windows-arm64": {
			url:    "https://dl.google.com/agy-extensions/releases/windows/agy-acp-server-1.5.2-windows-arm64.zip",
			digest: "sha256:8a4b2ea8df2ffefae33309348752e9119d21a6d36090c0eb48631c2e8f5781ab",
			size:   108049351,
		},
		"windows-x64": {
			url:    "https://dl.google.com/agy-extensions/releases/windows/agy-acp-server-1.5.2-windows-x86_64.zip",
			digest: "sha256:5cbadd4f4df698572473d8890fc26ec2dc1724501f06e3a963941daec2bd21d6",
			size:   105407645,
		},
	},
	"grok": {
		"darwin-arm64": {
			url:    "https://registry.npmjs.org/@xai-official/grok-darwin-arm64/-/grok-darwin-arm64-1.0.92.tgz",
			digest: "sha512:b16aa5a59cfdc4730e7d16baea21c10e4486e818d1ac4052a802e955a0afb9067fb3765e304dfed585178b524b7eaf436398f4a68e988b7e1c7fdefdd72ab282",
			size:   53307123,
		},
		"darwin-x64": {
			url:    "https://registry.npmjs.org/@xai-official/grok-darwin-x64/-/grok-darwin-x64-1.0.92.tgz",
			digest: "sha512:bfa918d73a84708c08e66cb622bace8b8f5e7addacd2b55ced66f6ca07812140146403b8e5265515f462f140ffc2e93c6131761077277335e9f0aa04be6407e5",
			size:   60223508,
		},
		"linux-arm64": {
			url:    "https://registry.npmjs.org/@xai-official/grok-linux-arm64/-/grok-linux-arm64-1.0.92.tgz",
			digest: "sha512:e3a408531744ece3fdf1c573c4470c399f3e68552e75068e8bf5adedbb44f37c63a671edd8d6ce1823512ed7809f9700bc8389fb1176841a58770f2457307e52",
			size:   54018497,
		},
		"linux-x64": {
			url:    "https://registry.npmjs.org/@xai-official/grok-linux-x64/-/grok-linux-x64-1.0.92.tgz",
			digest: "sha512:ab096cd6c6726b9c99a2b97b41c4af20231f00d00d4544a708730b268cc0199ae6c305deb8149c2441e28cd179b23ac36f7a3e8af3b4bbae6fb5035e2cf7ac08",
			size:   59228894,
		},
		"windows-arm64": {
			url:    "https://registry.npmjs.org/@xai-official/grok-win32-arm64/-/grok-win32-arm64-1.0.92.tgz",
			digest: "sha512:07b56951e5e360baa3a28cb7d2fe56bb3165ab1bd5892aec0fbd3ebb63fd6adbb4164cacd1cbdc5b3a3caaddd41d39bdb3332401a15a0be22beab7b023f3ee92",
			size:   50217886,
		},
		"windows-x64": {
			url:    "https://registry.npmjs.org/@xai-official/grok-win32-x64/-/grok-win32-x64-1.0.92.tgz",
			digest: "sha512:04afb9616d7880c762318c091612608e0c66929fd1e38285269cd1d36d5591ad55f31887c753897a403e20e998d868432da360e6689ba7098bd010a55482cba6",
			size:   54308079,
		},
	},
	"opencode": {
		"darwin-arm64": {
			url:    "https://registry.npmjs.org/opencode-darwin-arm64/-/opencode-darwin-arm64-1.19.6.tgz",
			digest: "sha512:1998c4b0e4e5aff7bc7d417e96c16d4c918d2321df51970df7e88deae5c06ec1fab753c900166b584fb92eedab697ee0fc45175c2081f4d27d2f403231c5a428",
			size:   64025014,
		},
		"darwin-x64": {
			url:    "https://registry.npmjs.org/opencode-darwin-x64/-/opencode-darwin-x64-1.19.6.tgz",
			digest: "sha512:ef400872c8e1f72c2c87e72e4664a433388a9bf768274bbd27fe41bd4fd9081a5160f5a52aea4635615136e6b7c5f8cca928c6b8099b408d878c5a4dfb538fca",
			size:   68832741,
		},
		"darwin-x64-baseline": {
			url:    "https://registry.npmjs.org/opencode-darwin-x64-baseline/-/opencode-darwin-x64-baseline-1.19.6.tgz",
			digest: "sha512:524008fa9f4780312702508e04b4c022a378816dbeef204427194d7a2a08d77f779fd46e3292651dc3ac72f246eb2667fb045168595237672de2c48b1c632105",
			size:   68832727,
		},
		"linux-arm64": {
			url:    "https://registry.npmjs.org/opencode-linux-arm64/-/opencode-linux-arm64-1.19.6.tgz",
			digest: "sha512:5a79597ba060c4a31e6ae9e25ab7e228d4aadad933e051b001db0131e37958fc2cc54455bba426d9e42ebf54af98960612634ac7255f5f79b5c28aef70ff9cf5",
			size:   78132480,
		},
		"linux-arm64-musl": {
			url:    "https://registry.npmjs.org/opencode-linux-arm64-musl/-/opencode-linux-arm64-musl-1.19.6.tgz",
			digest: "sha512:98429aa446b3de66178f6edbdaa5d04f475aef085500caf48688ccd443bb3b8c28eb75e22674d4567323e82dc1eaf87cca8e58ece345c2916aff6eb8fb8142c9",
			size:   77882144,
		},
		"linux-x64": {
			url:    "https://registry.npmjs.org/opencode-linux-x64/-/opencode-linux-x64-1.19.6.tgz",
			digest: "sha512:494412d36deee3afb6fb03147a3d429bc5521691d477673a70ee26dabeecb9168282b7488d1d625ebede6e5df5c5bfe01f36984bae719e3d5fc51a87a73854d4",
			size:   79341276,
		},
		"linux-x64-baseline": {
			url:    "https://registry.npmjs.org/opencode-linux-x64-baseline/-/opencode-linux-x64-baseline-1.19.6.tgz",
			digest: "sha512:e75e22d5c8fc64672040a5e0dc4a807b6615579203ec42b7bba2ee22ab123e1a559d60f05a38897a363384e5876d1318a5f6d56ede831da6ecf4151bc079fbce",
			size:   79341311,
		},
		"linux-x64-baseline-musl": {
			url:    "https://registry.npmjs.org/opencode-linux-x64-baseline-musl/-/opencode-linux-x64-baseline-musl-1.19.6.tgz",
			digest: "sha512:a8277267b60cab0436283ee8f6eb14a80d41f01ee9a78c3f268ce537b36f54a1c120a138b7f85263356ca2f9ec24ad731e43d8fb261ae2a2b96101f7df7ffe63",
			size:   79375261,
		},
		"linux-x64-musl": {
			url:    "https://registry.npmjs.org/opencode-linux-x64-musl/-/opencode-linux-x64-musl-1.19.6.tgz",
			digest: "sha512:f21a4ecb88e88067b0143283232878b0b8832ac30a6263f4b3a639c61d848158009088ef8fdb1fb71c36b3dbba021e312a8519f676eed596dfe0ad378cbe2a9a",
			size:   79375297,
		},
		"windows-arm64": {
			url:    "https://registry.npmjs.org/opencode-windows-arm64/-/opencode-windows-arm64-1.19.6.tgz",
			digest: "sha512:becd182a1d3dad0c8372be5bae8dd62f731ec06553e44b8fafdf7446d245324ee8d5f9947861c0325a4c9f8da6e741ac4290448d1846e8959b3f9404a7b329bf",
			size:   73529582,
		},
		"windows-x64": {
			url:    "https://registry.npmjs.org/opencode-windows-x64/-/opencode-windows-x64-1.19.6.tgz",
			digest: "sha512:a82877e213615f8c9a36639f5d95e3c5b6a2e58fc75e04e058a69393fe537c3100b3ed105abf4e16279b254fc9dedbd99c22e4b63b043005c9b28630288da6c6",
			size:   79835475,
		},
		"windows-x64-baseline": {
			url:    "https://registry.npmjs.org/opencode-windows-x64-baseline/-/opencode-windows-x64-baseline-1.19.6.tgz",
			digest: "sha512:a1413dc48da24ae71b760e1a80fc9065e12947731ad3a23671c86f5a2ead52e8d214088b8f85a39187cc4b13518c8c0e9158434374a1f38d1bc1e33345313136",
			size:   79835464,
		},
	},
}
