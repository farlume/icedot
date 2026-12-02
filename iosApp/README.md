# Icedot iOS Host

The shared Compose Multiplatform UI compiles into the static framework `IcedotApp`; this directory provides a thin Swift/UIKit host app.

## Setup & Run

Requires macOS, Xcode, JDK 17+, and [XcodeGen](https://github.com/yonaskolb/XcodeGen):

```bash
cd iosApp
xcodegen generate        # generates Icedot.xcodeproj (git-ignored)
open Icedot.xcodeproj    # run on simulator or device; pre-build runs Gradle automatically
```

## Server URL Configuration

- Default fallback: `http://127.0.0.1:8081` (ideal for iOS Simulator against a local `ice-server`).
- Override via environment variable:
  - In Xcode Scheme **Run → Arguments → Environment Variables**, set `ICEDOT_SERVER_URL=https://your-domain.com`, or
  - Pass `ICEDOT_SERVER_URL=https://your-domain.com` as an Xcode build setting (mapped into `Icedot-Info.plist` key `IcedotServerURL`).
- Users can also change the server URL anytime at the bottom of the in-app login screen.

## Notes

- Running on a physical iOS device requires selecting your own Development Team for target `Icedot` in Xcode.
- For remote access on real devices, serve `ice-server` over HTTPS (Caddy / Cloudflare Tunnel / Tailscale). Note that `.dev` domains are HSTS-preloaded on iOS and always require HTTPS.
- Session tokens are stored securely in **iOS Keychain** (`kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly`) with automatic migration from legacy `NSUserDefaults`.
