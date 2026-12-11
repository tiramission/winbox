!define WINBOX_SETUP_UI "${__FILEDIR__}\.installer\WinBoxSetupUI.exe"

!macro customInit
  IfSilent winbox_install_backend
  InitPluginsDir
  File "/oname=$PLUGINSDIR\WinBoxSetupUI.exe" "${WINBOX_SETUP_UI}"
  ClearErrors
  ExecWait '"$PLUGINSDIR\WinBoxSetupUI.exe" install "$EXEPATH" "$INSTDIR\."' $0
  IfErrors 0 +2
    StrCpy $0 2
  SetErrorLevel $0
  Quit
  winbox_install_backend:
!macroend

!macro customInstall
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/WINBOXDESKTOP" $1
  IfErrors +2 0
    Call CreateDesktopShortcut
  ClearErrors
!macroend

!macro customUnPage
  HideWindow
  InitPluginsDir
  File "/oname=$PLUGINSDIR\WinBoxSetupUI.exe" "${WINBOX_SETUP_UI}"
  ClearErrors
  ExecWait '"$PLUGINSDIR\WinBoxSetupUI.exe" uninstall "$INSTDIR\Uninstall.exe" "$INSTDIR\."' $0
  IfErrors 0 +2
    StrCpy $0 2
  SetErrorLevel $0
  Quit
!macroend
