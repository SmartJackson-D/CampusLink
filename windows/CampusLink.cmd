@echo off
setlocal DisableDelayedExpansion
cd /d "%~dp0"
where ssh.exe >nul 2>&1 || (echo Please install the Windows OpenSSH client. & pause & exit /b 1)
where powershell.exe >nul 2>&1 || (echo Windows PowerShell is required to validate the router address. & pause & exit /b 1)
set "CL_ROUTER="
set "CL_SSH_PORT=22"
set /p "CL_ROUTER=OpenWrt router IPv4 address: "
set /p "CL_SSH_PORT=SSH port [22]: "
powershell.exe -NoProfile -NonInteractive -Command "if ($env:CL_ROUTER -cnotmatch '\A[0-9]{1,3}(\.[0-9]{1,3}){3}\z' -or $env:CL_SSH_PORT -cnotmatch '\A[1-9][0-9]{0,4}\z' -or [int]$env:CL_SSH_PORT -gt 65535) {exit 1}; try {if (([ipaddress]$env:CL_ROUTER).ToString() -cne $env:CL_ROUTER) {exit 1}} catch {exit 1}; exit 0"
if errorlevel 1 (echo Invalid IP address or port. & pause & exit /b 1)
set "CL_SSH=ssh.exe -p %CL_SSH_PORT% -o ConnectTimeout=8 -o ConnectionAttempts=1"
for /f "tokens=2 delims=:" %%i in ('chcp') do for /f %%j in ("%%i") do set "CL_OLDCP=%%j"
chcp 65001 >nul
:menu
echo.
echo CampusLink 1.3.1 - root@%CL_ROUTER% port %CL_SSH_PORT%
echo Verify your router and SSH host key. SSH asks for your ROUTER password.
echo 1 Install/Upgrade    2 Configure portal    3 Check network    4 Set account
echo 5 Unlock     6 Lock                7 Status           8 History
echo 9 Remove     0 Exit
choice /c 1234567890 /n /m "Choose an action: "
if errorlevel 10 goto done
if errorlevel 9 goto remove
if errorlevel 8 goto history
if errorlevel 7 goto status
if errorlevel 6 goto lock
if errorlevel 5 goto unlock
if errorlevel 4 goto setup
if errorlevel 3 goto check
if errorlevel 2 goto configure
if errorlevel 1 goto install
:done
if defined CL_OLDCP chcp %CL_OLDCP% >nul
exit /b 0
:install
if not exist "campuslink-arm64.tar.gz" (echo Extract the entire ZIP first. & goto menu)
%CL_SSH% -T root@%CL_ROUTER% "set -e; test -r /etc/openwrt_release || { echo 'OpenWrt not detected'; exit 1; }; umask 077; d=$(mktemp -d /tmp/clink.XXXXXX); cd $d; trap 'cd /; rm -rf $d' EXIT; cat > bundle.tgz; tar -xzf bundle.tgz; sh install.sh" < "campuslink-arm64.tar.gz"
goto result
:configure
%CL_SSH% -t root@%CL_ROUTER% "campuslink configure"
goto result
:check
%CL_SSH% -t root@%CL_ROUTER% "campuslink check --text"
goto result
:setup
%CL_SSH% -t root@%CL_ROUTER% "campuslink encrypted-setup"
goto result
:unlock
%CL_SSH% -t root@%CL_ROUTER% "campuslink unlock"
goto result
:lock
%CL_SSH% -t root@%CL_ROUTER% "campuslink lock"
goto result
:status
%CL_SSH% -t root@%CL_ROUTER% "campuslink status --text"
goto result
:history
%CL_SSH% -t root@%CL_ROUTER% "campuslink history --text"
goto result
:remove
choice /m "Remove CampusLink and erase all its settings and encrypted account"
if not "%errorlevel%"=="1" goto menu
%CL_SSH% -t root@%CL_ROUTER% "campuslink-remove --yes"
:result
if errorlevel 1 echo Action failed. Check the messages above.
goto menu
