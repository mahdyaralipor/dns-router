; Windows installer: installs the app, applies the DNS, and registers a boot
; task that runs the proxy as SYSTEM (the Windows equivalent of the systemd
; unit). Build with build-windows-installer.sh.
Unicode true
!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"

!ifndef VERSION
  !define VERSION "0.0.0"
!endif
!ifndef APPEXE
  !define APPEXE "bin\dnsrouter.exe"
!endif
!ifndef APPUIEXE
  !define APPUIEXE "bin\dnsrouter-app.exe"
!endif
!ifndef ICONFILE
  !define ICONFILE "deploy\dnsrouter.ico"
!endif
!ifndef OUTFILE
  !define OUTFILE "bin\dnsrouter_${VERSION}_setup.exe"
!endif

!define APPNAME "DNS Router"
!define TASKNAME "dnsrouter"

Name "${APPNAME}"
OutFile "${OUTFILE}"
InstallDir "$PROGRAMFILES64\dnsrouter"
InstallDirRegKey HKLM "Software\dnsrouter" "InstallDir"
RequestExecutionLevel admin
SetCompressor /SOLID lzma

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "DNS Router"
VIAddVersionKey "FileDescription" "DNS Router installer"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright (C) 2026 mahdyaralipor"

!define MUI_ICON "${ICONFILE}"
!define MUI_UNICON "${ICONFILE}"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN_TEXT "باز کردن DNS Router"
!define MUI_FINISHPAGE_RUN "$INSTDIR\dnsrouter-app.exe"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "Farsi"

Function .onInit
  SetRegView 64
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "This package requires 64-bit Windows."
    Abort
  ${EndIf}
FunctionEnd

Function un.onInit
  SetRegView 64
FunctionEnd

Section "Install"
  SectionIn RO
  SetShellVarContext all
  SetOutPath "$INSTDIR"

  ReadEnvStr $2 "ProgramData"
  ${If} $2 == ""
    StrCpy $2 "C:\ProgramData"
  ${EndIf}
  CreateDirectory "$2\dnsrouter"

  ; Stop a previous install's task and process before replacing the binary.
  nsExec::ExecToLog '"$SYSDIR\schtasks.exe" /End /TN "${TASKNAME}"'
  nsExec::ExecToLog '"$SYSDIR\taskkill.exe" /F /IM dnsrouter.exe'
  nsExec::ExecToLog '"$SYSDIR\taskkill.exe" /F /IM dnsrouter-app.exe'
  Sleep 1000

  File "/oname=dnsrouter.exe" "${APPEXE}"
  File "/oname=dnsrouter-app.exe" "${APPUIEXE}"
  File "/oname=dnsrouter.ico" "${ICONFILE}"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateDirectory "$SMPROGRAMS\${APPNAME}"
  CreateShortCut "$SMPROGRAMS\${APPNAME}\${APPNAME}.lnk" "$INSTDIR\dnsrouter-app.exe" "" "$INSTDIR\dnsrouter.ico" 0
  CreateShortCut "$SMPROGRAMS\${APPNAME}\حذف ${APPNAME}.lnk" "$INSTDIR\uninstall.exe"
  ; Also open at login, like the Linux autostart entry.
  CreateShortCut "$SMSTARTUP\${APPNAME}.lnk" "$INSTDIR\dnsrouter-app.exe" "" "$INSTDIR\dnsrouter.ico" 0

  WriteRegStr HKLM "Software\dnsrouter" "InstallDir" "$INSTDIR"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\dnsrouter" "DisplayName" "${APPNAME}"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\dnsrouter" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\dnsrouter" "Publisher" "mahdyaralipor"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\dnsrouter" "DisplayIcon" "$INSTDIR\dnsrouter.ico"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\dnsrouter" "UninstallString" "$\"$INSTDIR\uninstall.exe$\""
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\dnsrouter" "QuietUninstallString" "$\"$INSTDIR\uninstall.exe$\" /S"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\dnsrouter" "InstallLocation" "$INSTDIR"
  WriteRegDWORD HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\dnsrouter" "NoModify" 1
  WriteRegDWORD HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\dnsrouter" "NoRepair" 1

  ; The one manual step the .deb also does: capture the current DNS and point
  ; the adapters at the local proxy. The app restores it on uninstall.
  DetailPrint "Applying DNS settings..."
  nsExec::ExecToStack '"$INSTDIR\dnsrouter.exe" install -config "$2\dnsrouter\config.json"'
  Pop $0
  ${If} $0 != 0
    DetailPrint "dnsrouter install failed: $0"
    ${IfNot} ${Silent}
      MessageBox MB_ICONEXCLAMATION "تنظیم DNS اعمال نشد (کد $0). برنامه نصب شد؛ از پنل، پاور را روشن کن."
    ${EndIf}
  ${EndIf}

  ; Boot task as SYSTEM: no login needed and the app keeps admin rights for
  ; per-app PID attribution. No delay: the proxy binds localhost, so the window
  ; is ready as soon as the user logs in.
  DetailPrint "Registering the startup task..."
  nsExec::ExecToStack '"$SYSDIR\schtasks.exe" /Create /TN "${TASKNAME}" /TR "\$\"$INSTDIR\dnsrouter.exe\$\" serve -listen 127.0.0.1:53 -ui 127.0.0.1:8377 -config \$\"$2\dnsrouter\config.json\$\" -log \$\"$2\dnsrouter\dnsrouter.log\$\"" /SC ONSTART /RU SYSTEM /RL HIGHEST /F'
  Pop $0
  ${If} $0 != 0
    DetailPrint "task creation failed: $0"
  ${EndIf}
  nsExec::ExecToStack '"$SYSDIR\schtasks.exe" /Run /TN "${TASKNAME}"'
  Pop $0
  ${If} $0 != 0
    DetailPrint "task start failed: $0"
  ${EndIf}

  ; If the proxy never answers, DNS must not stay pointed at a dead listener.
  DetailPrint "Waiting for the panel..."
  StrCpy $1 0
  panel_check:
    Sleep 1000
    nsExec::ExecToStack '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -Command "try { Invoke-WebRequest -UseBasicParsing -TimeoutSec 2 http://127.0.0.1:8377/ | Out-Null; exit 0 } catch { exit 1 }"'
    Pop $0
    StrCmp $0 "0" panel_ok
    IntOp $1 $1 + 1
    IntCmp $1 10 panel_fail
    Goto panel_check

  panel_fail:
    DetailPrint "panel did not start; restoring DNS"
    nsExec::ExecToLog '"$INSTDIR\dnsrouter.exe" uninstall'
    ${IfNot} ${Silent}
      MessageBox MB_ICONEXCLAMATION "برنامه بالا نیامد (پورت 53 یا 8377 اشغال است؟). DNS سیستم به حالت قبل برگشت.$\r$\n$\r$\nلاگ: $2\dnsrouter\dnsrouter.log$\r$\nبعد از رفع مشکل، Task Scheduler → dnsrouter را اجرا کن."
    ${EndIf}
    Goto panel_done

  panel_ok:
  panel_done:
SectionEnd

Section "Uninstall"
  SetShellVarContext all
  SetOutPath "$INSTDIR"

  nsExec::ExecToLog '"$SYSDIR\schtasks.exe" /End /TN "${TASKNAME}"'
  nsExec::ExecToLog '"$SYSDIR\schtasks.exe" /Delete /TN "${TASKNAME}" /F'
  nsExec::ExecToLog '"$SYSDIR\taskkill.exe" /F /IM dnsrouter.exe'
  nsExec::ExecToLog '"$SYSDIR\taskkill.exe" /F /IM dnsrouter-app.exe'
  Sleep 1000

  ; Restore every adapter before the binary disappears.
  DetailPrint "Restoring the original DNS..."
  nsExec::ExecToStack '"$INSTDIR\dnsrouter.exe" uninstall'
  Pop $0
  ${If} $0 != 0
    ${IfNot} ${Silent}
      MessageBox MB_ICONEXCLAMATION "بازگردانی DNS کامل نشد (کد $0). بعضی آداپترها را دستی روی DNS قبلی بگذار."
    ${EndIf}
  ${EndIf}

  Delete "$INSTDIR\dnsrouter.exe"
  Delete "$INSTDIR\dnsrouter-app.exe"
  Delete "$INSTDIR\dnsrouter.ico"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  Delete "$SMPROGRAMS\${APPNAME}\${APPNAME}.lnk"
  Delete "$SMPROGRAMS\${APPNAME}\حذف ${APPNAME}.lnk"
  Delete "$SMSTARTUP\${APPNAME}.lnk"
  RMDir "$SMPROGRAMS\${APPNAME}"

  DeleteRegKey HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\dnsrouter"
  DeleteRegKey HKLM "Software\dnsrouter"
SectionEnd
