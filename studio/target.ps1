# With no preset, return the shared output tree above cmake/<preset>.
param([string]$Preset)
$repo = (Resolve-Path "$PSScriptRoot/..").Path
$name = if ($Preset) { $Preset } else { 'sim-zig-cc' }
$config = (Get-Content "$repo/CMakePresets.json" -Raw | ConvertFrom-Json).configurePresets | Where-Object name -eq $name
if (!$config) { throw "Unknown CMake preset $name" }
$path = [IO.Path]::GetFullPath($config.binaryDir.Replace('${sourceDir}', $repo))
if (!$Preset) { $path = Split-Path (Split-Path $path) }
if (!$path.StartsWith("$repo$([IO.Path]::DirectorySeparatorChar)", [StringComparison]::OrdinalIgnoreCase)) { throw 'Invalid build directory' }
$path
