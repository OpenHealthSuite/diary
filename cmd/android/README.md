# Android app (Gio)

`cmd/android` is the Gio-based mobile app target. This file documents the
toolchain installed on this machine and how the pieces fit together.

## Toolchain

| Piece | Version | Location | What it does |
|---|---|---|---|
| Go | 1.27.5 | system | Compiles the app. gogio cross-compiles it with `GOOS=android` |
| gogio | v0.10.3 | `~/go/bin/gogio` | Build orchestrator for Android/iOS targets |
| Android SDK | — | `~/Android/Sdk` (root of everything below, `ANDROID_HOME`) | |
| ├ platforms | android-36 | `platforms/android-36` | `android.jar`: the Java API surface Gio's Activity is compiled and linked against |
| ├ build-tools | 37.0.0 | `build-tools/37.0.0` | `aapt2` (resources), `d8` (dexer), `zipalign`, `apksigner` |
| ├ platform-tools | 37.0.3 | `platform-tools` | `adb`: install, launch, logcat |
| ├ NDK | r30 (30.0.16248370) | `ndk/30.0.16248370` | clang cross-toolchain that builds `libgio.so` per ABI |
| ├ emulator | 37.3.10 | `emulator` | Runs the AVD |
| └ system image | android-36 google_apis x86_64 | `system-images/android-36/...` | Guest OS for the AVD; provides OpenGL ES 3.1 (Gio requires GLES 3) |
| JDK | OpenJDK 27 (21 also installed) | system | `javac`/`keytool`/`java` for the build steps (see note below) |
| KVM | — | `/dev/kvm` | Hardware acceleration for the emulator |

AVD: **`android36`** — Pixel 8 profile, 1080x2400 @ 420dpi, x86_64, KVM-accelerated (boots in ~25 s).

Environment: `ANDROID_HOME` and PATH entries (adb, sdkmanager, emulator) are set in `~/.zshrc`.

## How a build hangs together

`gogio -target android` runs these steps against the Go module:

1. `go build -buildmode=c-shared` with `GOOS=android`, using the NDK's clang
   (`ndk/<ver>/toolchains/llvm/prebuilt/linux-x86_64/bin/<triple>-clang`)
   → `libgio.so`: the Go runtime, Gio, and this app as one native library, per ABI.
2. `javac` compiles Gio's Activity Java sources (`gioui.org/app/*.java`) against
   `android.jar` (`-source/-target 1.8`).
3. `d8` dexes the class files → `classes.dex`.
4. `aapt2` compiles resources and links them with the dex and native libs into an APK.
5. `zipalign` aligns the archive; `apksigner` signs it with the debug keystore
   (`~/.android/debug.keystore`, reused across builds so reinstalls work).

Result: a signed, installable `.apk`.

At runtime the APK's Activity loads `libgio.so`, which starts the Go program;
Gio renders through OpenGL ES 3 on the device/emulator GPU.

## Commands

```sh
make watchandroid   # gow watch loop; runs the app on the desktop for fast iteration
make emulator       # start the android36 AVD with a GUI
make buildandload   # build dist/android.apk (amd64) and install it on the running emulator
```

Manual equivalents:

```sh
rsvg-convert -w 512 -h 512 assets/ofd_logo.svg -o dist/appicon.png
gogio -target android -arch amd64 -appid com.openhealthsuite.diary -name Diary \
    -icon dist/appicon.png -o dist/android.apk github.com/openhealthsuite/diary/cmd/android
adb install -r dist/android.apk
adb shell monkey -p com.openhealthsuite.diary -c android.intent.category.LAUNCHER 1
emulator -avd android36
```

## Notes

- `-arch` takes **GOARCH** names: `amd64` (not "x86_64"), `arm64`, `arm`, `386`.
  `buildandload` targets `amd64` to match the local x86_64 emulator; use
  `-arch arm64` for physical devices, or drop `-arch` to build all ABIs (slower).
- The app ID is pinned to `com.openhealthsuite.diary` via `-appid` in the
  Makefile (`APP_ID ?= ...`, override as needed). Without it gogio derives a
  poor one (`com.github.android`) from the module path.
- The launcher name (`APP_NAME`, via gogio `-name`) and icon are set in the
  Makefile: the icon is rendered at build time from `assets/ofd_logo.svg`
  (`LOGO` variable) on a white background, padded into the central 2/3 of the
  canvas (adaptive-icon safe zone — launchers mask the outer third), and given
  to gogio `-icon`, which scales it into all mipmap densities incl. adaptive
  variants. Change the logo by replacing the SVG.
- The app screen no longer embeds `cmd/android/logo.png` (the splash was
  replaced by the real UI); the file stays only because `make android`
  regenerates it. Launcher icons come from `dist/appicon.png` (see above).
- The Android build links `github.com/mattn/go-sqlite3` (cgo) instead of
  `modernc.org/sqlite`. Android's app seccomp policy forbids the raw `lstat`
  syscall (nr 6) that modernc.org/libc issues on the code path Android builds,
  which SIGSYS-kills the process at startup. Driver choice lives behind build
  tags in `internal/storage/sqlite3/driver_android.go` / `driver_modernc.go`;
  server, tests and the desktop app stay on modernc.
- gogio compiles Gio's Activity Java from the module cache
  (`gioui.org@v0.10.3/app/GioView.java`). On Android 16, focusing an empty
  editor crashes the app there: `onCreateInputConnection` passes an empty
  snippet to `TextUtils.getCapsMode`, which does an unguarded `charAt`. The
  module-cache copy carries this local guard — reapply it after
  `go clean -modcache` or a Gio upgrade:

  ```java
  int selStart = editor.initialSelStart - snip.offset;
  if (selStart >= 0 && selStart < snip.snippet.length()) {
      editor.initialCapsMode = TextUtils.getCapsMode(snip.snippet, selStart, this.keyboardHint);
  }
  ```

  Worth an upstream issue at github.com/gioui/gio.
- Gio's install docs claim OpenJDK 1.8 is required. This machine builds
  end-to-end with JDK 27 (`javac` still accepts `-source 1.8`; d8/apksigner
  work). If a future build-tools ever breaks on it: `sudo pacman -S
  jdk8-openjdk` and point `JAVA_HOME` at it — gogio honors `JAVA_HOME`.
- The modal's Close row lives as the first child of the form's content flex,
  not in a dialog title bar: in Gio v0.10.3 a clickable nested in the dialog
  flex's own slot (flexed spacer, or record/replayed placement) never
  receives clicks, while plain children of the content flex always do. Keep
  that in mind before restructuring `widget/modal.go` / `screen/log_form.go`.
- Useful adb one-liners: `adb logcat` (app logs), `adb emu kill` (shut the
  emulator down), `emulator -avd android36 -wipe-data` (reset the AVD).

## Data export

The Config screen's Data Management card writes two files to the device's
Downloads folder: a CSV of all food logs (same format as the webapp's
`/logs/export`) and a consistent `VACUUM INTO` snapshot of `diary.sqlite`.
Desktop builds write the same two files into `dist/exports/` instead.

- The Android half is a Java helper (`cmd/android/app/export/ExportHelper.java`)
  compiled to `export_helper.jar` by `make androidhelper`, which the `android`
  target depends on; gogio dexes any `*.jar` sitting in an imported package
  directory. The Go side calls it over JNI (`sink_android.go`) through
  `gioapp.JavaVM()` / `gioapp.AppContext()`. App classes must be loaded via the
  Context's ClassLoader - a `FindClass` from an attached thread only sees
  system classes and fails with ClassNotFoundException.
- `make androidjavatests` runs JUnit tests for the pure naming logic; it
  downloads junit/hamcrest into `dist/testlibs` on first run.
- `tests/android/export_smoke.sh` pulls both files from `/sdcard/Download` and
  checks the CSV header and database integrity; run it after tapping both
  buttons on a booted emulator.
- MINSDK is 29: `MediaStore.Downloads` needs API 29.
- On Android, `main.go` points TMPDIR at the app data dir: Gio sets HOME/XDG_*
  but not TMPDIR, and `os.CreateTemp` would fail on-device without it.