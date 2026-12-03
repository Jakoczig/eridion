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

function Get-AlbumArtwork($Thumbnail) {
  if ($null -eq $Thumbnail) { return $null }
  $stream = $null
  $reader = $null
  try {
    $streamType = [Windows.Storage.Streams.IRandomAccessStreamWithContentType, Windows.Storage.Streams, ContentType=WindowsRuntime]
    $stream = AwaitWinRt ($Thumbnail.OpenReadAsync()) $streamType
    if ($stream.Size -lt 1 -or $stream.Size -gt 49152 -or $stream.ContentType -notin @('image/jpeg', 'image/png')) { return $null }
    $readerType = [Windows.Storage.Streams.DataReader, Windows.Storage.Streams, ContentType=WindowsRuntime]
    $reader = $readerType::new($stream.GetInputStreamAt(0))
    $size = [uint32]$stream.Size
    if ((AwaitWinRt ($reader.LoadAsync($size)) ([uint32])) -ne $size) { return $null }
    $bytes = New-Object byte[] $size
    $reader.ReadBytes($bytes)
    return ('data:' + $stream.ContentType + ';base64,' + [Convert]::ToBase64String($bytes))
  } catch {
    return $null
  } finally {
    if ($reader) { $reader.Dispose() }
    if ($stream) { $stream.Dispose() }
  }
}

function Build-SessionSummary($Session, $PropsType, [bool]$IncludeArtwork = $false) {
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
    albumArtUrl = if ($IncludeArtwork -and $props) { Get-AlbumArtwork $props.Thumbnail } else { $null }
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

  # ERIDION G4G AUD-06: a press applies only to the application the displays
  # were shown. A session change since then refuses the press without acting.
  if ($Action -ne 'get') {
    $expected = $env:ERIDION_MEDIA_EXPECTED_APP
    if ([string]::IsNullOrEmpty($expected) -or $null -eq $currentSession -or $currentSession.SourceAppUserModelId -ne $expected) {
      [ordered]@{ supported = $true; available = $null -ne $currentSession; current = $null; sessions = @(); error = 'session_changed' } | ConvertTo-Json -Depth 3 -Compress
      return
    }
    # Windows identifies sessions only by application. With several sessions
    # of the same application the intended one cannot be proven: refuse.
    $same = @($manager.GetSessions() | Where-Object { $_.SourceAppUserModelId -eq $expected }).Count
    if ($same -gt 1) {
      [ordered]@{ supported = $true; available = $true; current = $null; sessions = @(); error = 'session_ambiguous' } | ConvertTo-Json -Depth 3 -Compress
      return
    }
  }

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
    current = Build-SessionSummary $currentSession $propsType $true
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

