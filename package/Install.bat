@echo off
setlocal
cd /d "%~dp0"
set "RD_DIR=%~dp0"
echo.
echo  Reachport Desk - install
echo  ========================
echo  Folder: %~dp0
echo.
echo "%~dp0" | find /i "\Temp\" >nul && (
  echo  [X] You are running this from inside the zip. Extract the whole zip first,
  echo      then run Install.bat from the extracted folder.
  goto :end
)
if not exist "ReachportDesk.exe" (
  echo  [X] ReachportDesk.exe is missing next to Install.bat.
  echo      Windows Security may have removed it. Open Windows Security, Virus and threat
  echo      protection, Protection history. If it is listed, choose Restore and Allow,
  echo      then extract the zip again and run Install.bat.
  goto :end
)

echo  [1/3] Unblocking the downloaded files ^(removes the "protected your PC" prompt^)...
powershell -NoProfile -ExecutionPolicy Bypass -Command "Get-ChildItem -LiteralPath $env:RD_DIR -File | Unblock-File" && (echo        done) || (echo        skipped, continuing)

echo  [2/3] Turning on start with Windows...
reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v ReachportDesk /t REG_SZ /d "\"%~dp0ReachportDesk.exe\" --autostart" /f >nul && (echo        done) || (echo        FAILED to write the startup entry)

echo  [3/3] Starting Reachport Desk...
taskkill /im ReachportDesk.exe /f >nul 2>&1
start "" /d "%~dp0" "%~dp0ReachportDesk.exe"
ping -n 6 127.0.0.1 >nul

tasklist /fi "imagename eq ReachportDesk.exe" 2>nul | find /i "ReachportDesk.exe" >nul && (
  echo        running. Your browser opened the control panel.
  echo.
  echo  Next: in the panel, paste your bot token from @BotFather, then open the bot
  echo        in Telegram and press Start. The panel shows a code to finish pairing.
) || (
  echo        NOT running.
  echo.
  echo  Likely causes:
  echo    - Windows Security or another antivirus blocked or removed ReachportDesk.exe:
  echo      Windows Security, Virus and threat protection, Protection history,
  echo      then Restore and Allow on device, and run Install.bat again.
  echo    - A "Windows protected your PC" box is waiting: click More info, Run anyway.
)

echo.
echo  --- last lines of reachport.log ---
if exist "reachport.log" (
  powershell -NoProfile -ExecutionPolicy Bypass -Command "Get-Content -LiteralPath (Join-Path $env:RD_DIR 'reachport.log') -Tail 8"
) else (
  echo  ^(no log yet: the program never started^)
)

:end
echo.
pause
