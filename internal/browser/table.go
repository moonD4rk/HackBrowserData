package browser

import "github.com/moond4rk/hackbrowserdata/internal/masterkey"

// chromiumSafeStorage is the Linux Secret Service label that forks without a label of their own keep.
const chromiumSafeStorage = "Chromium Safe Storage"

// browsers is in discovery order, which is also the order records reach the output files.
var browsers = []Browser{
	{
		Name:        "chrome",
		DisplayName: "Chrome",
		Base:        Chromium,
		Darwin: Platform{
			UserDataDirPaths: []string{"Library/Application Support/Google/Chrome"},
			SecretLabel:      "Chrome",
		},
		Linux: Platform{
			UserDataDirPaths: []string{
				".config/google-chrome",
				".var/app/com.google.Chrome/config/google-chrome",
			},
			SecretLabel: "Chrome Safe Storage",
			PortalAppID: "com.google.Chrome",
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Google/Chrome/User Data"},
			Executable:       "chrome.exe",
			ExecutableFallbacks: []string{
				`%ProgramFiles%\Google\Chrome\Application\chrome.exe`,
				`%ProgramFiles(x86)%\Google\Chrome\Application\chrome.exe`,
				`%LocalAppData%\Google\Chrome\Application\chrome.exe`,
			},
			ABE: masterkey.ABEChromeBase,
		},
	},
	{
		Name:        "edge",
		DisplayName: "Microsoft Edge",
		Base:        Chromium,
		Darwin: Platform{
			UserDataDirPaths: []string{"Library/Application Support/Microsoft Edge"},
			SecretLabel:      "Microsoft Edge",
		},
		Linux: Platform{
			UserDataDirPaths: []string{
				".config/microsoft-edge",
				".var/app/com.microsoft.Edge/config/microsoft-edge",
			},
			SecretLabel: chromiumSafeStorage,
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Microsoft/Edge/User Data"},
			Executable:       "msedge.exe",
			ExecutableFallbacks: []string{
				`%ProgramFiles(x86)%\Microsoft\Edge\Application\msedge.exe`,
				`%ProgramFiles%\Microsoft\Edge\Application\msedge.exe`,
			},
			ABE: masterkey.ABEEdge,
		},
	},
	{
		Name:        "edge-beta",
		DisplayName: "Microsoft Edge Beta",
		Base:        Chromium,
		Linux: Platform{
			UserDataDirPaths: []string{".config/microsoft-edge-beta"},
			SecretLabel:      chromiumSafeStorage,
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Microsoft/Edge Beta/User Data"},
			Executable:       "msedge.exe",
			ExecutableFallbacks: []string{
				`%ProgramFiles(x86)%\Microsoft\Edge Beta\Application\msedge.exe`,
				`%ProgramFiles%\Microsoft\Edge Beta\Application\msedge.exe`,
			},
			ABE: masterkey.ABEEdge,
		},
	},
	{
		Name:        "edge-dev",
		DisplayName: "Microsoft Edge Dev",
		Base:        Chromium,
		Linux: Platform{
			UserDataDirPaths: []string{".config/microsoft-edge-dev"},
			SecretLabel:      chromiumSafeStorage,
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Microsoft/Edge Dev/User Data"},
			Executable:       "msedge.exe",
			ExecutableFallbacks: []string{
				`%ProgramFiles(x86)%\Microsoft\Edge Dev\Application\msedge.exe`,
				`%ProgramFiles%\Microsoft\Edge Dev\Application\msedge.exe`,
			},
			ABE: masterkey.ABEEdge,
		},
	},
	{
		Name:        "edge-canary",
		DisplayName: "Microsoft Edge Canary",
		Base:        Chromium,
		// Canary installs per user, without an elevation service, so its values are never app-bound.
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Microsoft/Edge SxS/User Data"},
		},
	},
	{
		Name:        "chromium",
		DisplayName: "Chromium",
		Base:        Chromium,
		Darwin: Platform{
			UserDataDirPaths: []string{"Library/Application Support/Chromium"},
			SecretLabel:      "Chromium",
		},
		Linux: Platform{
			UserDataDirPaths: []string{
				".config/chromium",
				"snap/chromium/common/chromium",
				".var/app/org.chromium.Chromium/config/chromium",
				".var/app/io.github.ungoogled_software.ungoogled_chromium/config/chromium",
			},
			SecretLabel: chromiumSafeStorage,
			PortalAppID: "org.chromium.Chromium",
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Chromium/User Data"},
		},
	},
	{
		Name:        "chrome-beta",
		DisplayName: "Chrome Beta",
		Base:        Chromium,
		Darwin: Platform{
			UserDataDirPaths: []string{"Library/Application Support/Google/Chrome Beta"},
			SecretLabel:      "Chrome",
		},
		Linux: Platform{
			UserDataDirPaths: []string{".config/google-chrome-beta"},
			SecretLabel:      "Chrome Safe Storage",
			PortalAppID:      "com.google.Chrome.beta",
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Google/Chrome Beta/User Data"},
			Executable:       "chrome.exe",
			ExecutableFallbacks: []string{
				`%ProgramFiles%\Google\Chrome Beta\Application\chrome.exe`,
				`%ProgramFiles(x86)%\Google\Chrome Beta\Application\chrome.exe`,
				`%LocalAppData%\Google\Chrome Beta\Application\chrome.exe`,
			},
			ABE: masterkey.ABEChromeBase,
		},
	},
	{
		Name:        "chrome-dev",
		DisplayName: "Chrome Dev",
		Base:        Chromium,
		Linux: Platform{
			UserDataDirPaths: []string{".config/google-chrome-unstable"},
			SecretLabel:      "Chrome Safe Storage",
			PortalAppID:      "com.google.Chrome.unstable",
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Google/Chrome Dev/User Data"},
			Executable:       "chrome.exe",
			ExecutableFallbacks: []string{
				`%ProgramFiles%\Google\Chrome Dev\Application\chrome.exe`,
				`%ProgramFiles(x86)%\Google\Chrome Dev\Application\chrome.exe`,
				`%LocalAppData%\Google\Chrome Dev\Application\chrome.exe`,
			},
			ABE: masterkey.ABEChromeBase,
		},
	},
	{
		Name:        "chrome-canary",
		DisplayName: "Chrome Canary",
		Base:        Chromium,
		Linux: Platform{
			UserDataDirPaths: []string{".config/google-chrome-canary"},
			SecretLabel:      "Chrome Safe Storage",
			PortalAppID:      "com.google.Chrome.canary",
		},
		// Canary installs per user, without an elevation service, so its values are never app-bound.
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Google/Chrome SxS/User Data"},
		},
	},
	{
		Name:        "opera",
		DisplayName: "Opera",
		Base:        Chromium,
		Darwin: Platform{
			UserDataDirPaths: []string{"Library/Application Support/com.operasoftware.Opera"},
			SecretLabel:      "Opera",
		},
		Linux: Platform{
			UserDataDirPaths: []string{
				".config/opera",
				"snap/opera/current/.config/opera",
				".var/app/com.opera.Opera/config/opera",
			},
			SecretLabel: chromiumSafeStorage,
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Roaming/Opera Software/Opera Stable"},
		},
	},
	{
		Name:        "opera-gx",
		DisplayName: "OperaGX",
		Base:        Chromium,
		Darwin: Platform{
			UserDataDirPaths: []string{"Library/Application Support/com.operasoftware.OperaGX"},
			SecretLabel:      "Opera",
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Roaming/Opera Software/Opera GX Stable"},
		},
	},
	{
		Name:        "vought",
		DisplayName: "Browser from Vought",
		Base:        Chromium,
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Roaming/Browser from Vought"},
		},
	},
	{
		Name:        "vivaldi",
		DisplayName: "Vivaldi",
		Base:        Chromium,
		Darwin: Platform{
			UserDataDirPaths: []string{"Library/Application Support/Vivaldi"},
			SecretLabel:      "Vivaldi",
		},
		Linux: Platform{
			UserDataDirPaths: []string{
				".config/vivaldi",
				".var/app/com.vivaldi.Vivaldi/config/vivaldi",
			},
			SecretLabel: "Chrome Safe Storage",
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Vivaldi/User Data"},
		},
	},
	{
		Name:        "coccoc",
		DisplayName: "CocCoc",
		Base:        Chromium,
		Darwin: Platform{
			UserDataDirPaths: []string{"Library/Application Support/Coccoc"},
			SecretLabel:      "CocCoc",
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/CocCoc/Browser/User Data"},
			Executable:       "browser.exe",
			ExecutableFallbacks: []string{
				`%ProgramFiles%\CocCoc\Browser\Application\browser.exe`,
				`%ProgramFiles(x86)%\CocCoc\Browser\Application\browser.exe`,
				`%LocalAppData%\CocCoc\Browser\Application\browser.exe`,
			},
			ABE: masterkey.ABEChromeBase,
		},
	},
	{
		Name:        "brave",
		DisplayName: "Brave",
		Base:        Chromium,
		Darwin: Platform{
			UserDataDirPaths: []string{"Library/Application Support/BraveSoftware/Brave-Browser"},
			SecretLabel:      "Brave",
		},
		Linux: Platform{
			UserDataDirPaths: []string{
				".config/BraveSoftware/Brave-Browser",
				"snap/brave/current/.config/BraveSoftware/Brave-Browser",
				".var/app/com.brave.Browser/config/BraveSoftware/Brave-Browser",
			},
			SecretLabel: "Brave Safe Storage",
			PortalAppID: "com.brave.Browser",
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/BraveSoftware/Brave-Browser/User Data"},
			Executable:       "brave.exe",
			ExecutableFallbacks: []string{
				`%ProgramFiles%\BraveSoftware\Brave-Browser\Application\brave.exe`,
				`%ProgramFiles(x86)%\BraveSoftware\Brave-Browser\Application\brave.exe`,
				`%LocalAppData%\BraveSoftware\Brave-Browser\Application\brave.exe`,
			},
			ABE: masterkey.ABEChromeBase,
		},
	},
	{
		Name:        "brave-beta",
		DisplayName: "Brave Beta",
		Base:        Chromium,
		Linux: Platform{
			UserDataDirPaths: []string{".config/BraveSoftware/Brave-Browser-Beta"},
			SecretLabel:      "Brave Safe Storage",
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/BraveSoftware/Brave-Browser-Beta/User Data"},
			Executable:       "brave.exe",
			ExecutableFallbacks: []string{
				`%ProgramFiles%\BraveSoftware\Brave-Browser-Beta\Application\brave.exe`,
				`%ProgramFiles(x86)%\BraveSoftware\Brave-Browser-Beta\Application\brave.exe`,
				`%LocalAppData%\BraveSoftware\Brave-Browser-Beta\Application\brave.exe`,
			},
			ABE: masterkey.ABEChromeBase,
		},
	},
	{
		Name:        "brave-nightly",
		DisplayName: "Brave Nightly",
		Base:        Chromium,
		Linux: Platform{
			UserDataDirPaths: []string{".config/BraveSoftware/Brave-Browser-Nightly"},
			SecretLabel:      "Brave Safe Storage",
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/BraveSoftware/Brave-Browser-Nightly/User Data"},
			Executable:       "brave.exe",
			ExecutableFallbacks: []string{
				`%ProgramFiles%\BraveSoftware\Brave-Browser-Nightly\Application\brave.exe`,
				`%ProgramFiles(x86)%\BraveSoftware\Brave-Browser-Nightly\Application\brave.exe`,
				`%LocalAppData%\BraveSoftware\Brave-Browser-Nightly\Application\brave.exe`,
			},
			ABE: masterkey.ABEChromeBase,
		},
	},
	{
		Name:        "yandex",
		DisplayName: "Yandex",
		Base:        Chromium,
		Darwin: Platform{
			UserDataDirPaths: []string{"Library/Application Support/Yandex/YandexBrowser"},
			SecretLabel:      "Yandex",
		},
		Linux: Platform{
			UserDataDirPaths: []string{".config/yandex-browser"},
			SecretLabel:      chromiumSafeStorage,
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Yandex/YandexBrowser/User Data"},
		},
	},
	{
		Name:        "360x",
		DisplayName: "360 Speed X",
		Base:        Chromium,
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/360ChromeX/Chrome/User Data"},
		},
	},
	{
		Name:        "360",
		DisplayName: "360 Speed",
		Base:        Chromium,
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/360chrome/Chrome/User Data"},
		},
	},
	{
		Name:        "qq",
		DisplayName: "QQ",
		Base:        Chromium,
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Tencent/QQBrowser/User Data"},
		},
	},
	{
		Name:        "dc",
		DisplayName: "DC",
		Base:        Chromium,
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/DCBrowser/User Data"},
		},
	},
	{
		Name:        "sogou",
		DisplayName: "Sogou",
		Base:        Chromium,
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Sogou/SogouExplorer/User Data"},
		},
	},
	{
		Name:        "arc",
		DisplayName: "Arc",
		Base:        Chromium,
		Darwin: Platform{
			UserDataDirPaths: []string{"Library/Application Support/Arc/User Data"},
			SecretLabel:      "Arc",
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Packages/TheBrowserCompany.Arc_*/LocalCache/Local/Arc/User Data"},
		},
	},
	{
		Name:        "duckduckgo",
		DisplayName: "DuckDuckGo",
		Base:        Chromium,
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Local/Packages/DuckDuckGo.DesktopBrowser_*/LocalState/EBWebView"},
		},
	},
	{
		Name:        "firefox",
		DisplayName: "Firefox",
		Base:        Firefox,
		Darwin: Platform{
			UserDataDirPaths: []string{"Library/Application Support/Firefox/Profiles"},
		},
		Linux: Platform{
			UserDataDirPaths: []string{
				".mozilla/firefox",
				".config/mozilla/firefox",
				"snap/firefox/common/.mozilla/firefox",
				".var/app/org.mozilla.firefox/config/mozilla/firefox",
				".var/app/org.mozilla.firefox/.mozilla/firefox",
			},
		},
		Windows: Platform{
			UserDataDirPaths: []string{"AppData/Roaming/Mozilla/Firefox/Profiles"},
		},
	},
	{
		Name:        "zen",
		DisplayName: "Zen",
		Base:        Firefox,
		Linux: Platform{
			UserDataDirPaths: []string{
				".config/zen",
				".var/app/app.zen_browser.zen/.zen",
			},
		},
	},
	{
		Name:        "safari",
		DisplayName: "Safari",
		Base:        Safari,
		Darwin: Platform{
			UserDataDirPaths: []string{"Library/Safari"},
		},
	},
}
