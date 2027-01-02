; MyPC installer (Inno Setup 6). Per-user: no admin rights, no UAC prompt.
; Built by .github/workflows/windows-installer.yml:
;   iscc /DAppVersion=2.0.0 /DSourceExe=..\..\MyPC.exe packaging\windows\MyPC.iss

#ifndef AppVersion
  #define AppVersion "2.0.0"
#endif
#ifndef SourceExe
  #define SourceExe "..\..\MyPC.exe"
#endif

[Setup]
AppId={{6F1C2B7E-3D4A-4E59-9A7B-1C2D3E4F5A6B}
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

PrivilegesRequired=lowest
DefaultDirName={localappdata}\Programs\MyPC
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
; Start at sign-in so the phone can always reach this PC.
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "MyPC"; ValueData: """{app}\MyPC.exe"" --background"; Flags: uninsdeletevalue

[Run]
; Opens the pairing window (or, if already paired, restarts the agent with
; this version and shows "Connected").
Filename: "{app}\MyPC.exe"; Flags: nowait skipifsilent

[UninstallRun]
; Stop the agent and forget the pairing before the files are removed.
Filename: "{app}\MyPC.exe"; Parameters: "--uninstall --quiet"; RunOnceId: "Unpair"; Flags: runhidden waituntilterminated

[UninstallDelete]
Type: filesandordirs; Name: "{localappdata}\MyPC"

[Code]
// Stop a running MyPC (any version) before Setup checks for files in use,
// so it never shows a "close these applications" page.
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  rc: Integer;
  exe: String;
begin
  exe := ExpandConstant('{localappdata}\Programs\MyPC\MyPC.exe');
  if FileExists(exe) then
    Exec(exe, '--stop', '', SW_HIDE, ewWaitUntilTerminated, rc);
  Result := '';
end;
