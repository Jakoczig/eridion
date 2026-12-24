$ErrorActionPreference = 'Stop'
$fixture = Join-Path $PSScriptRoot 'fixture'
$binary = Join-Path $PSScriptRoot 'eridion-g4a.exe'
if (!(Test-Path -LiteralPath $binary -PathType Leaf) -or !(Test-Path -LiteralPath $fixture -PathType Container)) {
    throw 'Extract the complete G4A preview archive before running this script.'
}
$trial = Join-Path ([IO.Path]::GetTempPath()) ('eridion-g4a-' + [Guid]::NewGuid().ToString('N'))
$journal = New-Item -ItemType Directory -Path (Join-Path $trial 'journal') -Force
$profile = New-Item -ItemType Directory -Path (Join-Path $trial 'profile') -Force
Copy-Item -LiteralPath (Join-Path $fixture 'replay.jsonl') -Destination (Join-Path $journal.FullName 'Journal.20260101.01.log')
foreach ($item in @('NavRoute.json', 'Status.json', 'Cargo.json')) {
    Copy-Item -LiteralPath (Join-Path $fixture $item) -Destination $journal.FullName
}
Write-Host "Disposable G4A data: $trial"
& $binary --data-dir $profile.FullName --journal-dir $journal.FullName
exit $LASTEXITCODE
