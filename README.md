[![](https://shields.kaki87.net/badge/github.com-main-blue?style=flat&logo=github)](https://github.com/VibedByKaKi/keeweb-fyne)
[![](https://shields.kaki87.net/github/stars/VibedByKaKi/keeweb-fyne)](https://github.com/VibedByKaKi/keeweb-fyne)

[![](https://shields.kaki87.net/badge/git.kaki87.net-mirror-green?style=flat&logo=forgejo)](https://git.kaki87.net/VibedByKaKi/keeweb-fyne)
[![](https://shields.kaki87.net/gitea/stars/VibedByKaKi/keeweb-fyne?gitea_url=https%3A%2F%2Fgit.kaki87.net&logo=forgejo)](https://git.kaki87.net/VibedByKaKi/keeweb-fyne)

# VibedByKaKi/keeweb-fyne

A clone of [KeeWeb](https://github.com/keeweb/keeweb) written in Go with [Fyne](https://github.com/fyne-io/fyne). It opens and saves KeePass (kdbx 3 and 4) databases and has the KeeWeb layout: the menu, the entry list, the entry details and the footer. Below 620 px it switches to one pane at a time, like KeeWeb on a phone. The styling is the default Fyne theme.

## Download

| [![](.github/assets/get-it-on-github.png)](https://github.com/VibedByKaKi/keeweb-fyne/releases/tag/latest) | [![](.github/assets/badge_obtainium.png)](https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%20%22dev.kaki.keeweb%22%2C%20%22url%22%3A%20%22https%3A%2F%2Fgithub.com%2FVibedByKaKi%2Fkeeweb-fyne%22%2C%20%22author%22%3A%20%22VibedByKaKi%22%2C%20%22name%22%3A%20%22KeeWeb%22%2C%20%22preferredApkIndex%22%3A%200%2C%20%22additionalSettings%22%3A%20%22%7B%5C%22includePrereleases%5C%22%3A%20true%2C%20%5C%22fallbackToOlderReleases%5C%22%3A%20true%2C%20%5C%22apkFilterRegEx%5C%22%3A%20%5C%22.%2A%5C%5C%5C%5C.apk%24%5C%22%2C%20%5C%22releaseTitleAsVersion%5C%22%3A%20true%7D%22%7D) |
| --- | --- |

The latest build from `main` is on the [`latest` prerelease](https://github.com/VibedByKaKi/keeweb-fyne/releases/tag/latest).

| Platform | Download |
| --- | --- |
| Linux, AppImage | [keeweb-linux-x86_64.AppImage](https://github.com/VibedByKaKi/keeweb-fyne/releases/download/latest/keeweb-linux-x86_64.AppImage) |
| Linux, DEB | [keeweb-linux-amd64.deb](https://github.com/VibedByKaKi/keeweb-fyne/releases/download/latest/keeweb-linux-amd64.deb) |
| Android | [keeweb.apk](https://github.com/VibedByKaKi/keeweb-fyne/releases/download/latest/keeweb.apk) |
| macOS, universal | [keeweb-macos-universal.dmg](https://github.com/VibedByKaKi/keeweb-fyne/releases/download/latest/keeweb-macos-universal.dmg) |
| Web | [vibedbykaki.github.io/keeweb-fyne](https://vibedbykaki.github.io/keeweb-fyne/) |

The AppImage needs glibc 2.39 or newer and FUSE. Run `chmod +x` on it after downloading. The macOS app is ad-hoc signed and not notarized, so Gatekeeper warns on first launch. The APK is signed with the Soul2 Browser release key and has the package ID `dev.kaki.keeweb`.

## What this app does

- **Open screen.** Open, New, Demo and More icons, a password field, a key file picker and the last opened files.
- **Menu.** All Items, Colors, Tags, the group tree and Trash, with the group actions behind the cog.
- **List.** Search with the advanced options, add an entry, sort, and the expired state.
- **Details.** Click a field name to copy it and a value to edit it. Password generator, custom fields, tags, expiry date, color, icon, attachments, history and delete.
- **Footer.** Open files with a modified mark, Open / New, help, settings, generator and lock.
- **Files.** Reads and writes kdbx, keeps history and unknown data of the entries, and saves with `Ctrl+S`.

- **WebDAV.** More, WebDAV opens a file from a server, and the file menu has Sync and Save to WebDAV. The revision is the `Last-Modified` and `ETag` of the file, saves go through a temporary file and a `MOVE` like in KeeWeb, and a save that finds a newer file merges it first. The newer edit of an entry wins, entries added on either side are kept, and deletions are applied. Open files pull the changes of other copies every 30 seconds.
- **Themes.** Settings, General has the twelve KeeWeb themes (Dark, Light, Dark blue, Light blue, Dark brown, Light brown, Terminal, Terminal light, High contrast, Dark contrast, Solarized dark, Solarized light) next to the Fyne default. `TestThemesMatchKeeWeb` compares their colors with the CSS variables that app.keeweb.info computes for each theme.
- **Keyboard.** The KeeWeb shortcuts work, listed under Settings, Shortcuts. In the web build `Alt+L` locks the file, and the browser keeps Ctrl+R, Ctrl+Shift+I and the other shortcuts the app does not use. Home, End and Enter work in every input.
- **Phones.** Cursor movement, selection, cut, copy, paste and the arrow, Home and End keys work with the keyboards that have them, such as FUTO Keyboard, FlorisBoard and HeliBoard. Fyne drops these keys on Android, so the Android build patches its driver (`scripts/patch-fyne.py`).
- **Errors.** Error dialogs stay until closed and their text can be selected and copied.
- **One-time codes.** An entry with an `otp` field shows its current code.

Not implemented: other cloud storages, plugins, auto-type and YubiKey. Without a KeeWeb theme the styling is the Fyne default.

## Compared with KeeWeb

Left, KeeWeb at app.keeweb.info. Right, this app, drawn offscreen by the `TestScreenshots` test in CI. Both show the demo database with the first entry selected.

| KeeWeb | keeweb-fyne |
| --- | --- |
| ![KeeWeb on a desktop](.github/assets/keeweb-desktop.png) | ![keeweb-fyne on a desktop](.github/assets/fyne-desktop.png) |
| ![KeeWeb on a phone](.github/assets/keeweb-mobile.png) | ![keeweb-fyne on a phone](.github/assets/fyne-mobile.png) |

The pane widths, row heights and the 620 px breakpoint come from the KeeWeb stylesheet. Colors, fonts and icon shapes come from Fyne, so they differ on purpose. The CI run publishes all screenshots in the `ui-screenshots` artifact, in dark and light, for desktop and phone sizes.

### Layout check

`layout_test.go` compares the pane rectangles with `getBoundingClientRect` values measured on app.keeweb.info, and CI fails when they drift. At 1280 by 800 with the demo open, both have the menu at x 0 and 180 wide, the list at x 181 and 300 wide, the details at x 482 and 798 wide, the footer at y 753 and 47 high, a 48 high list row and a 33 high menu row. At 412 by 915 both show one pane at a time with a 55 high footer. The web build exports the same numbers as `window.keewebLayout()`, and they were read in the T3 Code embedded browser at both sizes.

## Build

CI builds every target. Do not build on the development machine.

    go test ./...
    go build .

The CI jobs in `.github/workflows/build.yml` run `go vet`, `go test`, then build:

- **WebDAV tests.** The Linux job starts the `bytemark/webdav` container. `TestWebDAVTwoCopies` and `TestWebDAVTwoApps` open one file from two copies and two app instances, change it in both, and check that every change arrives.
- **Linux.** `go build`, then `scripts/deb.sh` for the DEB and `scripts/appimage.py` for a self-contained AppImage. CI starts the AppImage in a container that has only the graphics drivers.
- **Android.** `fyne package -os android` for all ABIs, then `apksigner` with the release key from the repository secrets `KEYSTORE_BASE64`, `KEYSTORE_PASSWORD`, `KEY_PASSWORD` and `KEY_ALIAS`.
- **macOS.** `go build` for arm64 and amd64, `lipo` into one binary, `fyne package -os darwin` and `hdiutil` for the DMG.
- **Web.** `fyne package -os wasm`, deployed to GitHub Pages.

On `main`, the `latest` release is replaced with the new files.

## License

MIT. See `LICENSE`.
