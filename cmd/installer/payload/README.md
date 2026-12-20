# Installer payload

The setup program embeds the compressed application binary (`app.exe.gz`) from
this folder. A checkout without `app.exe.gz` still compiles via `go build`; the
wizard then reports that the package is incomplete instead of installing
nothing.

Build a complete setup program from the repository root:

```powershell
pwsh -NoProfile -File scripts/build-installer.ps1
```

The script builds `Frthink.exe`, compresses it here as `app.exe.gz` (gzip level
9), and compiles `cmd/installer` into `dist/windows-amd64/FrthinkSetup.exe`. Do
not commit `app.exe` or `app.exe.gz`.
