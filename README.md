# Protonaut

> **Optimized for WeMod 11.6.**

A dashboard for your Steam/Proton games on Linux, built with [Wails](https://wails.io) (Go + React).

Protonaut doesn't launch your games, Steam does. It detects the running Proton game and starts the Windows programs you use with it alongside: trainers, mod managers, overlays like HunterPie.

## Features

- List of installed games, read from Steam's files (no API, no internet), with cover art and favorites.
- Detects the running Proton game.
- **Install companion**: installs a Windows program in `~/Documents/<name>`, outside every game.
  1. Press **+ Install companion** in the header.
  2. Pick the setup `.exe` or a Squirrel package `.nupkg` (e.g. `WeMod-11.6.0-full.nupkg`).
  3. With an `.exe` the setup opens: complete it as on Windows. If the program starts by itself at the end, close it. A `.nupkg` is just extracted.
  4. Protonaut shows the folder it created and the `.exe` files to pair with your games.
- **Pair a companion**: Protonaut starts companions in the game's prefix when the game starts, or with a click on its tile.
  1. On the game's tile press **+ Companion**.
  2. Press **+ Add exe** and pick the `.exe` (for a program installed with Protonaut, the one shown at the end of the installation).
  3. If the companion needs .NET Framework (like WeMod), press **Install .NET 4.8** in the same window, with the game closed.
- Start on boot, in-app updates (AppImage), English and Italian interface.

## Installation

**Arch Linux (AUR)**

```bash
yay -S protonaut-git
```

**AppImage**: download it from the [releases](https://github.com/Eloreden/protonaut/releases), make it executable (`chmod +x`) and run it. If `libfuse.so.2` is missing, install `fuse2` or run it with `--appimage-extract-and-run`.

[Protontricks](https://github.com/Matoking/protontricks) is needed to launch companions; `cabextract` to install .NET.

## Known issues

- **Wand is not supported**: under Proton it can't load mods because of its anti-tampering checks. Use WeMod 11.6.
- **WeMod with a black window**: a font bug in Wine 11.0. Protonaut adds `--disable-remote-fonts` automatically.
- **`protontricks` fails with `--print-steam-runtime-library-paths`**: Proton builds without a runtime need `--no-runtime`, which Protonaut adds automatically.

## Building

```bash
wails build -tags webkit2_41
```

On Arch the `webkit2_41` tag is required. For development: `wails dev -tags webkit2_41`.

## License

MIT, see [LICENSE](LICENSE).
