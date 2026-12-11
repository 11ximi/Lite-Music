---
name: windows-wsl-install
description: >-
  Use this skill when the user asks to compile Lite-Music for Windows from WSL2,
  output the installer to D:/tmp/YiXiMi, uninstall the local D:\Lite copy, install
  the new build, verify checksums, and launch it.
---

# Windows Build & Local Reinstall from WSL2

## Key Pitfalls
- Always invoke Windows binaries (`powershell.exe`, `taskkill.exe`, `tasklist.exe`) via `/mnt/c/Windows/System32/...` with `< /dev/null` and `-InputFormat None` for PowerShell so WSL interop never hangs waiting on stdin.
- Preserve user data in `C:\Users\Administrator\AppData\Roaming\Lite` and `C:\Users\Administrator\AppData\Local\Lite`; only uninstall/replace `D:\Lite`.
- NSIS silent install requires `/D=D:\Lite` as the **last** argument without quotes around the path.

## Steps

1. **Ensure MyGo's pinned NSIS 3.13 is cached** at `~/.cache/mygo/nsis-3.13/Bin/makensis.exe` (download `https://github.com/egoist/mygo/releases/download/nsis-3.13/nsis-3.13.zip` if missing and verify SHA-256 `ba63dffc4410ee89193e1cb5a41989991bd77c61068da17e3156d136b7b0b3d8`).
2. **Create a temporary `makensis` shim** in `<artifactDir>/scratch/bin/makensis` that rewrites quoted `/home/`, `/tmp/`, `/mnt/`, `/var/` paths inside `.nsi` files via `wslpath -w` and invokes `makensis.exe` with `stdin=subprocess.DEVNULL`.
3. **Build Windows executable and NSIS installer**:
   ```bash
   PATH="<shim-dir>:$PATH" go tool mygo build -platform windows/amd64
   ```
4. **Copy installer to `D:/tmp/YiXiMi/Lite.exe`**:
   ```bash
   cp -f build/windows-amd64/lite-music-setup-*.exe /mnt/d/tmp/YiXiMi/Lite.exe
   ```
5. **Stop running Lite and silently uninstall old `D:\Lite`**:
   ```bash
   /mnt/c/Windows/System32/taskkill.exe /IM Lite.exe /F /T < /dev/null 2>&1 || true
   if [ -f /mnt/d/Lite/Uninstall.exe ]; then
     /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -InputFormat None -Command '
       Start-Process -FilePath "D:\Lite\Uninstall.exe" -ArgumentList "/S" -Wait
     ' < /dev/null
     for i in $(seq 1 30); do
       [ ! -e /mnt/d/Lite/Lite.exe ] && break
       sleep 0.5
     done
   fi
   [ -d /mnt/d/Lite ] && rm -rf /mnt/d/Lite
   ```
6. **Install new build silently to `D:\Lite`**:
   ```bash
   /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -InputFormat None -Command '
     $p = Start-Process -FilePath "D:\tmp\YiXiMi\Lite.exe" -ArgumentList "/S /D=D:\Lite" -Wait -PassThru
     exit $p.ExitCode
   ' < /dev/null
   ```
7. **Verify checksums and launch**:
   - Confirm `sha256sum build/windows-amd64/Lite.exe /mnt/d/Lite/Lite.exe` and `sha256sum build/windows-amd64/lite-music-setup-*.exe /mnt/d/tmp/YiXiMi/Lite.exe` match.
   - Launch detached:
     ```bash
     /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -InputFormat None -Command '
       Start-Process -FilePath "D:\Lite\Lite.exe" -WorkingDirectory "D:\Lite"
       Start-Sleep -Seconds 2
       Get-Process -Name "Lite" -ErrorAction SilentlyContinue | Select-Object Id, Path
     ' < /dev/null
     ```
