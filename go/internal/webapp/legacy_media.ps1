# DAEDALUS v2.2.0 system-media-session.js, 06a69635623c5bfacff51785a33fbb5f09948c9d
param([string]$Action = 'get')

$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false)
$OutputEncoding = [Console]::OutputEncoding

function AwaitWinRt($Operation, [Type]$ResultType) {
  $asTask = [System.WindowsRuntimeSystemExtensions].GetMethods() |
    Where-Object { $_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetParameters().Count -eq 1 } |
    Select-Object -First 1

  $netTask = $asTask.MakeGenericMethod($ResultType).Invoke($null, @($Operation))
  $netTask.Wait(-1) | Out-Null
  return $netTask.Result
}

function Get-FriendlyAppName([string]$AppId) {
  if ([string]::IsNullOrWhiteSpace($AppId)) { return $null }
  $leaf = [System.IO.Path]::GetFileName($AppId)
  if ($leaf -match '\.exe$') { return [System.IO.Path]::GetFileNameWithoutExtension($leaf) }
  if ($leaf -match '!') { return ($leaf -split '!')[-1] }
  return $leaf
}

function Get-Seconds($TimeSpanValue) {
  if ($null -eq $TimeSpanValue) { return 0 }
  try { return [math]::Round([double]$TimeSpanValue.TotalSeconds, 3) } catch { return 0 }
}

function Build-SessionSummary($Session, $PropsType) {
  if ($null -eq $Session) { return $null }

  $playbackInfo = $Session.GetPlaybackInfo()
  $timeline = $Session.GetTimelineProperties()
  $controls = $playbackInfo.Controls
  $props = $null
  try {
    $props = AwaitWinRt ($Session.TryGetMediaPropertiesAsync()) $PropsType
  } catch {}

  $canSeek = $false
  try { $canSeek = [bool]$controls.IsPlaybackPositionEnabled } catch {}

  return [ordered]@{
    appId = $Session.SourceAppUserModelId
    appName = Get-FriendlyAppName $Session.SourceAppUserModelId
    title = if ($props) { $props.Title } else { $null }
    artist = if ($props) { $props.Artist } else { $null }
    album = if ($props) { $props.AlbumTitle } else { $null }
    albumArtist = if ($props) { $props.AlbumArtist } else { $null }
    trackNumber = if ($props) { $props.TrackNumber } else { $null }
    playbackStatus = $playbackInfo.PlaybackStatus.ToString()
    controls = [ordered]@{
      canPlay = [bool]$controls.IsPlayEnabled
      canPause = [bool]$controls.IsPauseEnabled
      canNext = [bool]$controls.IsNextEnabled
      canPrevious = [bool]$controls.IsPreviousEnabled
      canSeek = $canSeek
    }
    timeline = [ordered]@{
      positionSeconds = Get-Seconds $timeline.Position
      startSeconds = Get-Seconds $timeline.StartTime
      endSeconds = Get-Seconds $timeline.EndTime
      minSeekSeconds = Get-Seconds $timeline.MinSeekTime
      maxSeekSeconds = Get-Seconds $timeline.MaxSeekTime
    }
  }
}

try {
  Add-Type -AssemblyName System.Runtime.WindowsRuntime

  $managerType = [Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager, Windows.Media.Control, ContentType=WindowsRuntime]
  $propsType = [Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties, Windows.Media.Control, ContentType=WindowsRuntime]

  $manager = AwaitWinRt ($managerType::RequestAsync()) $managerType
  $currentSession = $manager.GetCurrentSession()

  switch ($Action) {
    'playPause' {
      if ($currentSession) {
        $status = $currentSession.GetPlaybackInfo().PlaybackStatus.ToString()
        if ($status -eq 'Playing') {
          $null = AwaitWinRt ($currentSession.TryPauseAsync()) ([bool])
        } else {
          $null = AwaitWinRt ($currentSession.TryPlayAsync()) ([bool])
        }
        Start-Sleep -Milliseconds 150
        $currentSession = $manager.GetCurrentSession()
      }
    }
    'play' {
      if ($currentSession) {
        $null = AwaitWinRt ($currentSession.TryPlayAsync()) ([bool])
        Start-Sleep -Milliseconds 150
        $currentSession = $manager.GetCurrentSession()
      }
    }
    'pause' {
      if ($currentSession) {
        $null = AwaitWinRt ($currentSession.TryPauseAsync()) ([bool])
        Start-Sleep -Milliseconds 150
        $currentSession = $manager.GetCurrentSession()
      }
    }
    'next' {
      if ($currentSession) {
        $null = AwaitWinRt ($currentSession.TrySkipNextAsync()) ([bool])
        Start-Sleep -Milliseconds 225
        $currentSession = $manager.GetCurrentSession()
      }
    }
    'previous' {
      if ($currentSession) {
        $null = AwaitWinRt ($currentSession.TrySkipPreviousAsync()) ([bool])
        Start-Sleep -Milliseconds 225
        $currentSession = $manager.GetCurrentSession()
      }
    }
  }

  $sessions = @()
  foreach ($candidate in $manager.GetSessions()) {
    $summary = Build-SessionSummary $candidate $propsType
    if ($summary) {
      $summary.isCurrent = $currentSession -ne $null -and $candidate.SourceAppUserModelId -eq $currentSession.SourceAppUserModelId
      $sessions += $summary
    }
  }

  $result = [ordered]@{
    supported = $true
    available = $currentSession -ne $null
    current = Build-SessionSummary $currentSession $propsType
    sessions = $sessions
    error = $null
  }

  $result | ConvertTo-Json -Depth 6 -Compress
} catch {
  [ordered]@{
    supported = $false
    available = $false
    current = $null
    sessions = @()
    error = $_.Exception.Message
  } | ConvertTo-Json -Depth 6 -Compress
}

