# Installer payload

The setup program carries the application binary inside itself. `go build`
embeds everything in this folder, so a checkout without `app.exe` still builds;
the wizard then reports that the setup package is incomplete instead of
installing nothing.

Build a complete setup program from the repository root:

```powershell
pwsh -File scripts/build-installer.ps1
```

The script builds the application, compresses it here as `app.exe.gz` at gzip
level 9, then compiles and embeds `cmd/installer`. It writes only local build
artifacts and does not create a release or tag. Do not commit `app.exe` or
`app.exe.gz`.
