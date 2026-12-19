; LuaGo Inno Setup 6/7 Installer Script
; Unterstützt:
;   - Benutzer- oder System-Installation (Auswahldialog, /CURRENTUSER, /ALLUSERS)
;   - Add to PATH (mit sauberem Uninstall ohne Fremdeinträge zu beschädigen)
;   - Optional: .lua mit luago.exe & .wlua mit luagow.exe registrieren
;   - Optional: .LUA / .WLUA zu PATHEXT hinzufügen
;   - Startmenü-Verknüpfungen zur Dokumentation (HTML und Markdown)

#ifndef MyAppVersion
  #define MyAppVersion "0.1.0"
#endif
#ifndef SourceDir
  #define SourceDir "..\dist\luago-" + MyAppVersion + "-windows-amd64"
#endif
#ifndef OutputDir
  #define OutputDir "..\dist"
#endif

[Setup]
AppId={{7B6E8C21-4F2A-4D7E-9A84-3E5B8F6C2D11}
AppName=LuaGo
AppVersion={#MyAppVersion}
AppVerName=LuaGo {#MyAppVersion}
AppPublisher=LuaGo
DefaultDirName={autopf}\LuaGo
DefaultGroupName=LuaGo
AllowNoIcons=yes
PrivilegesRequired=admin
PrivilegesRequiredOverridesAllowed=dialog
#if VER >= 0x06030000
  ArchitecturesAllowed=x64compatible
  ArchitecturesInstallIn64BitMode=x64compatible
#else
  ArchitecturesAllowed=x64
  ArchitecturesInstallIn64BitMode=x64
#endif
ChangesEnvironment=yes
ChangesAssociations=yes
OutputDir={#OutputDir}
OutputBaseFilename=luago-{#MyAppVersion}-windows-amd64-setup
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
UninstallDisplayIcon={app}\luago.exe

[Languages]
Name: "german"; MessagesFile: "compiler:Languages\German.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[CustomMessages]
german.TaskGroupEnv=Umgebung:
german.TaskAddToPath=LuaGo zum &PATH hinzufügen (luago / luagow global aufrufbar)
german.TaskGroupAssoc=Dateizuordnungen (optional):
german.TaskAssoc=.&lua (luago.exe) und .wlua (luagow.exe) als ausführbare Skripte registrieren
german.TaskAddPathExt=Erweiterungen (.LUA und .WLUA) zu PATH&EXT hinzufügen
german.MenuDocs=Dokumentation
german.MenuGuide=Anwender-Handbuch (HTML)
german.MenuIndex=Modul-Index (HTML)
german.MenuAIGuide=KI-Assistenten-Leitfaden (HTML)
german.MenuReadme=README (HTML)
german.MenuMarkdownDir=Markdown-Dokumentation (Ordner)
german.MenuExamples=Beispielskripte

english.TaskGroupEnv=Environment:
english.TaskAddToPath=Add LuaGo to &PATH (run luago / luagow from any terminal)
english.TaskGroupAssoc=File associations (optional):
english.TaskAssoc=Register .&lua (luago.exe) and .wlua (luagow.exe) file associations
english.TaskAddPathExt=Add extensions (.LUA and .WLUA) to PATH&EXT
english.MenuDocs=Documentation
english.MenuGuide=User Guide (HTML)
english.MenuIndex=Module Index (HTML)
english.MenuAIGuide=AI Assistant Guide (HTML)
english.MenuReadme=README (HTML)
english.MenuMarkdownDir=Markdown Documentation (Folder)
english.MenuExamples=Example Scripts

[Tasks]
Name: "addtopath"; Description: "{cm:TaskAddToPath}"; GroupDescription: "{cm:TaskGroupEnv}"
Name: "assoc"; Description: "{cm:TaskAssoc}"; GroupDescription: "{cm:TaskGroupAssoc}"; Flags: unchecked
Name: "assoc\pathext"; Description: "{cm:TaskAddPathExt}"; GroupDescription: "{cm:TaskGroupAssoc}"; Flags: unchecked

[Files]
Source: "{#SourceDir}\luago.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\luagow.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\docs\*"; DestDir: "{app}\docs"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#SourceDir}\examples\*"; DestDir: "{app}\examples"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\LuaGo (REPL)"; Filename: "{app}\luago.exe"
Name: "{group}\{cm:MenuDocs}\{cm:MenuGuide}"; Filename: "{app}\docs\html\GUIDE.html"
Name: "{group}\{cm:MenuDocs}\{cm:MenuIndex}"; Filename: "{app}\docs\html\INDEX.html"
Name: "{group}\{cm:MenuDocs}\{cm:MenuAIGuide}"; Filename: "{app}\docs\html\AI_ASSISTANT_GUIDE.html"
Name: "{group}\{cm:MenuDocs}\{cm:MenuReadme}"; Filename: "{app}\docs\html\README.html"
Name: "{group}\{cm:MenuDocs}\{cm:MenuMarkdownDir}"; Filename: "{app}\docs"
Name: "{group}\{cm:MenuExamples}"; Filename: "{app}\examples"
Name: "{group}\{cm:UninstallProgram,LuaGo}"; Filename: "{uninstallexe}"

[Registry]
; Marker-Schlüssel für Uninstall-Tracking (HKA = HKLM bei System-, HKCU bei User-Installation)
Root: HKA; Subkey: "Software\LuaGo"; Flags: uninsdeletekey

; .lua -> luago.exe (Konsole)
Root: HKA; Subkey: "Software\Classes\.lua"; ValueType: string; ValueName: ""; ValueData: "LuaGo.Script"; Flags: uninsdeletevalue; Tasks: assoc
Root: HKA; Subkey: "Software\Classes\LuaGo.Script"; ValueType: string; ValueName: ""; ValueData: "LuaGo Script"; Flags: uninsdeletekey; Tasks: assoc
Root: HKA; Subkey: "Software\Classes\LuaGo.Script\DefaultIcon"; ValueType: string; ValueName: ""; ValueData: "{app}\luago.exe,0"; Tasks: assoc
Root: HKA; Subkey: "Software\Classes\LuaGo.Script\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\luago.exe"" ""%1"" %*"; Tasks: assoc

; .wlua -> luagow.exe (GUI ohne Konsolenfenster)
Root: HKA; Subkey: "Software\Classes\.wlua"; ValueType: string; ValueName: ""; ValueData: "LuaGo.GuiScript"; Flags: uninsdeletevalue; Tasks: assoc
Root: HKA; Subkey: "Software\Classes\LuaGo.GuiScript"; ValueType: string; ValueName: ""; ValueData: "LuaGo GUI Script"; Flags: uninsdeletekey; Tasks: assoc
Root: HKA; Subkey: "Software\Classes\LuaGo.GuiScript\DefaultIcon"; ValueType: string; ValueName: ""; ValueData: "{app}\luagow.exe,0"; Tasks: assoc
Root: HKA; Subkey: "Software\Classes\LuaGo.GuiScript\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\luagow.exe"" ""%1"" %*"; Tasks: assoc

[Code]
const
  EnvKeyAdmin = 'SYSTEM\CurrentControlSet\Control\Session Manager\Environment';
  EnvKeyUser  = 'Environment';
  StateKey    = 'Software\LuaGo';
  DefaultSysPathExt = '.COM;.EXE;.BAT;.CMD;.VBS;.VBE;.JS;.JSE;.WSF;.WSH;.MSC';

function EnvRootKey: Integer;
begin
  if IsAdminInstallMode then
    Result := HKEY_LOCAL_MACHINE
  else
    Result := HKEY_CURRENT_USER;
end;

function EnvSubKey: string;
begin
  if IsAdminInstallMode then
    Result := EnvKeyAdmin
  else
    Result := EnvKeyUser;
end;

function NormalizeToken(const S: string; StripSlash: Boolean): string;
var
  T: string;
begin
  T := Trim(S);
  if StripSlash then
  begin
    while (Length(T) > 0) and (T[Length(T)] = '\') do
      Delete(T, Length(T), 1);
  end;
  Result := Uppercase(T);
end;

function ListContainsToken(const ListStr, Entry: string; StripSlash: Boolean): Boolean;
var
  Rem, Part, Target: string;
  P: Integer;
begin
  Result := False;
  Target := NormalizeToken(Entry, StripSlash);
  if Target = '' then
    Exit;

  Rem := ListStr;
  while Rem <> '' do
  begin
    P := Pos(';', Rem);
    if P > 0 then
    begin
      Part := Copy(Rem, 1, P - 1);
      Delete(Rem, 1, P);
    end
    else
    begin
      Part := Rem;
      Rem := '';
    end;
    if NormalizeToken(Part, StripSlash) = Target then
    begin
      Result := True;
      Exit;
    end;
  end;
end;

function RemoveFromSemicolonList(const ListStr, Entry: string; StripSlash: Boolean; var Removed: Boolean): string;
var
  Rem, Part, Target, OutStr: string;
  P: Integer;
begin
  Removed := False;
  OutStr := '';
  Target := NormalizeToken(Entry, StripSlash);

  Rem := ListStr;
  while Rem <> '' do
  begin
    P := Pos(';', Rem);
    if P > 0 then
    begin
      Part := Copy(Rem, 1, P - 1);
      Delete(Rem, 1, P);
    end
    else
    begin
      Part := Rem;
      Rem := '';
    end;
    if Trim(Part) = '' then
      Continue;
    if NormalizeToken(Part, StripSlash) = Target then
    begin
      Removed := True;
      Continue;
    end;
    if OutStr <> '' then
      OutStr := OutStr + ';';
    OutStr := OutStr + Trim(Part);
  end;
  Result := OutStr;
end;

function AddEntryToEnvVar(const VarName, Entry: string; StripSlash, SeedFromSystem: Boolean): Boolean;
var
  Current, SysBase, NewVal: string;
  HasValue: Boolean;
begin
  Result := False;
  HasValue := RegQueryStringValue(EnvRootKey, EnvSubKey, VarName, Current);

  if (not HasValue) and SeedFromSystem and (not IsAdminInstallMode) then
  begin
    // User-PATHEXT darf die System-Erweiterungen (.EXE, .CMD, ...) nicht überschatten.
    if RegQueryStringValue(HKEY_LOCAL_MACHINE, EnvKeyAdmin, VarName, SysBase) and (Trim(SysBase) <> '') then
      Current := SysBase
    else
      Current := DefaultSysPathExt;
  end;

  if ListContainsToken(Current, Entry, StripSlash) then
    Exit;

  if Trim(Current) = '' then
    NewVal := Entry
  else if Current[Length(Current)] = ';' then
    NewVal := Current + Entry
  else
    NewVal := Current + ';' + Entry;

  if RegWriteExpandStringValue(EnvRootKey, EnvSubKey, VarName, NewVal) then
    Result := True;
end;

procedure RemoveEntryFromEnvVar(const VarName, Entry: string; StripSlash, DeleteIfMatchesSystem: Boolean);
var
  Current, NewVal, SysBase: string;
  Removed: Boolean;
begin
  if not RegQueryStringValue(EnvRootKey, EnvSubKey, VarName, Current) then
    Exit;

  NewVal := RemoveFromSemicolonList(Current, Entry, StripSlash, Removed);
  if not Removed then
    Exit;

  if DeleteIfMatchesSystem and (not IsAdminInstallMode) then
  begin
    if RegQueryStringValue(HKEY_LOCAL_MACHINE, EnvKeyAdmin, VarName, SysBase) then
    begin
      if (Trim(NewVal) = '') or (Uppercase(Trim(NewVal)) = Uppercase(Trim(SysBase))) then
      begin
        RegDeleteValue(EnvRootKey, EnvSubKey, VarName);
        Exit;
      end;
    end
    else if Trim(NewVal) = '' then
    begin
      RegDeleteValue(EnvRootKey, EnvSubKey, VarName);
      Exit;
    end;
  end;

  RegWriteExpandStringValue(EnvRootKey, EnvSubKey, VarName, NewVal);
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  AppDir: string;
begin
  if CurStep <> ssPostInstall then
    Exit;

  AppDir := ExpandConstant('{app}');

  if WizardIsTaskSelected('addtopath') then
  begin
    if AddEntryToEnvVar('PATH', AppDir, True, False) then
      RegWriteDWordValue(EnvRootKey, StateKey, 'AddedPath', 1);
  end;

  if WizardIsTaskSelected('assoc\pathext') then
  begin
    // Kind-Task von "assoc": beide Dateizuordnungen (.lua und .wlua) sind garantiert registriert.
    if AddEntryToEnvVar('PATHEXT', '.LUA', False, True) then
      RegWriteDWordValue(EnvRootKey, StateKey, 'AddedPathExtLua', 1);

    if AddEntryToEnvVar('PATHEXT', '.WLUA', False, True) then
      RegWriteDWordValue(EnvRootKey, StateKey, 'AddedPathExtWlua', 1);
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  Flag: Cardinal;
  AppDir: string;
begin
  if CurUninstallStep <> usPostUninstall then
    Exit;

  AppDir := ExpandConstant('{app}');

  if RegQueryDWordValue(EnvRootKey, StateKey, 'AddedPath', Flag) and (Flag = 1) then
    RemoveEntryFromEnvVar('PATH', AppDir, True, False);

  if RegQueryDWordValue(EnvRootKey, StateKey, 'AddedPathExtLua', Flag) and (Flag = 1) then
    RemoveEntryFromEnvVar('PATHEXT', '.LUA', False, True);

  if RegQueryDWordValue(EnvRootKey, StateKey, 'AddedPathExtWlua', Flag) and (Flag = 1) then
    RemoveEntryFromEnvVar('PATHEXT', '.WLUA', False, True);
end;
