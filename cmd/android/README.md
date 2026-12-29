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
- Gio's install docs claim OpenJDK 1.8 is required. This machine builds
  end-to-end with JDK 27 (`javac` still accepts `-source 1.8`; d8/apksigner
  work). If a future build-tools ever breaks on it: `sudo pacman -S
  jdk8-openjdk` and point `JAVA_HOME` at it — gogio honors `JAVA_HOME`.
- Useful adb one-liners: `adb logcat` (app logs), `adb emu kill` (shut the
  emulator down), `emulator -avd android36 -wipe-data` (reset the AVD).