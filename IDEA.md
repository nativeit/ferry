Develop a small CLI-first application to automate the syncing of bookmarks, sesion cookies, and user data between different browsers.

- The system's main/default browser should be treated as the default primary browser.
  - Add a variable and CLI flag to designate a different browser as the default/primary.
  - Add a variable and CLI option that attributes a priority value (`0`-`100`, defaults to `0`) to the chosen browser. Set to `0` to allow the script to automatically determine which browser is the default/primary. Use this priority to determine ordering and conflict resolution during the syncing routine.
- Create a first-run onboarding/initial configuration routine that runs interactively, and allows the user to define their primary browser, add other browsers, set any required initial options, and informs the user their settings are saved in a `.conf` file at `$PWD/.conf`.
  - Add a `.conf` file to hold configuration settings. 
  - If the `.conf` file is not detected when the script is executed, assume it is the first-run, and proceed with the onboardingj/initial configuration routine with the user.
  - Add a CLI flag to manually specify a `.conf` file to use when running.
- Following the first-run/initial configuration, prompt the user to install the script as a service, and allow it to run on a schedule.
  - Ask the user to set a "maintenance window" for when/how often the syncing routines should run. If left unset, default to once each day at `00:00:00`.
  - To prevent unnecessary resource usage, the service performs a very quick check for changes at user login, and every hour while logged in. 
    - If changes are detected, the sync routine will be set to run during the next maintenance window. 
    - If no changes are detected, skip the maintenance window.
    - This service should be ultra-light-weight and unintrusive.
- Add CLI functions to manually perform one-off tasks like exporting bookmarks, syncing session cookies, setting/updating options, etc..
- Add support for reading a `.env` file for users to provide environment variables. Source the `.env` file early, before executing any routines.
- Create a small, local GUI dashboard for the user to add/edit/remove browsers, set options, display sync statuses, monitor log/script output, and import/export their preferences.
- Include support for Linux, Windows, and MacOS.
  - Start with Linux (this host)

The script should:

- Export the bookmarks from the default browser, then import them to any other configured browser that's present/detected on the system (this is enabled by default, but imports each browser's bookmarks into a bookmark folder `Imported ${BROWSER}:-"Default"`. 
  - The user can specify where/how to import bookmarks in the settings, or enable a "Full Sync", which will attempt to show the same set of bookmarks in the same locations across all configured browsers. This can be specified with a CLI flag, the `.conf` file, in the GUI preferences, or with a `.env` variable.
- Sync each browser's session cookies and site preferences to provide seamless experiences across common websites when moving from one browser to another (opt-in-only by default).
  - Preferences can be set per-site, whitelists can be supplied with CLI flags or a `.env` variable that points to a `cookies-whitelist.conf`, or the user can allow the program to select commonly-used session cookies. 
- Attempt to read/match/translate browser settings/preferences between Firefox, Safari, and Chromium-based browsers (this runs by default, but does not make changes without manual approval, and can be disabled in preferences. Users can pass the location of `browser-prefs.conf` to the CLI or in an `.env` variable.).
- Match extensions and sync data between extensions/plugins installed in multiple browsers (this defaults to disabled, but can be enabled in preferences).
  - Optionally, search for and install extensions/plugins from one browser to another. (Manually-triggered only, via the CLI or GUI dashboard).

