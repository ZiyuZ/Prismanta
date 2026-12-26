# The preset defines the common output tree for host tools and firmware.
$preset = (Get-Content "$PSScriptRoot/../CMakePresets.json" -Raw | ConvertFrom-Json).configurePresets | Where-Object name -eq 'sim-zig-cc'
$repo = (Resolve-Path "$PSScriptRoot/..").Path
$build = $preset.binaryDir.Replace('${sourceDir}', $repo)
$root = [IO.Path]::GetFullPath((Split-Path (Split-Path $build)))
if (!$root.StartsWith("$repo\", [StringComparison]::OrdinalIgnoreCase)) { throw 'Invalid build directory' }
$root
