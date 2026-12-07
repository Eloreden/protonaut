# Protonaut

A desktop companion dashboard for your Steam/Proton library on Linux, built with [Wails](https://wails.io) (Go + React).

Protonaut doesn't launch your games — Steam already does that. Instead, it sits alongside Steam and:

1. Reads your local Steam libraries directly from disk to build a game list, without needing the Steam API or an internet connection.
2. Watches running processes to detect which Proton game is currently active.
3. Automatically launches a companion tool (e.g. [Protontricks](https://github.com/Matoking/protontricks)) that you've paired with that game, so tools like winetricks GUIs, trainers, or mod managers start alongside it without manual steps.

## How it works

- **Library scanning** (`backend/steamIntegration.go`): parses Steam's `libraryfolders.vdf` to find every library folder, then reads each `appmanifest_*.acf` to list installed apps. Non-game entries (Proton runtimes, Steam Linux Runtime, redistributables, SDKs, dedicated servers, uploaders) are filtered out heuristically.
- **Cover art** (`backend/coverCache.go`): on first view, resolves the real header image URL via the Steam Store API and caches it to `~/.cache/Protonaut/covers/{appid}.jpg`. This avoids a known issue with the naive CDN URL pattern, which can return a stale/placeholder community-hub image instead of a proper 404.
- **Favorites** (`backend/favoritesManager.go`): starred games are stored locally in `~/.config/Protonaut/favorites.json`. This is intentional — Steam's own collections are stored in `localconfig.vdf` under hashed IDs that can't be reliably mapped back to an AppID, so favorites are managed entirely by Protonaut instead.
- **Process detection**: polls `/proc/<pid>/environ` for running processes to find `SteamAppId`, which identifies which game (if any) is currently running under Proton, and displays a "running" badge with its PID.
- **Companion launch** (`backend/companionManager.go`, `backend/companionLaunch.go`, `backend/compatTool.go`): companions are configured per-game in `~/.config/Protonaut/companions.json`. When a paired game is detected as running, its companion is launched automatically (e.g. `protontricks-launch --no-bwrap --appid <id> <exe>`, plus `--no-runtime` for Proton builds without a runtime, Squirrel launcher resolution and per-app arguments, see [Known issues](#known-issues-with-companions)); companions can also be added/removed manually from the UI via a native file picker. Clicking a game's cell launches its companions on demand — handy when automatic launch is disabled.
- **Companion installer** (`backend/companionInstaller.go`): the **+ Install companion** button in the header asks for a Windows setup and runs it in a temporary Proton prefix (`~/.cache/Protonaut/companion-setup-*`, deleted afterwards), using Steam's default Proton or the first custom Proton found. When the setup is done (if it opens the program at the end, close it), Protonaut copies the folders the setup created in `AppData\Local`, `Program Files` and `Program Files (x86)` to `~/Documents/<name>` (your XDG documents folder) and lists the executables found. No game prefix is touched: add the `.exe` to the games you want with **+ Companion**, like HunterPie. Running it again on an existing folder overwrites the program files and keeps anything else (e.g. user data). Setups that also need registry keys or files outside those folders won't work this way. A Squirrel package (`.nupkg`, e.g. `WeMod-11.6.0-full.nupkg`) is extracted instead of run: its `lib/<framework>/` goes to `~/Documents/<id>/app-<version>/`, without `Update.exe`, so the app can't update itself; add `app-<version>/<name>.exe` as the companion.
- **.NET Framework per prefix** (`backend/dotnetSetup.go`): the companion window of a game checks whether its prefix has Microsoft's .NET Framework 4.7.1+ and can install 4.8 into it (see Troubleshooting).
- **Settings** (`backend/settingsManager.go`): global preferences are stored in `~/.config/Protonaut/settings.json` and edited from the gear icon in the header. Toggles cover automatic game detection, automatic companion launch, and "start on boot".
- **Start on boot** (`backend/autostart.go`): when enabled, writes an XDG autostart entry to `~/.config/autostart/protonaut.desktop`. For AppImage installs it records the real `$APPIMAGE` path and re-syncs it on every startup, so autostart keeps working even though the AppImage's filename changes with each version.
- **Updates** (`backend/updater.go`): checks the GitHub Releases API and compares the running version against the latest tag. AppImage installs can update in place from the app (via `appimageupdatetool`, delta download over zsync); package-manager installs (AUR) are pointed to the system updater instead. The install type is detected at runtime through `$APPIMAGE`, so a single build behaves correctly in both cases.
- **Display scaling** (`backend/displayInfo.go`): detects the current monitor and its fractional scale (via `kscreen-doctor --outputs` on KDE) and applies matching CSS zoom, keeping the UI crisp across multi-monitor / HiDPI setups.

## Features

- Real Steam library parsing with non-game filtering
- Locally managed favorites, shown first, independent of Steam's own collections
- Disk-cached cover art with automatic stale-image recovery
- Live detection of running Proton games via `/proc`
- Automatic companion tool launch tied to the detected running game
- Manual companion management (add/remove) per game, plus click-to-launch on demand
- Companion installer: runs a Windows setup you pick in a temporary prefix and copies the program to `~/Documents`, outside every game
- One-click .NET Framework 4.8 in a game's prefix, for WeMod, Wand and other .NET companions
- Settings page: toggle auto-detection, auto-launch, and start-on-boot
- In-app update check with one-click update for AppImage installs
- Multi-monitor DPI/fractional-scaling awareness

## Requirements

- Linux with Steam and Proton
- Go 1.23+
- Node.js (for the frontend)
- [Wails v2](https://wails.io) CLI
- [Protontricks](https://github.com/Matoking/protontricks) (optional, only needed to use companion auto-launch)

## Installation

### Arch Linux (AUR)

```bash
yay -S protonaut-git
```

### AppImage (any distro)

Download the AppImage from the [releases page](https://github.com/Eloreden/protonaut/releases) — the exact filename varies by version/architecture, referred to below as `<file>.AppImage`.

1. Move it wherever you want to keep it (e.g. `~/Applications/`) and open a terminal in that folder.
2. Make it executable — downloaded files never have the executable bit set, so a double-click in most file managers will just open/preview it instead of running it:
   ```bash
   chmod +x <file>.AppImage
   ```
3. Run it from the terminal (or double-click it afterwards, now that it's executable):
   ```bash
   ./<file>.AppImage
   ```

**Known permission/runtime issues and how to fix them:**

- **"Permission denied" when running `./<file>.AppImage`** — step 2 above was skipped, or the filesystem it's stored on was mounted `noexec` (some `/tmp` or removable-media mounts are). Re-run `chmod +x`, and if it still fails, move the file to your home directory and try again.
- **`dlopen(): error loading libfuse.so.2` / "cannot mount AppImage, please check your FUSE setup"** — AppImages mount themselves at runtime through FUSE2, but several current distros (Ubuntu 24.04+, Fedora, and Arch, which now ships FUSE3 by default) no longer install `fuse2`/`libfuse2` out of the box. Fix it either by installing the compatibility package (`sudo pacman -S fuse2` on Arch, `sudo apt install libfuse2t64` on Ubuntu, etc.), or by skipping FUSE entirely and running the AppImage in extract-and-run mode, which unpacks it to a temp folder and executes it directly instead of mounting it:
  ```bash
  ./<file>.AppImage --appimage-extract-and-run
  ```
- **Why AppImage instead of Flatpak** — Flatpak was evaluated and dropped: its sandbox blocks read access to `/proc/<pid>/environ` for processes outside the sandbox and prevents exec'ing `protontricks-launch` on the host, both of which are core to how Protonaut detects running games and launches companions. AppImage runs as a normal, unsandboxed user process, so it keeps full access to `/proc` and can invoke host binaries like `protontricks-launch` with no extra configuration needed.

### From source

```bash
git clone https://github.com/Eloreden/protonaut.git
cd protonaut
wails build -tags webkit2_41
```

The built binary is placed in `build/bin/`.

> **Note on the `webkit2_41` tag:** on Arch-based distros (and anywhere WebKitGTK 4.0 has been dropped) Wails must be told to link against `webkit2gtk-4.1`. Without `-tags webkit2_41` the link step fails with unresolved `Jxl*` symbols (WebKitGTK 4.0 pulls in an old `libjxl`), and with `wails dev` the process stays alive but the window never opens. The release pipeline and the AUR package already build with this tag.

## Updating

- **AppImage** — open Settings (gear icon) and use **Check** / **Update now**. Updating requires [AppImageUpdate](https://github.com/AppImage/AppImageUpdate) (bundled with AppImageLauncher); it downloads only the delta and replaces the file in place, so it works even though the filename changes between versions. Without it, the app shows the available version and links to the release.
- **AUR** — update through your package manager as usual (e.g. `yay -Syu` / Octopi). As a `-git` VCS package it always builds from the latest commit.

## Known issues with companions

### Wand (formerly WeMod) opens with a black window

**Symptom:** Wand starts, its window stays black or empty (sometimes the UI flashes for a moment), and nothing else happens.

**Cause:** a Wine bug, not a Protonaut one. Wand's UI ships two web fonts (the "Artex" headline font, weights 400 and 500) whose `name` table has a family name of `"."` and an *empty* subfamily name (nameID 2). When Chromium hands these fonts to DirectWrite, Wine's `DWrite.dll` dereferences a null string while reading the empty name and the renderer process dies with an access violation (`0xC0000005`), so the page is never painted.

- Fixed upstream in Wine **11.5** by [`8adc2570` "dwrite: Handle zero-length name strings"](https://gitlab.winehq.org/wine/wine/-/commit/8adc2570) ([WineHQ bug 59542](https://bugs.winehq.org/show_bug.cgi?id=59542)).
- Not present in Wine 11.0, which every Proton 11 build is based on. As of December 2026 Valve's `proton_11.0`, `experimental_11.0` and `bleeding-edge` Wine branches don't carry it either, nor do `proton-cachyos` 11.0 and GE-Proton 11.

**Workaround:** start Wand with Chromium's `--disable-remote-fonts` switch, so it never loads its bundled web fonts. The UI then uses fallback system fonts. Protonaut does this automatically for `Wand.exe` / `WeMod.exe` companions; by hand:

```bash
protontricks-launch --no-bwrap --appid <appid> <path-to-Wand>/Wand.exe --disable-remote-fonts
```

### Squirrel apps (Wand, …) and where to install them

Wand installs with Squirrel: `Update.exe` and a small `Wand.exe` launcher, plus the real app in `app-<version>\`. The launcher starts the real app and exits immediately, so Protonaut resolves the configured launcher to the newest `app-<version>\<name>.exe` and launches (and tracks) that one. This keeps working across Wand's own updates.

Wand doesn't have to live inside a game's prefix. Like HunterPie, it can sit in a regular folder (e.g. `~/Documenti/Wand`: install it with **+ Install companion**, or copy a prefix's `AppData/Local/Wand` there) and be paired with several games: Protonaut launches it inside each game's prefix. When Wand is outside a prefix, Protonaut also passes `--user-data-dir=<Wand folder>\UserData`, so login and settings are shared instead of living in `AppData\Roaming\Wand` of every prefix. Each game prefix still needs .NET Framework (see below), because Wand's helper process runs inside it.

### Wand 12.61+ can't load mods under Proton

**Symptom:** Wand opens and finds the game, but activating the mods shows "We're having trouble loading the mods into your game"; Wand's log has `InjectDll: Client integrity check failed`.

**Cause:** since 12.61, Wand's helper service (`WandAuxiliaryService.exe`) checks the client asking for an injection before every injection: the Authenticode signature of `Wand.exe`, the signature of the `version.dll` it loaded from `system32`, and Electron fuse / `app.asar` integrity data. Under Proton `system32\version.dll` is Wine's builtin DLL, which has no signature, so the check always fails, wherever Wand is installed. Replacing it with a Microsoft-signed `version.dll` makes the signature checks pass under Wine, but the injection is still refused, so another check also fails under Wine. As of December 2026 there is no fix that leaves Wand untouched; Protonaut does not patch Wand's checks. The older WeMod 11.x client doesn't have these checks.

### WeMod / Wand need .NET Framework 4.7.1+ in the game's prefix

Wand checks the version of `Microsoft.NET\Framework64\v4.0.30319\mscorlib.dll` at startup, and the helper process of both WeMod 11 and Wand (`*AuxiliaryService.exe`) is a .NET Framework program. Proton prefixes ship Wine Mono instead, so .NET Framework has to be installed into the **game's** prefix, because the companion runs there.

The companion window of a game (**+ Companion**) shows whether the prefix has .NET Framework 4.8 and, if not, an **Install .NET 4.8** button. With the game closed, Protonaut:

1. downloads the Microsoft installers (`ndp48-x86-x64-allos-enu.exe`, and `dotNetFx40_Full_x86_x64.exe` for its `mscoree.dll`), reusing the winetricks cache when the SHA-256 matches;
2. replaces the read-only symlinks in `windows\Microsoft.NET\Framework*\v4.0.30319` with copies (see below) and sets the prefix to Windows 7;
3. runs the 4.8 installer silently with the game's own Proton;
4. replaces Wine's builtin `mscoree.dll` with Microsoft's (64 and 32 bit), sets `mscoree=native` and `InstallRoot`, and puts the prefix back to Windows 10.

It needs `cabextract` and takes a couple of minutes. A prefix counts as ready when the registry reports .NET ≥ 4.7.1 (`Release` ≥ 461308) and `system32\mscoree.dll` is not Wine's builtin (Wine Mono also writes a `Release` value).

In Proton prefixes, `protontricks <appid> dotnet48` can fail with `FDICopy failed` / error `1603`: Proton creates some files under `windows\Microsoft.NET\Framework*\v4.0.30319` (`fusion.dll`, `diasymreader.dll`, `ngen.exe`) as symlinks into the read-only Proton install, and the .NET installer aborts when it can't overwrite them. Replacing those symlinks with regular copies before installing fixes it.

### `protontricks` fails with `--print-steam-runtime-library-paths`

Since a Steam client update in December 2026, `ubuntu12_32/steam-runtime/run.sh` is a stub that no longer supports `--print-steam-runtime-library-paths`. Protontricks 1.14.1 calls it for Proton builds that don't declare a runtime (`require_tool_appid` missing from `toolmanifest.vdf`, e.g. `proton-cachyos-native`) and crashes with `CalledProcessError ... returned non-zero exit status 2`. Protonaut detects these builds and adds `--no-runtime` automatically; by hand, pass `--no-runtime` to `protontricks` / `protontricks-launch`.

## Development

```bash
wails dev -tags webkit2_41
```

This runs the app with hot reload for the React frontend.

## Building

```bash
wails build -tags webkit2_41
```

## License

MIT — see [LICENSE](LICENSE).
