package browser

var kinds = []Kind{
	{
		ID: "firefox", Name: "Firefox", Engine: Gecko,
		Processes:  []string{"firefox", "firefox-bin", "firefox-esr"},
		DesktopIDs: []string{"firefox.desktop", "firefox_firefox.desktop", "firefox-esr.desktop", "org.mozilla.firefox.desktop"},
		dataDirs: []string{
			".mozilla/firefox",
			".config/mozilla/firefox",
			"snap/firefox/common/.mozilla/firefox",
			".var/app/org.mozilla.firefox/.mozilla/firefox",
			".var/app/org.mozilla.firefox/config/mozilla/firefox",
		},
	},
	{
		ID: "librewolf", Name: "LibreWolf", Engine: Gecko,
		Processes:  []string{"librewolf", "librewolf-bin"},
		DesktopIDs: []string{"librewolf.desktop", "io.gitlab.librewolf-community.desktop"},
		dataDirs:   []string{".librewolf", ".var/app/io.gitlab.librewolf-community/.librewolf"},
	},
	{
		ID: "chrome", Name: "Google Chrome", Engine: Chromium,
		Processes:   []string{"chrome"},
		DesktopIDs:  []string{"google-chrome.desktop", "com.google.Chrome.desktop"},
		KeyringApps: []string{"chrome"},
		dataDirs:    []string{".config/google-chrome", ".var/app/com.google.Chrome/config/google-chrome"},
	},
	{
		ID: "chromium", Name: "Chromium", Engine: Chromium,
		Processes:   []string{"chromium", "chromium-browse", "chromium-browser"},
		DesktopIDs:  []string{"chromium.desktop", "chromium-browser.desktop", "chromium_chromium.desktop", "org.chromium.Chromium.desktop"},
		KeyringApps: []string{"chromium"},
		dataDirs:    []string{".config/chromium", "snap/chromium/common/chromium", ".var/app/org.chromium.Chromium/config/chromium"},
	},
	{
		ID: "brave", Name: "Brave", Engine: Chromium,
		Processes:   []string{"brave"},
		DesktopIDs:  []string{"brave-browser.desktop", "brave_brave.desktop", "com.brave.Browser.desktop"},
		KeyringApps: []string{"brave"},
		dataDirs:    []string{".config/BraveSoftware/Brave-Browser", "snap/brave/current/.config/BraveSoftware/Brave-Browser", ".var/app/com.brave.Browser/config/BraveSoftware/Brave-Browser"},
	},
	{
		ID: "edge", Name: "Microsoft Edge", Engine: Chromium,
		Processes:   []string{"msedge"},
		DesktopIDs:  []string{"microsoft-edge.desktop", "com.microsoft.Edge.desktop"},
		KeyringApps: []string{"microsoft-edge", "chromium"},
		dataDirs:    []string{".config/microsoft-edge", ".var/app/com.microsoft.Edge/config/microsoft-edge"},
	},
	{
		ID: "vivaldi", Name: "Vivaldi", Engine: Chromium,
		Processes:   []string{"vivaldi-bin", "vivaldi"},
		DesktopIDs:  []string{"vivaldi-stable.desktop", "com.vivaldi.Vivaldi.desktop"},
		KeyringApps: []string{"vivaldi", "chrome"},
		dataDirs:    []string{".config/vivaldi", ".var/app/com.vivaldi.Vivaldi/config/vivaldi"},
	},
	{
		ID: "opera", Name: "Opera", Engine: Chromium,
		Processes:   []string{"opera"},
		DesktopIDs:  []string{"opera.desktop", "com.opera.Opera.desktop"},
		KeyringApps: []string{"opera", "chromium"},
		dataDirs:    []string{".config/opera"},
	},
}
