; ERIDION for Windows: per-user installer without administrator rights.
;
; The application folder is put in place by ERIDION's own launcher program
; (--install-from), the same way as an update: checked, unpacked beside the
; installed version and exchanged in one step. This script adds what Windows
; needs around it: WebView2, shortcuts, the entry in the list of installed
; programs and the uninstaller. Player data is never moved or changed.
;
; Built by scripts/release/assemble.cjs, which defines:
;   VERSION   shown version         NUMERIC   four numbers for Windows
;   PAYLOAD   application folder    OUTPUT    the installer to write
;   NOTICE    ../notice.txt with the line ends of Windows
;   SIGN      optional command that signs "%1" (Authenticode)

Unicode true
ManifestDPIAware true
ManifestSupportedOS Win10
RequestExecutionLevel user
SetCompressor /SOLID lzma

!include MUI2.nsh
!include LogicLib.nsh
!include x64.nsh
!include WinVer.nsh
!include FileFunc.nsh

!define NAME "ERIDION"
!define PUBLISHER "ERIDION contributors"
!define WEBSITE "https://eridion.org/"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\ERIDION"
!define WEBVIEW_ID "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

!ifdef SIGN
  !finalize '${SIGN}'
  !uninstfinalize '${SIGN}'
!endif

Name "${NAME}"
OutFile "${OUTPUT}"
Caption "${NAME} ${VERSION}"
BrandingText "${NAME} ${VERSION}"
InstallDir "$LOCALAPPDATA\Programs\ERIDION"
InstallDirRegKey HKCU "Software\ERIDION" "InstallDir"
ShowInstDetails nevershow
ShowUninstDetails nevershow

VIProductVersion "${NUMERIC}"
VIAddVersionKey "ProductName" "${NAME}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "FileVersion" "${NUMERIC}"
VIAddVersionKey "FileDescription" "${NAME} installer"
VIAddVersionKey "CompanyName" "${PUBLISHER}"
VIAddVersionKey "LegalCopyright" "GNU General Public License, version 3"

!define MUI_ICON "..\..\branding\eridion-app-icon.ico"
!define MUI_UNICON "..\..\branding\eridion-app-icon.ico"
!define MUI_ABORTWARNING
!define MUI_WELCOMEFINISHPAGE_BITMAP "panel.bmp"
!define MUI_WELCOMEFINISHPAGE_BITMAP_STRETCH AspectFitHeight
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "panel.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP_STRETCH AspectFitHeight
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP "header.bmp"
!define MUI_HEADERIMAGE_BITMAP_STRETCH AspectFitHeight
!define MUI_HEADERIMAGE_UNBITMAP "header.bmp"
!define MUI_HEADERIMAGE_UNBITMAP_STRETCH AspectFitHeight

!define MUI_WELCOMEPAGE_TITLE "Install ERIDION ${VERSION}"
!define MUI_WELCOMEPAGE_TEXT "ERIDION is a companion terminal for Elite Dangerous.$\r$\n$\r$\nIt is installed for your Windows account only and needs no administrator rights.$\r$\n$\r$\nIf you used the portable version, close it first. Your settings, history, portraits, maps and paired displays are found and used as they are; afterwards you can delete the portable file.$\r$\n$\r$\nERIDION is not affiliated with or endorsed by Frontier Developments."
!insertmacro MUI_PAGE_WELCOME
; Automation and the pictures of the game: the text that install.sh shows too.
!define MUI_PAGE_HEADER_TEXT "Before you install"
!define MUI_PAGE_HEADER_SUBTEXT "Optional automation, and pictures of the game."
!define MUI_LICENSEPAGE_TEXT_TOP "Please read this. Press Page Down to see the rest."
!define MUI_LICENSEPAGE_TEXT_BOTTOM "Auto-routing stays off until you set it up in ERIDION."
!define MUI_LICENSEPAGE_BUTTON "&Next >"
!insertmacro MUI_PAGE_LICENSE "${NOTICE}"
!define MUI_LICENSEPAGE_BUTTON "&Next >"
!define MUI_LICENSEPAGE_TEXT_BOTTOM "ERIDION is free software. You do not have to accept this license to use it."
!insertmacro MUI_PAGE_LICENSE "${PAYLOAD}\LICENSE.txt"
!insertmacro MUI_PAGE_DIRECTORY
!define MUI_COMPONENTSPAGE_NODESC
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TITLE "ERIDION is installed"
!define MUI_FINISHPAGE_TEXT "You find it in the Start menu.$\r$\n$\r$\nIf you use other displays in your network, Windows may ask once whether ERIDION may be reached from private networks."
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "Start ERIDION"
!define MUI_FINISHPAGE_RUN_FUNCTION StartEridion
!define MUI_FINISHPAGE_NOREBOOTSUPPORT
!insertmacro MUI_PAGE_FINISH

!define MUI_CONFIRMPAGE_TEXT_TOP "ERIDION is removed from your Windows account. Your settings and data are kept unless you choose otherwise on the next page."
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_COMPONENTS
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

; Exit codes of a silent installation (/S), as those of the launcher program.
!define FAILED 1
!define RUNNING 3
!define OLDER 4
!define UNSUPPORTED 5
; Not an exit code of the installer: it asks and goes on.
!define RENUMBERED 6

!macro Stop CODE TEXT
  SetErrorLevel ${CODE}
  MessageBox MB_OK|MB_ICONSTOP "${TEXT}" /SD IDOK
  Quit
!macroend

Function .onInit
  ${IfNot} ${RunningX64}
    !insertmacro Stop ${UNSUPPORTED} "ERIDION needs 64-bit Windows."
  ${EndIf}
  ${IfNot} ${AtLeastWin10}
    !insertmacro Stop ${UNSUPPORTED} "ERIDION needs Windows 10 or 11."
  ${EndIf}
  SetRegView 64
FunctionEnd

Function StartEridion
  Exec '"$INSTDIR\ERIDION.exe"'
FunctionEnd

; WebView2 is part of Windows 11 and of updated Windows 10 systems. Its state
; is in one of three places, depending on how it was installed.
Function WebViewVersion
  SetRegView 32
  ReadRegStr $R0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WEBVIEW_ID}" "pv"
  ${If} $R0 == ""
  ${OrIf} $R0 == "0.0.0.0"
    ReadRegStr $R0 HKCU "Software\Microsoft\EdgeUpdate\Clients\${WEBVIEW_ID}" "pv"
  ${EndIf}
  ${If} $R0 == "0.0.0.0"
    StrCpy $R0 ""
  ${EndIf}
  SetRegView 64
FunctionEnd

Section "ERIDION" SecMain
  SectionIn RO
  InitPluginsDir
  DetailPrint "Preparing ERIDION ${VERSION}"
  SetDetailsPrint none
  SetOutPath "$PLUGINSDIR\payload"
  File /r "${PAYLOAD}\*.*"
  SetOutPath "$PLUGINSDIR"
  SetDetailsPrint both

  StrCpy $R2 ""
  install:
  DetailPrint "Installing"
  nsExec::ExecToStack '"$PLUGINSDIR\payload\launcher\ERIDION.exe" --install-from "$PLUGINSDIR\payload" --to "$INSTDIR"$R2'
  Pop $R0
  Pop $R1
  ${If} $R0 == ${RUNNING}
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$R1" /SD IDCANCEL IDRETRY install
    SetErrorLevel ${RUNNING}
    Abort "ERIDION was not installed because it is running."
  ${ElseIf} $R0 == ${OLDER}
    MessageBox MB_YESNO|MB_ICONEXCLAMATION|MB_DEFBUTTON2 "$R1$\r$\n$\r$\nReplace it with the older version ${VERSION}? An older version may not be able to read data that a newer one has converted." /SD IDNO IDYES older
    SetErrorLevel ${OLDER}
    Abort "ERIDION was not changed."
    older:
    StrCpy $R2 " --allow-older"
    Goto install
  ${ElseIf} $R0 == ${RENUMBERED}
    MessageBox MB_YESNO|MB_ICONQUESTION "$R1$\r$\n$\r$\nReplace the development build? Your settings, history, sign-ins and paired displays are kept." /SD IDYES IDYES renumber
    SetErrorLevel ${OLDER}
    Abort "ERIDION was not changed."
    renumber:
    StrCpy $R2 " --replace-development"
    Goto install
  ${ElseIf} $R0 != 0
    MessageBox MB_OK|MB_ICONSTOP "ERIDION could not be installed.$\r$\n$\r$\n$R1" /SD IDOK
    SetErrorLevel ${FAILED}
    Abort "ERIDION could not be installed."
  ${EndIf}

  Call WebViewVersion
  ${If} $R0 == ""
    DetailPrint "Installing Microsoft Edge WebView2 (this needs the internet)"
    File "MicrosoftEdgeWebview2Setup.exe"
    ExecWait '"$PLUGINSDIR\MicrosoftEdgeWebview2Setup.exe" /silent /install' $R1
    Call WebViewVersion
    ${If} $R0 == ""
      MessageBox MB_OK|MB_ICONEXCLAMATION "ERIDION is installed, but it needs Microsoft Edge WebView2, which could not be installed now (code $R1).$\r$\n$\r$\nConnect to the internet and run this installer again, or install the WebView2 Runtime from Microsoft." /SD IDOK
    ${EndIf}
  ${EndIf}

  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\ERIDION.lnk" "$INSTDIR\ERIDION.exe" "" "$INSTDIR\ERIDION.exe" 0 SW_SHOWNORMAL "" "Companion terminal for Elite Dangerous"
  WriteRegStr HKCU "Software\ERIDION" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "${NAME}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\ERIDION.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "URLInfoAbout" "${WEBSITE}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR\app" "/S=0K" $R0 $R1 $R2
  IntFmt $R0 "0x%08X" $R0
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "EstimatedSize" $R0
SectionEnd

Section /o "Desktop shortcut" SecDesktop
  CreateShortcut "$DESKTOP\ERIDION.lnk" "$INSTDIR\ERIDION.exe" "" "$INSTDIR\ERIDION.exe" 0
SectionEnd

Function un.onInit
  SetRegView 64
  ${IfNot} ${FileExists} "$INSTDIR\install.json"
    SetErrorLevel ${FAILED}
    MessageBox MB_OK|MB_ICONSTOP "ERIDION is not installed in this folder." /SD IDOK
    Quit
  ${EndIf}
FunctionEnd

Section "un.ERIDION" UnMain
  SectionIn RO
  check:
  ${If} ${FileExists} "$INSTDIR\ERIDION.exe"
    nsExec::ExecToStack '"$INSTDIR\ERIDION.exe" --in-use'
    Pop $R0
    Pop $R1
    ${If} $R0 == ${RUNNING}
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "ERIDION is running. Close it, also in the notification area, and try again." /SD IDCANCEL IDRETRY check
      SetErrorLevel ${RUNNING}
      Abort "ERIDION was not removed because it is running."
    ${EndIf}
  ${EndIf}
  ; Only what the installation made. Other files keep the folder.
  RMDir /r "$INSTDIR\app"
  RMDir /r "$INSTDIR\app.previous"
  RMDir /r "$INSTDIR\app.new"
  RMDir /r "$INSTDIR\app.failed"
  RMDir /r "$INSTDIR\update"
  Delete "$INSTDIR\ERIDION.exe"
  Delete "$INSTDIR\ERIDION.exe.new"
  ${If} ${FileExists} "$INSTDIR\app\*.*"
  ${OrIf} ${FileExists} "$INSTDIR\ERIDION.exe"
    SetErrorLevel ${FAILED}
    MessageBox MB_OK|MB_ICONEXCLAMATION "Some files are in use and could not be removed. Restart Windows and uninstall ERIDION again." /SD IDOK
    Abort "ERIDION was not removed completely."
  ${EndIf}
  Delete "$INSTDIR\install.json"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\ERIDION.lnk"
  Delete "$DESKTOP\ERIDION.lnk"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  DeleteRegKey HKCU "Software\ERIDION"
SectionEnd

; Never part of a silent removal, and asked for a second time.
Section /o "un.Delete my settings and data" UnData
  ${If} ${FileExists} "$APPDATA\eridion-go\*.*"
    MessageBox MB_YESNO|MB_ICONEXCLAMATION|MB_DEFBUTTON2 "Delete everything ERIDION stored for this Windows account? This removes your recorded history, settings, sign-ins, portraits, downloaded maps, paired displays and all backups. It cannot be undone.$\r$\n$\r$\n$APPDATA\eridion-go" /SD IDNO IDNO keep
    RMDir /r "$APPDATA\eridion-go"
    keep:
  ${EndIf}
SectionEnd
