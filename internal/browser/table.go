package browser

import "github.com/moond4rk/hackbrowserdata/internal/abe"

// chromiumSafeStorage is the Linux Secret Service label that forks without a label of their own keep.
const chromiumSafeStorage = "Chromium Safe Storage"

// Every channel of a vendor reads its key from the same macOS keychain account.
const (
	chromeKeychainAccount = "Chrome"
	edgeKeychainAccount   = "Microsoft Edge"
	braveKeychainAccount  = "Brave"
)

// browsers is in discovery order, which is also the order records reach the output files.
var browsers = []Browser{
	{
		Name:        "chrome",
		DisplayName: "Chrome",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/Google/Chrome"},
			KeychainAccount:  chromeKeychainAccount,
		},
		Linux: Linux{
			UserDataDirPaths: []string{
				".config/google-chrome",
				".var/app/com.google.Chrome/config/google-chrome",
			},
			KeyringLabel: "Chrome Safe Storage",
			PortalAppID:  "com.google.Chrome",
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Google/Chrome/User Data"},
			Installation: &abe.Installation{
				ExecutableName: "chrome.exe",
				ExecutablePaths: []string{
					`%ProgramFiles%\Google\Chrome\Application\chrome.exe`,
					`%ProgramFiles(x86)%\Google\Chrome\Application\chrome.exe`,
					`%LocalAppData%\Google\Chrome\Application\chrome.exe`,
				},
				Elevator: abe.Elevator{
					CLSID: "{708860E0-F641-4611-8895-7D867DD3675B}",
					IIDs:  []string{"{1BF5208B-295F-4992-B5F4-3A9BB6494838}", "{463ABECF-410D-407F-8AF5-0DF35A005CC8}"},
					Slot:  5,
				},
			},
		},
	},
	{
		Name:        "edge",
		DisplayName: "Microsoft Edge",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/Microsoft Edge"},
			KeychainAccount:  edgeKeychainAccount,
		},
		Linux: Linux{
			UserDataDirPaths: []string{
				".config/microsoft-edge",
				".var/app/com.microsoft.Edge/config/microsoft-edge",
			},
			KeyringLabel: chromiumSafeStorage,
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Microsoft/Edge/User Data"},
			Installation: &abe.Installation{
				ExecutableName: "msedge.exe",
				ExecutablePaths: []string{
					`%ProgramFiles(x86)%\Microsoft\Edge\Application\msedge.exe`,
					`%ProgramFiles%\Microsoft\Edge\Application\msedge.exe`,
				},
				Elevator: abe.Elevator{
					CLSID: "{1FCBE96C-1697-43AF-9140-2897C7C69767}",
					IIDs: []string{
						"{12B23868-6DCD-4D1A-AD4C-65B0285201FC}",
						"{8F7B6792-784D-4047-845D-1782EFBEF205}",
						"{C9C2B807-7731-4F34-81B7-44FF7779522B}",
					},
					Slot: 8,
				},
			},
		},
	},
	{
		Name:        "edge-beta",
		DisplayName: "Microsoft Edge Beta",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/Microsoft Edge Beta"},
			KeychainAccount:  edgeKeychainAccount,
		},
		Linux: Linux{
			UserDataDirPaths: []string{".config/microsoft-edge-beta"},
			KeyringLabel:     chromiumSafeStorage,
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Microsoft/Edge Beta/User Data"},
			Installation: &abe.Installation{
				ExecutableName: "msedge.exe",
				ExecutablePaths: []string{
					`%ProgramFiles(x86)%\Microsoft\Edge Beta\Application\msedge.exe`,
					`%ProgramFiles%\Microsoft\Edge Beta\Application\msedge.exe`,
				},
				Elevator: abe.Elevator{
					CLSID: "{2D393670-D6D7-4960-92F3-96B110CD0073}",
					IIDs: []string{
						"{6D09103B-3959-4B7F-92E1-75BCC284F698}",
						"{0EEC93F9-2644-47DA-8B61-7C8CAD69DDEE}",
						"{F84A0FB0-39D9-4B57-AFA1-8D3B777749B6}",
					},
					Slot: 8,
				},
			},
		},
	},
	{
		Name:        "edge-dev",
		DisplayName: "Microsoft Edge Dev",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/Microsoft Edge Dev"},
			KeychainAccount:  edgeKeychainAccount,
		},
		Linux: Linux{
			UserDataDirPaths: []string{".config/microsoft-edge-dev"},
			KeyringLabel:     chromiumSafeStorage,
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Microsoft/Edge Dev/User Data"},
			Installation: &abe.Installation{
				ExecutableName: "msedge.exe",
				ExecutablePaths: []string{
					`%ProgramFiles(x86)%\Microsoft\Edge Dev\Application\msedge.exe`,
					`%ProgramFiles%\Microsoft\Edge Dev\Application\msedge.exe`,
				},
				Elevator: abe.Elevator{
					CLSID: "{4FBA23B8-B7B6-4F7C-B2EB-BF797886EE6F}",
					IIDs: []string{
						"{D937CD79-115B-4DAA-9D0F-61A57B6928EC}",
						"{D8C0EAB8-CB6B-446D-8058-25F355505456}",
						"{1592D8FD-D678-4453-B9BA-1E2B2F75532C}",
					},
					Slot: 8,
				},
			},
		},
	},
	{
		Name:        "edge-canary",
		DisplayName: "Microsoft Edge Canary",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/Microsoft Edge Canary"},
			KeychainAccount:  edgeKeychainAccount,
		},
		Linux: Linux{
			UserDataDirPaths: []string{".config/microsoft-edge-canary"},
			KeyringLabel:     chromiumSafeStorage,
		},
		// Canary installs per user, without an elevation service, so its values are never app-bound.
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Microsoft/Edge SxS/User Data"},
		},
	},
	{
		Name:        "chromium",
		DisplayName: "Chromium",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/Chromium"},
			KeychainAccount:  "Chromium",
		},
		Linux: Linux{
			UserDataDirPaths: []string{
				".config/chromium",
				"snap/chromium/common/chromium",
				".var/app/org.chromium.Chromium/config/chromium",
				".var/app/io.github.ungoogled_software.ungoogled_chromium/config/chromium",
			},
			KeyringLabel: chromiumSafeStorage,
			PortalAppID:  "org.chromium.Chromium",
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Chromium/User Data"},
		},
	},
	{
		Name:        "chrome-beta",
		DisplayName: "Chrome Beta",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/Google/Chrome Beta"},
			KeychainAccount:  chromeKeychainAccount,
		},
		Linux: Linux{
			UserDataDirPaths: []string{".config/google-chrome-beta"},
			KeyringLabel:     "Chrome Safe Storage",
			PortalAppID:      "com.google.Chrome.beta",
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Google/Chrome Beta/User Data"},
			Installation: &abe.Installation{
				ExecutableName: "chrome.exe",
				ExecutablePaths: []string{
					`%ProgramFiles%\Google\Chrome Beta\Application\chrome.exe`,
					`%ProgramFiles(x86)%\Google\Chrome Beta\Application\chrome.exe`,
					`%LocalAppData%\Google\Chrome Beta\Application\chrome.exe`,
				},
				Elevator: abe.Elevator{
					CLSID: "{DD2646BA-3707-4BF8-B9A7-038691A68FC2}",
					IIDs:  []string{"{B96A14B8-D0B0-44D8-BA68-2385B2A03254}", "{A2721D66-376E-4D2F-9F0F-9070E9A42B5F}"},
					Slot:  5,
				},
			},
		},
	},
	{
		Name:        "chrome-dev",
		DisplayName: "Chrome Dev",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/Google/Chrome Dev"},
			KeychainAccount:  chromeKeychainAccount,
		},
		Linux: Linux{
			UserDataDirPaths: []string{".config/google-chrome-unstable"},
			KeyringLabel:     "Chrome Safe Storage",
			PortalAppID:      "com.google.Chrome.unstable",
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Google/Chrome Dev/User Data"},
			Installation: &abe.Installation{
				ExecutableName: "chrome.exe",
				ExecutablePaths: []string{
					`%ProgramFiles%\Google\Chrome Dev\Application\chrome.exe`,
					`%ProgramFiles(x86)%\Google\Chrome Dev\Application\chrome.exe`,
					`%LocalAppData%\Google\Chrome Dev\Application\chrome.exe`,
				},
				Elevator: abe.Elevator{
					CLSID: "{DA7FDCA5-2CAA-4637-AA17-0740584DE7DA}",
					IIDs:  []string{"{3FEFA48E-C8BF-461F-AED6-63F658CC850A}", "{BB2AA26B-343A-4072-8B6F-80557B8CE571}"},
					Slot:  5,
				},
			},
		},
	},
	{
		Name:        "chrome-canary",
		DisplayName: "Chrome Canary",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/Google/Chrome Canary"},
			KeychainAccount:  chromeKeychainAccount,
		},
		Linux: Linux{
			UserDataDirPaths: []string{".config/google-chrome-canary"},
			KeyringLabel:     "Chrome Safe Storage",
			PortalAppID:      "com.google.Chrome.canary",
		},
		// Canary installs per user, without an elevation service, so its values are never app-bound.
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Google/Chrome SxS/User Data"},
		},
	},
	{
		Name:        "opera",
		DisplayName: "Opera",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/com.operasoftware.Opera"},
			KeychainAccount:  "Opera",
		},
		Linux: Linux{
			UserDataDirPaths: []string{
				".config/opera",
				"snap/opera/current/.config/opera",
				".var/app/com.opera.Opera/config/opera",
			},
			KeyringLabel: chromiumSafeStorage,
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Roaming/Opera Software/Opera Stable"},
		},
	},
	{
		Name:        "opera-gx",
		DisplayName: "OperaGX",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/com.operasoftware.OperaGX"},
			KeychainAccount:  "Opera",
		},
		Linux: Linux{
			UserDataDirPaths: []string{".config/opera-gx"},
			KeyringLabel:     chromiumSafeStorage,
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Roaming/Opera Software/Opera GX Stable"},
		},
	},
	{
		Name:        "vought",
		DisplayName: "Browser from Vought",
		Base:        Chromium,
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Roaming/Browser from Vought"},
		},
	},
	{
		Name:        "vivaldi",
		DisplayName: "Vivaldi",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/Vivaldi"},
			KeychainAccount:  "Vivaldi",
		},
		Linux: Linux{
			UserDataDirPaths: []string{
				".config/vivaldi",
				".var/app/com.vivaldi.Vivaldi/config/vivaldi",
			},
			KeyringLabel: "Chrome Safe Storage",
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Vivaldi/User Data"},
		},
	},
	{
		Name:        "coccoc",
		DisplayName: "CocCoc",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/CocCoc/Browser"},
			KeychainAccount:  "CocCoc",
		},
		Linux: Linux{
			UserDataDirPaths: []string{".config/coccoc-browser"},
			KeyringLabel:     chromiumSafeStorage,
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/CocCoc/Browser/User Data"},
			Installation: &abe.Installation{
				ExecutableName: "browser.exe",
				ExecutablePaths: []string{
					`%ProgramFiles%\CocCoc\Browser\Application\browser.exe`,
					`%ProgramFiles(x86)%\CocCoc\Browser\Application\browser.exe`,
					`%LocalAppData%\CocCoc\Browser\Application\browser.exe`,
				},
				Elevator: abe.Elevator{
					CLSID: "{77358251-489E-46F6-AAD6-1D41B89FEF01}",
					IIDs:  []string{"{7E26AA1D-1A19-4538-9780-D0B6A1A693E5}", "{0E9BCC98-8138-417A-83C3-4D4AAFED6316}"},
					Slot:  5,
				},
			},
		},
	},
	{
		Name:        "brave",
		DisplayName: "Brave",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/BraveSoftware/Brave-Browser"},
			KeychainAccount:  braveKeychainAccount,
		},
		Linux: Linux{
			UserDataDirPaths: []string{
				".config/BraveSoftware/Brave-Browser",
				"snap/brave/current/.config/BraveSoftware/Brave-Browser",
				".var/app/com.brave.Browser/config/BraveSoftware/Brave-Browser",
			},
			KeyringLabel: "Brave Safe Storage",
			PortalAppID:  "com.brave.Browser",
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/BraveSoftware/Brave-Browser/User Data"},
			Installation: &abe.Installation{
				ExecutableName: "brave.exe",
				ExecutablePaths: []string{
					`%ProgramFiles%\BraveSoftware\Brave-Browser\Application\brave.exe`,
					`%ProgramFiles(x86)%\BraveSoftware\Brave-Browser\Application\brave.exe`,
					`%LocalAppData%\BraveSoftware\Brave-Browser\Application\brave.exe`,
				},
				Elevator: abe.Elevator{
					CLSID: "{576B31AF-6369-4B6B-8560-E4B203A97A8B}",
					IIDs:  []string{"{1BF5208B-295F-4992-B5F4-3A9BB6494838}", "{F396861E-0C8E-4C71-8256-2FAE6D759CE9}"},
					Slot:  5,
				},
			},
		},
	},
	{
		Name:        "brave-beta",
		DisplayName: "Brave Beta",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/BraveSoftware/Brave-Browser-Beta"},
			KeychainAccount:  braveKeychainAccount,
		},
		Linux: Linux{
			UserDataDirPaths: []string{".config/BraveSoftware/Brave-Browser-Beta"},
			KeyringLabel:     "Brave Safe Storage",
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/BraveSoftware/Brave-Browser-Beta/User Data"},
			Installation: &abe.Installation{
				ExecutableName: "brave.exe",
				ExecutablePaths: []string{
					`%ProgramFiles%\BraveSoftware\Brave-Browser-Beta\Application\brave.exe`,
					`%ProgramFiles(x86)%\BraveSoftware\Brave-Browser-Beta\Application\brave.exe`,
					`%LocalAppData%\BraveSoftware\Brave-Browser-Beta\Application\brave.exe`,
				},
				Elevator: abe.Elevator{
					CLSID: "{2313F1CD-41F3-4347-BEC0-D722CA412C75}",
					IIDs:  []string{"{B96A14B8-D0B0-44D8-BA68-2385B2A03254}", "{9EBAD7AC-6E1E-4A1C-AA85-1A70CADA8D82}"},
					Slot:  5,
				},
			},
		},
	},
	{
		Name:        "brave-nightly",
		DisplayName: "Brave Nightly",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/BraveSoftware/Brave-Browser-Nightly"},
			KeychainAccount:  braveKeychainAccount,
		},
		Linux: Linux{
			UserDataDirPaths: []string{".config/BraveSoftware/Brave-Browser-Nightly"},
			KeyringLabel:     "Brave Safe Storage",
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/BraveSoftware/Brave-Browser-Nightly/User Data"},
			Installation: &abe.Installation{
				ExecutableName: "brave.exe",
				ExecutablePaths: []string{
					`%ProgramFiles%\BraveSoftware\Brave-Browser-Nightly\Application\brave.exe`,
					`%ProgramFiles(x86)%\BraveSoftware\Brave-Browser-Nightly\Application\brave.exe`,
					`%LocalAppData%\BraveSoftware\Brave-Browser-Nightly\Application\brave.exe`,
				},
				Elevator: abe.Elevator{
					CLSID: "{1CE2F84F-70CB-4389-87DB-D0994830BB17}",
					IIDs:  []string{"{FF672E9F-0994-4322-81E5-3A5A9746140A}", "{1DB2116F-71B7-49F0-8970-33B1DACFB072}"},
					Slot:  5,
				},
			},
		},
	},
	{
		Name:        "yandex",
		DisplayName: "Yandex",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/Yandex/YandexBrowser"},
			KeychainAccount:  "Yandex",
		},
		Linux: Linux{
			UserDataDirPaths: []string{".config/yandex-browser"},
			KeyringLabel:     chromiumSafeStorage,
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Yandex/YandexBrowser/User Data"},
		},
	},
	{
		Name:        "360x",
		DisplayName: "360 Speed X",
		Base:        Chromium,
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/360ChromeX/Chrome/User Data"},
		},
	},
	{
		Name:        "360",
		DisplayName: "360 Speed",
		Base:        Chromium,
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/360chrome/Chrome/User Data"},
		},
	},
	{
		Name:        "qq",
		DisplayName: "QQ",
		Base:        Chromium,
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Tencent/QQBrowser/User Data"},
		},
	},
	{
		Name:        "dc",
		DisplayName: "DC",
		Base:        Chromium,
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/DCBrowser/User Data"},
		},
	},
	{
		Name:        "sogou",
		DisplayName: "Sogou",
		Base:        Chromium,
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Sogou/SogouExplorer/User Data"},
		},
	},
	{
		Name:        "arc",
		DisplayName: "Arc",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/Arc/User Data"},
			KeychainAccount:  "Arc",
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Packages/TheBrowserCompany.Arc_*/LocalCache/Local/Arc/User Data"},
		},
	},
	{
		Name:        "duckduckgo",
		DisplayName: "DuckDuckGo",
		Base:        Chromium,
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/Packages/DuckDuckGo.DesktopBrowser_*/LocalState/EBWebView"},
		},
	},
	{
		Name:        "avast",
		DisplayName: "Avast Secure Browser",
		Base:        Chromium,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/AvastSecureBrowser/Browser"},
			KeychainAccount:  "Avast Secure Browser",
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Local/AVAST Software/Browser/User Data"},
			Installation: &abe.Installation{
				ExecutableName: "avastbrowser.exe",
				ExecutablePaths: []string{
					`%ProgramFiles%\AVAST Software\Browser\Application\avastbrowser.exe`,
					`%ProgramFiles(x86)%\AVAST Software\Browser\Application\avastbrowser.exe`,
				},
				Elevator: abe.Elevator{
					CLSID: "{EAD34EE8-8D08-4CA1-ADA3-64754374D811}",
					IIDs:  []string{"{2B6E593E-D02F-4F44-A387-F5C9A6D61947}", "{7737BB9F-BAC1-4C71-A696-7C82D7994B6F}"},
					Slot:  13,
				},
			},
		},
	},
	{
		Name:        "firefox",
		DisplayName: "Firefox",
		Base:        Firefox,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/Firefox/Profiles"},
		},
		Linux: Linux{
			UserDataDirPaths: []string{
				".mozilla/firefox",
				".config/mozilla/firefox",
				"snap/firefox/common/.mozilla/firefox",
				".var/app/org.mozilla.firefox/config/mozilla/firefox",
				".var/app/org.mozilla.firefox/.mozilla/firefox",
			},
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Roaming/Mozilla/Firefox/Profiles"},
		},
	},
	{
		Name:        "zen",
		DisplayName: "Zen",
		Base:        Firefox,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library/Application Support/zen/Profiles"},
		},
		Linux: Linux{
			UserDataDirPaths: []string{
				".config/zen",
				".var/app/app.zen_browser.zen/.zen",
			},
		},
		Windows: Windows{
			UserDataDirPaths: []string{"AppData/Roaming/zen/Profiles"},
		},
	},
	{
		Name:        "safari",
		DisplayName: "Safari",
		Base:        Safari,
		Darwin: Darwin{
			UserDataDirPaths: []string{"Library"},
		},
	},
}
