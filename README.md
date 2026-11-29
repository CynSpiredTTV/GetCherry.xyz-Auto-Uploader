# Cherry app

A small Windows program that watches KovaaK's stats folder and sends each new Viscose Benchmark run to [Cherry](https://getcherry.xyz).

This is an unsigned beta (0.1.0).

## Using it

1. Download the zip from this repository's **Releases** and unpack it.
2. On getcherry.xyz, open **Settings > Cherry app** and click **Create key**.
3. Start `Cherry.exe`, paste the key and check the stats folder it found.

Windows SmartScreen may say "Windows protected your PC": click **More info**, then **Run anyway**.

Only runs finished while the app is open and not paused are sent. There is no import of old runs. Runs are sent as they happen, or held until you press a shortcut (default Ctrl+Alt+C). Runs that can't be sent are queued and sent later.

## What it touches

- Reads KovaaK's stats folder. It never writes or deletes there.
- Reads the registry to find Steam.
- Sends runs only to the configured server, over HTTPS.
- Keeps the app key in Windows Credential Manager, and settings, queue and log in `%APPDATA%\Cherry`.
- Writes to the startup list only if you tick **Start with Windows**.
- No admin rights, telemetry or auto-update. The shortcut uses `RegisterHotKey`, not a keyboard hook.

## Building

Needs Windows, Go 1.26 or newer, Node 22.13 or newer and the [Wails v2](https://wails.io) CLI.

```powershell
wails build -clean -trimpath -ldflags "-s -w -X main.version=0.1.0" -webview2 download -o Cherry.exe
```

The program is `build\bin\Cherry.exe`. The release zip holds it together with `release\README.txt`. `wails dev` gives a live-reloading window.

```powershell
go test ./...
```

On a fresh clone, build once before testing: the tests need `frontend/dist`.

## Developing

- `go run ./cmd/fakerun -dir <folder> -scenario "Smoothsphere Viscose" -score 3412.5` writes a fake run.
- `go run ./cmd/gensounds` and `go run ./cmd/genicon` regenerate the sounds and `build/appicon.png`.
- Set `CHERRY_DATA_DIR` to run a test copy with its own settings, log, queue and credential.
- Start with `--dev` to allow a plain `http://` server on your network.
- Test against your own copy of the site, not the live one.
- Real stats files placed in `testdata/kovaak/` are parsed by the tests. That folder is ignored by git.

| Folder | Contents |
|---|---|
| `internal/kovaak`, `internal/steam`, `internal/watch` | reading stats files, finding the folder, spotting new runs |
| `internal/api`, `internal/queue` | the server API and the offline queue |
| `internal/core` | what happens to each run, and what the window shows |
| `internal/config`, `internal/secret`, `internal/logx` | settings, key storage, log |
| `internal/notify`, `internal/hotkey`, `internal/autostart` | sounds and toasts, shortcut, start with Windows |
| `frontend` | the window (plain HTML, CSS and JavaScript) |

## Design notes

- Each server address has its own saved key and queue, so neither reaches a different server.
- Queued runs remember their account and are dropped if a different account connects.
- Redirects are never followed.
- Toasts call the Windows Runtime directly. The toast library contains a PowerShell fallback that the app never uses.
- The window position is restored on the monitor the window opens on.
- If the exe is moved after ticking **Start with Windows**, untick it and tick it again.

## Fonts

IBM Plex Sans and Bricolage Grotesque are under the SIL Open Font License; see `frontend/public/fonts`.
