# What runs a command the agent gave, read from standard input, in Windows
# PowerShell 5.1. shell_windows.go puts the values between @ signs. No
# double quote here: it goes on PowerShell's own command line.
& {
  # Its own modules first: started from PowerShell 7, it is told 7's.
  $env:PSModulePath = $PSHOME + '\Modules;' + $env:PSModulePath
  $utf8 = New-Object Text.UTF8Encoding $false
  [Console]::OutputEncoding = $utf8
  $global:OutputEncoding = $utf8
  $global:ProgressPreference = 'SilentlyContinue'
  foreach ($n in 'Get-Content', 'Set-Content', 'Add-Content', 'Out-File', 'Import-Csv', 'Export-Csv', 'Select-String') {
    $global:PSDefaultParameterValues[$n + ':Encoding'] = 'utf8'
  }
  # The page as it is, not read by Internet Explorer, which is not there.
  foreach ($n in 'Invoke-WebRequest', 'Invoke-RestMethod') { $global:PSDefaultParameterValues[$n + ':UseBasicParsing'] = $true }
  $command = (New-Object IO.StreamReader ([Console]::OpenStandardInput()), $utf8).ReadToEnd()

  # In the sandbox, PowerShell finds a folder's name by looking at all those
  # above, up to C:\, which no sandbox may see: it could not even enter the
  # working directory. So the folder that holds it is a drive (RingilAt:) for
  # the commands that go somewhere, and it is one itself (RingilIn:) for
  # those that delete, move and rename, and another disk C: is RingilC:.
  # They are never shown: what tells where we are tells the whole path, and
  # shellOutput puts it in the rest.
  $global:RingilRoot = @ROOT@
  if ($RingilRoot) {
    # PowerShell 5.1 on Windows 10 may default to TLS 1.0 without strong
    # crypto. 0 is the system's own choice, 1.3 included: left as it is.
    if ([int][Net.ServicePointManager]::SecurityProtocol) {
      [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    }
    # .NET does not read the variable, as other programs do.
    if ($env:HTTP_PROXY) { [Net.WebRequest]::DefaultWebProxy = New-Object Net.WebProxy $env:HTTP_PROXY }
    # Windows' curl refuses a site when it cannot ask whether its certificate
    # was revoked, and here it cannot: it goes on, as it does elsewhere.
    if ($env:HTTP_PROXY -and -not $env:CURL_HOME) {
      $env:CURL_HOME = [IO.Path]::GetTempPath()
      [IO.File]::WriteAllText($env:CURL_HOME + '_curlrc', 'ssl-revoke-best-effort')
    }
    $global:RingilRoot = $RingilRoot.TrimEnd('\')
    $global:RingilAbove = [IO.Path]::GetDirectoryName($RingilRoot).TrimEnd('\')
    $null = New-PSDrive -Name RingilAt -PSProvider FileSystem -Root ($RingilAbove + '\') -Scope Global
    $null = New-PSDrive -Name RingilIn -PSProvider FileSystem -Root $RingilRoot -Scope Global

    # A folder's name as -Path takes it, its [ ] no wildcards.
    function global:Ringil-Name([string]$name, $key) {
      if ($key -eq 'Path') { [Management.Automation.WildcardPattern]::Escape($name) } else { $name }
    }
    # Where a command that goes somewhere is sent; key: the parameter p is.
    function global:Ringil-Enter([string]$p, $key) {
      Set-StrictMode -Off
      $q = ($p -replace '^(Microsoft\.PowerShell\.Core\\)?FileSystem::', '').Replace('/', '\')
      if ($q -eq $RingilRoot.Substring(0, 2)) { $q = $RingilRoot } # cd C:
      if ($q -notmatch '^[a-z]:\\') { return $p }
      $q = $q.TrimEnd('\') + '\'
      if ($q.StartsWith($RingilRoot + '\', 'OrdinalIgnoreCase')) {
        return ('RingilAt:\' + (Ringil-Name ([IO.Path]::GetFileName($RingilRoot)) $key) + $q.Substring($RingilRoot.Length)).TrimEnd('\')
      }
      if ($q.StartsWith($RingilAbove + '\', 'OrdinalIgnoreCase')) { return 'RingilAt:\' + $q.Substring($RingilAbove.Length + 1).TrimEnd('\') }
      $drive = 'Ringil' + $q.Substring(0, 1).ToUpper()
      if (-not (Get-PSDrive $drive -ErrorAction SilentlyContinue)) { $null = New-PSDrive -Name $drive -PSProvider FileSystem -Root $q.Substring(0, 3) -Scope Global }
      $drive + ':\' + $q.Substring(3).TrimEnd('\')
    }
    # The folder we are in, among files.
    function global:Ringil-At { [string](Microsoft.PowerShell.Management\Get-Location -PSProvider FileSystem).ProviderPath.TrimEnd('\') }
    # The whole path of p. As -Path takes it, only what p itself says holds
    # wildcards, not the [ ] of the folders we are in; and what is no file is
    # told by its provider, whatever the current location.
    function global:Ringil-Full([string]$p, $key) {
      $provider = $null; $drive = $null
      $p = $p -replace '^\\\\\?\\(?=[a-z]:)', '' # \\?\C:\x
      $full = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($p, [ref]$provider, [ref]$drive)
      if ($provider.Name -ne 'FileSystem') {
        if ($provider.Name -eq 'Variable' -and $full -notmatch ':') { $full = 'global:' + $full }
        return [string]$provider + '::' + $full
      }
      for ($in = Ringil-At; $in; $in = [IO.Path]::GetDirectoryName($in)) {
        if (($full + '\').StartsWith($in.TrimEnd('\') + '\', 'OrdinalIgnoreCase')) { return (Ringil-Name $in $key) + $full.Substring($in.Length) }
      }
      $full
    }
    # Where a command that changes items finds p.
    function global:Ringil-Item([string]$p, $key) {
      Set-StrictMode -Off
      $full = Ringil-Full $p $key
      foreach ($root in $RingilRoot, (Ringil-Name $RingilRoot 'Path')) {
        if (($full + '\').StartsWith($root + '\', 'OrdinalIgnoreCase')) { return 'RingilIn:\' + $full.Substring($root.Length).TrimStart('\') }
      }
      $full
    }
    # A location as PowerShell tells it, by its whole path.
    function global:Ringil-Shown($info) {
      Set-StrictMode -Off
      if ($info.Provider.Name -ne 'FileSystem') { return $info }
      $full = $info.ProviderPath
      $drive = Get-PSDrive $full.Substring(0, 1) -ErrorAction SilentlyContinue
      if (-not $drive -or $full -notmatch '^[a-z]:\\') { return $info }
      $made = New-Object object[] 4
      $made[0] = $drive.PSObject.BaseObject; $made[1] = $drive.Provider.PSObject.BaseObject
      $made[2] = $full.Substring(3); $made[3] = $ExecutionContext.SessionState
      [Management.Automation.PathInfo].GetConstructors('NonPublic, Instance')[0].Invoke($made)
    }
    # wrap puts a function before a cmdlet, with its parameters: what it is
    # given goes through fix; before and after run around it. Its errors
    # are the function's own, so that $? and -ErrorAction hold as ever. Not
    # a closure: that has a module's own stack for Push-Location.
    $wrap = {
      param($name, $fix, $keys, $before, $after, $emit)
      $full = 'Microsoft.PowerShell.Management\' + $name
      $meta = New-Object Management.Automation.CommandMetaData (Get-Command $full)
      $text = [Management.Automation.ProxyCommand]::GetCmdletBindingAttribute($meta) + ' param(' + [Management.Automation.ProxyCommand]::GetParamBlock($meta) + @'
) process {
  Set-StrictMode -Off
  $given = @{}
  foreach ($k in $PSBoundParameters.Keys) { $given[$k] = $PSBoundParameters[$k] }
  foreach ($k in @KEYS@) {
    if ($given.ContainsKey($k)) {
      $v = $given[$k]
      if ($v -is [array]) { $given[$k] = @($v | ForEach-Object { @FIX@ $_ $k }) } elseif ($v) { $given[$k] = @FIX@ $v $k }
    }
  }
  $kept = $null
  if ($given['ErrorVariable']) { $kept = $ExecutionContext.SessionState.PSVariable.GetValue($given['ErrorVariable'].TrimStart('+')) }
  $told = $kept.Count; $before = $global:Error.Count
  foreach ($k in 'ErrorAction', 'ErrorVariable', 'OutVariable', 'OutBuffer', 'PipelineVariable') { $given.Remove($k) }
  $how = if ($ErrorActionPreference -eq 'Stop') { 'Stop' } else { 'Continue' }
  $done = $null; $bad = $null
  @BEFORE@
  try { $done = @CMDLET@ @given -ErrorAction $how 2>&1 } catch { $bad = $_ } finally { @AFTER@ }
  while ($global:Error.Count -gt $before) { $global:Error.RemoveAt(0) }
  while ($kept.Count -gt $told) { $kept.RemoveAt($kept.Count - 1) }
  foreach ($d in $done) {
    if ($d -is [Management.Automation.ErrorRecord]) { $PSCmdlet.WriteError((Ringil-Error $d)) } else { @EMIT@ }
  }
  if ($bad -and $how -eq 'Stop') { $PSCmdlet.WriteError((Ringil-Error $bad)) } # it ends the script, not the statement alone
  elseif ($bad) { $PSCmdlet.ThrowTerminatingError((Ringil-Error $bad)) }
}
'@
      $list = ($keys | ForEach-Object { [char]39 + $_ + [char]39 }) -join ','
      $text = $text.Replace('@KEYS@', '@(' + $list + ')').Replace('@FIX@', $fix).Replace('@BEFORE@', $before).Replace('@AFTER@', $after).Replace('@EMIT@', $emit).Replace('@CMDLET@', $full)
      Set-Item ('function:global:' + $name) ([scriptblock]::Create($text))
    }
    # An error as its caller's, not told by the function's own lines.
    function global:Ringil-Error($e) {
      New-Object Management.Automation.ErrorRecord $e.Exception, ($e.FullyQualifiedErrorId -split ',')[0], $e.CategoryInfo.Category, $e.TargetObject
    }
    $here = '$global:PWD = Ringil-Shown (Microsoft.PowerShell.Management\Get-Location)'
    foreach ($n in 'Set-Location', 'Push-Location') { & $wrap $n 'Ringil-Enter' @('Path', 'LiteralPath') '' $here 'Ringil-Shown $d' }
    & $wrap 'Pop-Location' 'Ringil-Enter' @() '' $here 'Ringil-Shown $d'
    & $wrap 'Get-Location' 'Ringil-Enter' @() '' '' 'if ($d -is [Management.Automation.PathInfo]) { Ringil-Shown $d } else { $d }'
    & $wrap 'Resolve-Path' 'Ringil-Enter' @() '' '' 'if ($d -is [Management.Automation.PathInfo]) { Ringil-Shown $d } else { $d }'
    # From Env:, or the cmdlet itself looks whether we are in the item, and
    # above it. That is looked at here.
    $away = 'if (Ringil-Within $given) { $PSCmdlet.ThrowTerminatingError((Ringil-InUse)) }
      Microsoft.PowerShell.Management\Push-Location Env: -StackName Ringil'
    $back = 'Microsoft.PowerShell.Management\Pop-Location -StackName Ringil; ' + $here
    function global:Ringil-Within($given) {
      for ($in = Ringil-At; $in; $in = [IO.Path]::GetDirectoryName($in)) {
        $leaf = [IO.Path]::GetFileName($in)
        if (@($given['Exclude'] | Where-Object { $_ -and $leaf -like $_ })) { continue }
        foreach ($k in 'Path', 'LiteralPath') {
          foreach ($p in $given[$k]) {
            if ($p -like 'RingilIn:\*') { $p = (Ringil-Name $RingilRoot $k) + $p.Substring(9) }
            $p = $p.TrimEnd('\')
            if ($p.Split('\').Count -ne $in.Split('\').Count) { continue }
            if ($p -eq $in -or ($k -eq 'Path' -and $in -like $p)) { return $true }
          }
        }
      }
      $false
    }
    function global:Ringil-InUse {
      New-Object Management.Automation.ErrorRecord (New-Object InvalidOperationException 'The folder is in use: commands are running in it. Go to another one first.'), 'InUse', 'InvalidOperation', $null
    }
    foreach ($n in 'Remove-Item', 'Rename-Item') { & $wrap $n 'Ringil-Item' @('Path', 'LiteralPath') $away $back '$d' }
    $to = 'if (-not $given.ContainsKey(''Destination'')) { $given[''Destination''] = Ringil-Item (Ringil-At) }; '
    & $wrap 'Move-Item' 'Ringil-Item' @('Path', 'LiteralPath', 'Destination') ($to + $away) $back '$d'
    Set-Location -LiteralPath ($RingilRoot + '\' + @START@)
  }
  else { Set-Location -LiteralPath ([Environment]::CurrentDirectory) } # a [ in its name sent PowerShell elsewhere

  # As a file, so that exit ends the command and not what it printed. Read
  # first as it is: a mistake in it is told by its own lines.
  try { $null = [scriptblock]::Create($command) }
  catch {
    [Console]::Error.WriteLine($_.Exception.InnerException.Message)
    $command = 'exit 1'
  }
  $command += [char]10 + [char]10 + '$global:RingilOK = $?'
  if (@('AllSigned', 'Restricted') -contains (Get-ExecutionPolicy)) { $global:RingilRun = [scriptblock]::Create($command) } # a company's policy
  else {
    $global:RingilRun = [IO.Path]::Combine([IO.Path]::GetTempPath(), @FILE@)
    [IO.File]::WriteAllText($RingilRun, $command, (New-Object Text.UTF8Encoding $true))
  }
}
$RingilOK = $null
. $RingilRun
$RingilDone = $?
& {
  Set-StrictMode -Off
  $ErrorActionPreference = 'Continue'
  # RingilOK: the last statement's success; none when the command left by
  # exit or by an error. A program that wrote to a redirected 2> is no
  # failure, though PowerShell 5.1 says so: its own status is.
  $native = $RingilOK -eq $false -and $Error.Count -and $Error[0].FullyQualifiedErrorId -like 'NativeCommandError*'
  if ($RingilOK -or (($native -or ($null -eq $RingilOK -and $RingilDone)) -and -not $LASTEXITCODE)) { $Host.SetShouldExit(0) }
  elseif ($LASTEXITCODE) { $Host.SetShouldExit($LASTEXITCODE) }
  else { $Host.SetShouldExit(1) }
}
