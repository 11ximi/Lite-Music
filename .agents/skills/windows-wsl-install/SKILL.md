---
name: windows-wsl-install
description: >-
  Use this skill when the user asks to compile Lite Music for Windows from WSL2,
  output the installer to D:/tmp/YiXiMi, uninstall the local D:\LiteMusic copy, install
  the new build, verify checksums, and launch it.
---

# Windows Build & Local Reinstall from WSL2

## Key Pitfalls
- Always invoke Windows binaries (`powershell.exe`, `taskkill.exe`, `tasklist.exe`) via `/mnt/c/Windows/System32/...` with `< /dev/null` and `-InputFormat None` for PowerShell so WSL interop never hangs waiting on stdin.
- Preserve user data in `C:\Users\Administrator\AppData\Roaming\Lite Music` and `C:\Users\Administrator\AppData\Local\Lite Music`; only uninstall/replace `D:\LiteMusic` (and the legacy `D:\Lite` install if present).
- NSIS silent install requires `/D=D:\LiteMusic` as the **last** argument without quotes around the path.

## Steps

1. **Ensure MyGo's pinned NSIS 3.13 is cached** at `~/.cache/mygo/nsis-3.13/Bin/makensis.exe` (download `https://github.com/egoist/mygo/releases/download/nsis-3.13/nsis-3.13.zip` if missing and verify SHA-256 `ba63dffc4410ee89193e1cb5a41989991bd77c61068da17e3156d136b7b0b3d8`).
2. **Create a temporary `makensis` shim** in `<artifactDir>/scratch/bin/makensis` that rewrites quoted `/home/`, `/tmp/`, `/mnt/`, `/var/` paths inside `.nsi` files via `wslpath -w` and invokes `makensis.exe` with `stdin=subprocess.DEVNULL`.
3. **Build Windows executable and NSIS installer**:
   ```bash
   PATH="<shim-dir>:$PATH" go tool mygo build -platform windows/amd64
   ```
4. **Copy installer to `D:/tmp/YiXiMi/LiteMusic.exe`**:
   ```bash
   cp -f build/windows-amd64/lite-music-setup-*.exe /mnt/d/tmp/YiXiMi/LiteMusic.exe
   ```
5. **Stop running LiteMusic and silently uninstall old `D:\LiteMusic`**:
   ```bash
   /mnt/c/Windows/System32/taskkill.exe /IM LiteMusic.exe /F /T < /dev/null 2>&1 || true
   if [ -f /mnt/d/LiteMusic/Uninstall.exe ]; then
     /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -InputFormat None -Command '
       Start-Process -FilePath "D:\LiteMusic\Uninstall.exe" -ArgumentList "/S" -Wait
     ' < /dev/null
     for i in $(seq 1 30); do
       [ ! -e /mnt/d/LiteMusic/LiteMusic.exe ] && break
       sleep 0.5
     done
   fi
   [ -d /mnt/d/LiteMusic ] && rm -rf /mnt/d/LiteMusic
   ```
   If replacing an older install from before the rename, uninstall the legacy `D:\Lite\Lite.exe` copy too; its old `%APPDATA%\Lite` / `%LOCALAPPDATA%\Lite` data is intentionally not migrated.
6. **Install new build silently to `D:\LiteMusic`**:
   ```bash
   /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -InputFormat None -Command '
     $p = Start-Process -FilePath "D:\tmp\YiXiMi\LiteMusic.exe" -ArgumentList "/S /D=D:\LiteMusic" -Wait -PassThru
     exit $p.ExitCode
   ' < /dev/null
   ```
7. **Verify checksums and launch**:
   - Confirm `sha256sum build/windows-amd64/LiteMusic.exe /mnt/d/LiteMusic/LiteMusic.exe` and `sha256sum build/windows-amd64/lite-music-setup-*.exe /mnt/d/tmp/YiXiMi/LiteMusic.exe` match.
   - Launch detached:
     ```bash
     /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -InputFormat None -Command '
       Start-Process -FilePath "D:\LiteMusic\LiteMusic.exe" -WorkingDirectory "D:\LiteMusic"
       Start-Sleep -Seconds 2
       Get-Process -Name "LiteMusic" -ErrorAction SilentlyContinue | Select-Object Id, Path
     ' < /dev/null
     ```
