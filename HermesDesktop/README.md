# Orvio AI — Windows Desktop App (`HermesDesktop`)

Standalone native Windows desktop wrapper for **Orvio AI (Hermes Agent)** powered by Microsoft Edge WebView2 (`go-webview2`).

## Highlights

- **Native Window (No External Browser):** Opens directly in an embedded WebView2 desktop window with no console window (`-H=windowsgui`).
- **Self-Contained Backend:** Automatically starts the local Go server on an available localhost port and shuts down cleanly when the window closes.
- **Embedded Assets & Icon:** The bilingual web dashboard (`EN / AR`), logo, and Windows application manifest are embedded directly in the executable.
- **Voice & PDF Support:** Drop `ffmpeg.exe` alongside the executable to enable WhatsApp voice note transcoding (`.ogg` Opus), and Python ReportLab/arabic-reshaper dependencies for RTL PDF report exports.

## Build from Source

From the repository root on Windows:

```powershell
# (Optional) Regenerate Windows icon & manifest resource file
rsrc -manifest cmd/hermes-desktop/manifest.xml -ico cmd/hermes-desktop/hermes.ico -o cmd/hermes-desktop/rsrc_windows.syso

# Build GUI executable without a console window
go build -ldflags="-H=windowsgui" -o HermesDesktop/Hermes.exe ./cmd/hermes-desktop
```

## Portable Deployment

- Copy the `HermesDesktop` folder (containing `Hermes.exe` and optional `ffmpeg.exe`) to another Windows 10/11 machine with Microsoft Edge WebView2 Runtime installed.
- To start fresh for a new environment, remove `hermes_data.db` and `hermes_whatsapp.db` before launching.
- Set `ORVIO_ADMIN_PASSWORD` before the first launch to customize the initial `admin` account password.
