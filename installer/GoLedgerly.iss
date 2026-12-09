; GoLedgerly Inno Setup 6 Installer Script
; Application binaries live in {app}; accounting data lives safely in
; %USERPROFILE%\Documents\GoLedgerly and is NEVER modified or deleted on upgrade/uninstall.

[Setup]
AppId={{8F4B9E2A-4D7C-4A91-9B3E-2D6F8A1C5E01}
AppName=GoLedgerly
AppVersion=1.0.0
AppPublisher=JOJIN JOHN
AppPublisherURL=https://github.com/jojin1709/goledgerly
DefaultDirName={autopf}\GoLedgerly
DefaultGroupName=GoLedgerly
DisableProgramGroupPage=yes
SetupIconFile=..\assets\goledgerly.ico
UninstallDisplayIcon={app}\GoLedgerly.exe
OutputDir=..\dist
OutputBaseFilename=GoLedgerly-Setup-1.0.0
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
