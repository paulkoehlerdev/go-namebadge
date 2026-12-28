# go-namebadge

Edit and program a 44×11 S1144 USB LED badge (0416:5020). The editor and profile commands work offline.

## Quick start

Build with Go 1.23 or later and a C compiler for go-hid.

```sh
go build -o go-namebadge .
./go-namebadge profile import examples/new-year.yaml
./go-namebadge edit new-year
```

Run `./go-namebadge` to reopen the last editor profile. Press **n** to name a new profile, **e** to enter text, **Enter** to accept and **s** to save. **p** asks for confirmation before writing the entire profile to the first matching badge. Unused slots will be cleared.

| Keys | Action |
| --- | --- |
| ↑ ↓ / J K | Select / move slot |
| e / Ctrl+U / Enter / Esc | Edit / erase input / accept / cancel |
| ← → / − + | Cycle effect / change speed |
| b / f / a / Delete | Blink / border / cycle built-in animation / clear slot |
| [ ] | Change raw brightness byte |
| n / l / d / r / x | New / load / duplicate / rename / delete profile |
| s / p / ? / q | Save / program / help / quit |

An asterisk marks unsaved edits. Save or duplicate before switching profiles. The preview uses the badge font and approximates effect playback. Connection status is checked on startup. Programming opens the device again.

## Scripts

```sh
./go-namebadge profile new conference
./go-namebadge profile set conference --slot 1 --text 'Hello World!' --effect left --speed 6
./go-namebadge profile set conference --slot 2 --text 'Paul' --effect freeze --blink
./go-namebadge profile list
./go-namebadge preview conference
./go-namebadge profile export conference conference.yaml
```

Preview prints a static frame per slot. Use `--blink=false` or `--border=false` to disable flags and `--text ''` to clear a slot. Import and export refuse to overwrite existing files.

Each of these commands **immediately replaces the badge contents**.

```sh
./go-namebadge send conference
./go-namebadge send --file conference.yaml
./go-namebadge send --text 'Hello!'
```

## YAML profiles

Viper loads YAML from the OS user configuration directory under `go-namebadge/profiles/` (on macOS, `~/Library/Application Support/go-namebadge/profiles/`). Saving rewrites the YAML, including formatting and comments.

```yaml
name: conference
brightness: 0
messages:
  - slot: 1
    text: "Hello World!"
    effect: left
    speed: 6
    blink: false
    border: false
  - slot: 2
    animation: rocket
```

Use slots 1–8 once each. Choose text or an animation (rocket or explosion). Text defaults to left at speed 4. Rocket defaults to right at 5 and explosion to animation at 4. Speeds are 1–8, with 0 selecting the default. Effects are left, right, up, down, freeze, animation, snow, volume and laser. Brightness is a raw byte (0–255). The complete packet must fit in 8192 bytes. Unsupported font characters produce an error.

## Hardware and backups

`device info` reads the HID report descriptor. No verified command for retrieving stored S1144 messages was found. `device read --save backup` reports this limitation and creates no file. After a successful USB write, the app saves a local copy in `go-namebadge/last-sent.yaml` beside the profiles directory. This records what this computer sent and cannot confirm the badge's current state.

Run `go test ./...` and `go vet ./...` without a connected badge.
