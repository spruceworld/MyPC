; MyPC installer (Inno Setup 6). Per-machine: one administrator prompt, then
; MyPC runs as a Windows service from power-on, before anyone signs in.
; Built by .github/workflows/windows-installer.yml:
;   iscc /DAppVersion=2.0.0 /DSourceExe=..\..\MyPC.exe packaging\windows\MyPC.iss

#ifndef AppVersion
  #define AppVersion "2.0.0"
#endif
#ifndef SourceExe
  #define SourceExe "..\..\MyPC.exe"
#endif

[Setup]
AppId={{3B8E1F42-7C6D-4A9B-8E21-5D4C3B2A1F09}
AppName=MyPC
AppVersion={#AppVersion}
AppVerName=MyPC
AppPublisher=Aarit Poddar
AppPublisherURL=https://my-pc-brown.vercel.app
AppSupportURL=https://my-pc-brown.vercel.app
AppCopyright=© 2027 Aarit Poddar (@iblameaarit)
VersionInfoVersion={#AppVersion}
VersionInfoProductName=MyPC
VersionInfoDescription=MyPC Setup
VersionInfoCompany=Aarit Poddar

PrivilegesRequired=admin
DefaultDirName={autopf}\MyPC
UsePreviousAppDir=no
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableWelcomePage=yes
DisableReadyPage=yes
DisableFinishedPage=yes
ArchitecturesAllowed=x64compatible arm64
ArchitecturesInstallIn64BitMode=x64compatible arm64
MinVersion=10.0

; Close a running MyPC through the Restart Manager instead of failing.
CloseApplications=force
CloseApplicationsFilter=MyPC.exe
RestartApplications=no

OutputDir=..\..\dist
OutputBaseFilename=MyPC-Setup
SetupIconFile=MyPC.ico
UninstallDisplayIcon={app}\MyPC.exe
UninstallDisplayName=MyPC
WizardStyle=modern
ShowLanguageDialog=no
DisableStartupPrompt=yes
WizardSizePercent=100
Compression=lzma2/max
SolidCompression=yes

[Messages]
SetupWindowTitle=MyPC Setup

[Files]
Source: "{#SourceExe}"; DestDir: "{app}"; DestName: "MyPC.exe"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\MyPC"; Filename: "{app}\MyPC.exe"; Comment: "Control this PC from your phone"

[Registry]
; The session helper starts at every user's sign-in and carries out desktop
; commands (keys, volume, screenshots) for the service.
Root: HKLM; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "MyPC Helper"; ValueData: """{app}\MyPC.exe"" --helper"; Flags: uninsdeletevalue

[Run]
; Install (or update) and start the service.
Filename: "{app}\MyPC.exe"; Parameters: "--install-service"; Flags: runhidden waituntilterminated
; The code box, as the signed-in user (not as administrator). If the PC is
; already paired it shows "Connected" for a moment instead.
Filename: "{app}\MyPC.exe"; Flags: nowait skipifsilent runasoriginaluser

[UninstallRun]
; Stop and remove the service, end helpers and forget the pairing.
Filename: "{app}\MyPC.exe"; Parameters: "--uninstall-service"; RunOnceId: "RemoveService"; Flags: runhidden waituntilterminated

[UninstallDelete]
Type: filesandordirs; Name: "{commonappdata}\MyPC"

[Code]
// Before files are replaced: stop MyPC (service and helpers) so Setup never
// shows a "close these applications" page, and remove the per-user install
// of MyPC 2.0-2.2, which the service replaces.
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  rc: Integer;
  exe, oldDir: String;
begin
  exe := ExpandConstant('{app}\MyPC.exe');
  if FileExists(exe) then
    Exec(exe, '--stop', '', SW_HIDE, ewWaitUntilTerminated, rc);
  oldDir := ExpandConstant('{localappdata}\Programs\MyPC');
  if FileExists(oldDir + '\MyPC.exe') then
    Exec(oldDir + '\MyPC.exe', '--stop', '', SW_HIDE, ewWaitUntilTerminated, rc);
  if FileExists(oldDir + '\unins000.exe') then
    Exec(oldDir + '\unins000.exe', '/VERYSILENT /SUPPRESSMSGBOXES /NORESTART', '', SW_HIDE, ewWaitUntilTerminated, rc);
  Result := '';
end;
