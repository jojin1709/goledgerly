; GoLedgerly Inno Setup 6 Installer Script
; Application binaries live in {app}; accounting data lives safely in
; %USERPROFILE%\Documents\GoLedgerly and is NEVER modified or deleted on upgrade/uninstall.

#ifndef MyAppVersion
  #define MyAppVersion "1.2.0"
#endif

[Setup]
AppId={{8F4B9E2A-4D7C-4A91-9B3E-2D6F8A1C5E01}
AppName=GoLedgerly
AppVersion={#MyAppVersion}
AppPublisher=JOJIN JOHN
AppPublisherURL=https://github.com/jojin1709/goledgerly
DefaultDirName={autopf}\GoLedgerly
DisableDirPage=no
DefaultGroupName=GoLedgerly
DisableProgramGroupPage=yes
LicenseFile=..\LICENSE
SetupIconFile=..\assets\goledgerly.ico
UninstallDisplayIcon={app}\GoLedgerly.exe
OutputDir=..\dist
OutputBaseFilename=GoLedgerly-Setup-{#MyAppVersion}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
CloseApplications=yes
CloseApplicationsFilter=GoLedgerly.exe
RestartApplications=no

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"

[Files]
Source: "..\dist\GoLedgerly.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\assets\goledgerly.ico"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\GoLedgerly"; Filename: "{app}\GoLedgerly.exe"; IconFilename: "{app}\goledgerly.ico"
Name: "{group}\{cm:UninstallProgram,GoLedgerly}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\GoLedgerly"; Filename: "{app}\GoLedgerly.exe"; IconFilename: "{app}\goledgerly.ico"; Tasks: desktopicon

[Run]
Filename: "{app}\GoLedgerly.exe"; Description: "{cm:LaunchProgram,GoLedgerly}"; Flags: nowait postinstall skipifsilent

[Code]
const
  WebView2RegKey32 = 'SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  WebView2RegKey64 = 'SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  WebView2RegKeyUser = 'Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  WebView2BootstrapperURL = 'https://go.microsoft.com/fwlink/p/?LinkId=2124703';

function IsWebView2Installed(): Boolean;
var
  Version: String;
begin
  Result :=
    (RegQueryStringValue(HKEY_LOCAL_MACHINE, WebView2RegKey32, 'pv', Version) and (Version <> '') and (Version <> '0.0.0.0')) or
    (RegQueryStringValue(HKEY_LOCAL_MACHINE, WebView2RegKey64, 'pv', Version) and (Version <> '') and (Version <> '0.0.0.0')) or
    (RegQueryStringValue(HKEY_CURRENT_USER, WebView2RegKeyUser, 'pv', Version) and (Version <> '') and (Version <> '0.0.0.0'));
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  ResultCode: Integer;
  SetupExePath: String;
begin
  if CurStep = ssPostInstall then
  begin
    if not IsWebView2Installed() then
    begin
      try
        DownloadTemporaryFile(WebView2BootstrapperURL, 'MicrosoftEdgeWebview2Setup.exe', '', nil);
        SetupExePath := ExpandConstant('{tmp}\MicrosoftEdgeWebview2Setup.exe');
        if FileExists(SetupExePath) then
        begin
          Exec(SetupExePath, '/silent /install', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
        end;
      except
        MsgBox('GoLedgerly requires Microsoft Edge WebView2 Runtime, which could not be downloaded automatically. Please install it from https://developer.microsoft.com/en-us/microsoft-edge/webview2/ before launching GoLedgerly.', mbInformation, MB_OK);
      end;
    end;
  end;
end;
