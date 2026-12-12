# Installer payload

The setup program carries the application binary inside itself. `go build`
embeds everything in this folder, so a checkout without `app.exe` still builds;
the wizard then reports that the setup package is incomplete instead of
installing nothing.

Build a complete setup program with `scripts/build-installer.ps1`, which builds
the application, compresses it here as `app.exe.gz`, and then compiles
`cmd/installer`. Do not commit `app.exe` or `app.exe.gz`.
