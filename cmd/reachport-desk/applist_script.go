package main

// listAppsScript builds the list of windows the panel and the chat may close.
// The exclusion names are process names, compared case-insensitively by
// PowerShell, and are never offered as closeable: the desktop's own shell
// processes, the NVIDIA overlay and its helper processes, and this program.
// The user's never_close list is appended at run time through LR_NEVER, and
// IsWindowVisible keeps hidden helper windows out of the list.
const listAppsScript = `
if (-not ('LrVis' -as [type])) { Add-Type -TypeDefinition 'using System.Runtime.InteropServices; public class LrVis { [DllImport("user32.dll")] public static extern bool IsWindowVisible(System.IntPtr h); }' }
$ex=@('explorer','TextInputHost','SearchHost','StartMenuExperienceHost','ShellExperienceHost','LockApp','NVIDIA Overlay','NVIDIA Share','nvsphelper','nvsphelper64',$env:LR_SELF)
if ($env:LR_NEVER) { $ex += ($env:LR_NEVER -split ',' | Where-Object { $_ -ne '' }) }
$r=@(Get-Process | Where-Object { $_.MainWindowHandle -ne 0 -and $_.MainWindowTitle -ne '' -and [LrVis]::IsWindowVisible($_.MainWindowHandle) -and ($ex -notcontains $_.ProcessName) } | Select-Object Id,ProcessName,MainWindowTitle)
ConvertTo-Json -InputObject $r -Compress`
