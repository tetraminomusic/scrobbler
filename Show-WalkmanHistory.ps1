param(
    [string]$LogPath,
    [string]$TimeZone = 'Russian Standard Time'
)

$ErrorActionPreference = 'Stop'
if (-not $LogPath) {
    $walkman = @([IO.DriveInfo]::GetDrives() | Where-Object {
        $_.IsReady -and $_.VolumeLabel -eq 'WALKMAN'
    })
    if ($walkman.Count -ne 1) {
        throw 'Connect one WALKMAN drive or pass the path to .scrobbler.log with -LogPath.'
    }
    $LogPath = Join-Path $walkman[0].Name '.scrobbler.log'
}

$zone = [TimeZoneInfo]::FindSystemTimeZoneById($TimeZone)
$rows = @(Get-Content -LiteralPath $LogPath -Encoding UTF8)
$utc = $rows -contains '#TZ/UTC'
if (-not $utc) {
    Write-Host "Walkman clock shown as local time in $TimeZone. Check the clock on the player if these dates look wrong."
}

$entries = @(foreach ($line in $rows) {
    if (!$line -or $line.StartsWith('#')) { continue }
    $fields = $line.Split([char]9)
    if ($fields.Count -lt 7 -or $fields[5] -notin @('L','S')) { continue }
    $seconds = 0L
    if (-not [long]::TryParse($fields[6], [ref]$seconds) -or $seconds -le 0) { continue }
    try { $start = [DateTimeOffset]::FromUnixTimeSeconds($seconds) }
    catch [ArgumentOutOfRangeException] { continue }
    if ($utc) {
        $local = [TimeZoneInfo]::ConvertTime($start, $zone)
    } else {
        $wallClock = $start.DateTime
        $local = [DateTimeOffset]::new($wallClock, $zone.GetUtcOffset($wallClock))
    }
    [pscustomobject]@{
        Started = $local.ToString('yyyy-MM-dd HH:mm:ss zzz')
        Artist  = $fields[0]
        Album   = $fields[1]
        Track   = $fields[2]
        Result  = $fields[5]
    }
})
$listened = @($entries | Where-Object Result -eq 'L').Count
Write-Host "Listened: $listened | Skipped: $($entries.Count - $listened)"
$entries | Sort-Object Started | Format-Table -AutoSize
