<p align="center">
  <img src="frontend/public/img/cherry.svg" width="96" alt="">
</p>

<h1 align="center">Cherry app</h1>

<p align="center">
  <b>Play your run. It logs itself.</b><br>
  A small Windows app that sends your KovaaK's Viscose Benchmark scores to <a href="https://getcherry.xyz">Cherry</a>, so you never type one in again.
</p>

<p align="center">
  <img src="docs/main.jpg" width="260" alt="Main window: watching for new runs, today's progress and this session's scores">
  <img src="docs/settings.jpg" width="260" alt="Settings: app key, stats folder, sending mode, sounds and notifications">
  <img src="docs/connect.jpg" width="260" alt="First run: paste your app key to connect">
</p>

<p align="center"><sub>Screenshots use made-up sample data.</sub></p>

> **Beta (0.1.0).** It passes its tests and has sent fake runs to a local copy of the site. It has not yet been tried with real KovaaK's runs or the live site.

## What it does

KovaaK's writes a small file every time you finish a run. Cherry app spots it, reads the scenario and score, and files it into today's plan on Cherry.

- **Hands off.** Runs are sent the moment they happen, with a short sound so you know without alt-tabbing.
- **Or hands on.** Hold runs and send only the ones you want with a shortcut (default `Ctrl+Alt+C`).
- **Only Viscose.** Your other scenarios are ignored.
- **Only new runs.** Nothing from before you opened it, or from while it was paused, is ever sent.
- **Survives bad internet.** Runs queue up, even across restarts, and go when Cherry is back.
- **Take it back.** Undo a run from the app.
- **Your day, your call.** Send to today or yesterday, point the next run at a different task, or start a new day after a late session.
- **Finds KovaaK's itself.** Any Steam library, or pick the folder by hand.

## Download

1. Get `Cherry-0.1.0.zip` from the [Releases page](../../releases) and unpack it anywhere.
2. Sign in on [getcherry.xyz](https://getcherry.xyz), open **Settings > Cherry app** and click **Create key**. Copy it (it is shown once).
3. Run `Cherry.exe`, paste the key and confirm the stats folder.
4. Leave it open or minimised and go play.

Needs Windows 10 (1903 or newer) or Windows 11, 64-bit. If Microsoft's WebView2 runtime is missing (rare), the app offers to download and install it.

**Windows SmartScreen** will likely say "Windows protected your PC", because the exe is not code signed. Click **More info**, then **Run anyway**.

To check your download, compare this with the line for the zip in `SHA256SUMS.txt` on the same release:

```powershell
Get-FileHash .\Cherry-0.1.0.zip -Algorithm SHA256
```

## Why trust me?

**You shouldn't.** I'm an unsigned exe from the internet asking you to paste a key into me. That is exactly what a dodgy program would say, right before saying "trust me".

So don't. **Build it yourself**, or **have an AI look at the code**. (Full disclosure: an AI helped write it, so maybe ask a different one. No marking your own homework.)

Here is what you, or your robot auditor, should find:

| It does | It doesn't |
|---|---|
| Read KovaaK's stats folder | Write or delete anything there |
| Send runs to the server you set, over HTTPS (plain HTTP only for local development) | Send telemetry or analytics, or update itself |
| Keep your key in Windows Credential Manager | Put the key in a file or the log |
| Register one shortcut with `RegisterHotKey`, in shortcut mode only | Hook your keyboard or see other keystrokes |
| Read the registry to find Steam | Ask for admin rights |
| Read your clipboard when you click **Paste** | Touch the game: no memory reading, no injection |
| Keep settings, queue and log in `%APPDATA%\Cherry` | Run PowerShell (the toast library contains a fallback that would, which the app never calls) |

It also registers its name with Windows so notifications can say "Cherry", and adds itself to your startup list only if you tick **Start with Windows**.

A prompt to get your AI started:

```text
Review this repository as if you suspect it is malware. List everything it reads, writes and
sends over the network, where the app key goes, and anything that does not match the README.
```

## Build it yourself

Install the tools (open a new PowerShell window afterwards):

```powershell
winget install --id GoLang.Go -e
```

```powershell
winget install --id OpenJS.NodeJS.LTS -e
```

```powershell
winget install --id Git.Git -e
```

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@latest
```

You need Go 1.26 or newer and Node 22.13 or newer. Then download this repository (**Code > Download ZIP**, or clone it), open PowerShell in its folder and run:

```powershell
wails build -clean -trimpath -ldflags "-s -w -X main.version=0.1.0" -webview2 download -o Cherry.exe
```

Your very own `Cherry.exe` is in `build\bin`. Its checksum will not necessarily match the released one.

To run the tests (build once first, they need `frontend/dist`):

```powershell
go test ./...
```

## Hacking on it

Go and [Wails](https://wails.io), with plain HTML, CSS and JavaScript for the window.

| Folder | What lives there |
|---|---|
| `internal/kovaak`, `internal/steam`, `internal/watch` | Reading stats files, finding the folder, spotting new runs |
| `internal/api`, `internal/queue` | The server API and the offline queue |
| `internal/core` | What happens to each run, and what the window shows |
| `internal/config`, `internal/secret`, `internal/logx` | Settings, key storage, logging |
| `internal/notify`, `internal/hotkey`, `internal/autostart` | Sounds and toasts, shortcut, start with Windows |
| `frontend` | The window |

- `wails dev` gives a live-reloading window.
- `go run ./cmd/fakerun -dir <folder> -scenario "Smoothsphere Viscose" -score 3412.5` writes a fake run, so you can test without playing.
- `go run ./cmd/gensounds` and `go run ./cmd/genicon` regenerate the sounds and the icon.
- Set `CHERRY_DATA_DIR` to run a test copy with its own settings, queue and key.
- Start with `--dev` to allow a plain `http://` server on your network.
- Please test against your own copy of the site, not the live one.

Each server address has its own saved key and queue, queued runs are only sent as the account that played them, and redirects are never followed.

## Credits

IBM Plex Sans and Bricolage Grotesque, under the SIL Open Font License (see `frontend/public/fonts`).
