; Reachport Desk — the setup program.
;
; Builds the single download: ReachportDesk-Setup-<version>.exe. It installs for
; the person who runs it (no administrator prompt, no Program Files), puts the
; program in the Start Menu and in Apps & features, and offers a desktop
; shortcut and start-with-Windows. Uninstalling removes all of that and keeps
; the settings unless the person asks for them to go too.
;
; Build: makensis -DVERSION=2.2.0 -DEXE=..\dist\ReachportDesk.exe installer.nsi

Unicode true
SetCompressor /SOLID lzma
SetCompressorDictSize 64

!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "LogicLib.nsh"

!define APPNAME "Reachport Desk"
!define PUBLISHER "Lumiocraft"
!define EXENAME "ReachportDesk.exe"
!define REGKEY "Software\Lumiocraft\ReachportDesk"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\ReachportDesk"
!define RUNKEY "Software\Microsoft\Windows\CurrentVersion\Run"
!define WEBVIEW2_CLIENT "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

!ifndef VERSION
  !define VERSION "0.0.0"
!endif
!ifndef EXE
  !define EXE "..\dist\ReachportDesk.exe"
!endif

Name "${APPNAME} ${VERSION}"
OutFile "..\dist\ReachportDesk-Setup-${VERSION}.exe"
BrandingText "${APPNAME} ${VERSION}"
RequestExecutionLevel user
InstallDir "$LOCALAPPDATA\Programs\ReachportDesk"
InstallDirRegKey HKCU "${REGKEY}" "InstallDir"
ShowInstDetails show
ShowUninstDetails show

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${APPNAME}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "CompanyName" "${PUBLISHER}"
VIAddVersionKey "LegalCopyright" "Copyright (c) 2026 ${PUBLISHER}"
VIAddVersionKey "FileDescription" "${APPNAME} setup"
VIAddVersionKey "FileVersion" "${VERSION}"

!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXENAME}"
!define MUI_FINISHPAGE_RUN_TEXT "Open ${APPNAME} now"
!define MUI_FINISHPAGE_LINK "Read the setup notes"
!define MUI_FINISHPAGE_LINK_LOCATION "$INSTDIR\SETUP.txt"
!define MUI_UNFINISHPAGE_NOAUTOCLOSE

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

Var WebView2Version

; ---------- checks ----------

; WebView2 is the part of Windows the window is drawn with. Windows 11 has it;
; a Windows 10 machine may not. Say so plainly instead of failing to start later.
Function CheckWebView2
  ReadRegStr $WebView2Version HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_CLIENT}" "pv"
  ${If} $WebView2Version == ""
    ReadRegStr $WebView2Version HKCU "Software\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_CLIENT}" "pv"
  ${EndIf}
  ${If} $WebView2Version == ""
    MessageBox MB_YESNO|MB_ICONEXCLAMATION \
      "This PC is missing the Microsoft WebView2 runtime, which ${APPNAME} draws its window with.$\r$\n$\r$\nWindows 11 includes it. On Windows 10, download and install it from Microsoft, then run this setup again.$\r$\n$\r$\nOpen the download page now?" \
      IDYES open IDNO carryon
    open:
      ExecShell "open" "https://go.microsoft.com/fwlink/p/?LinkId=2124703"
      Abort
    carryon:
  ${EndIf}
FunctionEnd

; ---------- install ----------

Function .onInit
  Call CheckWebView2
FunctionEnd

Section "Reachport Desk" SecMain
  SectionIn RO
  SetOutPath "$INSTDIR"
  SetOverwrite on
  File "${EXE}"
  File "/oname=README.txt" "..\README.md"
  File "SETUP.txt"
  ; a fresh config, but never over one that already has a token in it
  ${IfNot} ${FileExists} "$INSTDIR\config.ini"
    File "config.ini"
  ${EndIf}

  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\${APPNAME}"
  CreateShortCut "$SMPROGRAMS\${APPNAME}\${APPNAME}.lnk" "$INSTDIR\${EXENAME}"
  CreateShortCut "$SMPROGRAMS\${APPNAME}\Uninstall ${APPNAME}.lnk" "$INSTDIR\Uninstall.exe"

  WriteRegStr HKCU "${REGKEY}" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "${REGKEY}" "Version" "${VERSION}"

  ; Apps & features
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayName" "${APPNAME}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTKEY}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\${EXENAME}"
  WriteRegStr HKCU "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "UninstallString" "$\"$INSTDIR\Uninstall.exe$\""
  WriteRegStr HKCU "${UNINSTKEY}" "QuietUninstallString" "$\"$INSTDIR\Uninstall.exe$\" /S"
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${UNINSTKEY}" "EstimatedSize" "$0"
SectionEnd

Section /o "Desktop shortcut" SecDesktop
  CreateShortCut "$DESKTOP\${APPNAME}.lnk" "$INSTDIR\${EXENAME}"
SectionEnd

Section /o "Start ${APPNAME} when I sign in to Windows" SecAutostart
  WriteRegStr HKCU "${RUNKEY}" "ReachportDesk" "$\"$INSTDIR\${EXENAME}$\" --autostart"
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecMain} "The program, the notes, and a Start Menu shortcut."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "A shortcut on the desktop."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecAutostart} "Reachport Desk starts hidden when you sign in, so your laptop answers you without anyone opening it."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

; ---------- uninstall ----------

Section "Uninstall"
  ; stop the program if it is running, so its files can go
  ExecWait 'taskkill /IM ${EXENAME} /F'

  Delete "$INSTDIR\${EXENAME}"
  Delete "$INSTDIR\README.txt"
  Delete "$INSTDIR\SETUP.txt"
  Delete "$INSTDIR\reachport.log"
  Delete "$INSTDIR\Uninstall.exe"

  Delete "$SMPROGRAMS\${APPNAME}\${APPNAME}.lnk"
  Delete "$SMPROGRAMS\${APPNAME}\Uninstall ${APPNAME}.lnk"
  RMDir "$SMPROGRAMS\${APPNAME}"
  Delete "$DESKTOP\${APPNAME}.lnk"

  DeleteRegValue HKCU "${RUNKEY}" "ReachportDesk"
  DeleteRegKey HKCU "${REGKEY}"
  DeleteRegKey HKCU "${UNINSTKEY}"

  ; the token is the one thing worth keeping by default: pairing again is work
  MessageBox MB_YESNO|MB_ICONQUESTION \
    "Keep your settings?$\r$\n$\r$\nYes keeps config.ini, so a later install remembers your bot and your paired account. No deletes it, and you pair again from scratch." \
    IDYES keep IDNO drop
  drop:
    Delete "$INSTDIR\config.ini"
    RMDir "$INSTDIR"
    Goto done
  keep:
    RMDir "$INSTDIR"
  done:
SectionEnd
