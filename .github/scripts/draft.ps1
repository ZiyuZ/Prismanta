# The local recipe builds once. The manual workflow supplies its Windows artifact.
[CmdletBinding()]
param([string]$NotesFile, [string]$PackageDir)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$repo = 'ZiyuZ/Prismanta'
$sha = git rev-parse HEAD
$version = (Get-Content -LiteralPath studio/release/VERSION -Raw).Trim()
if ($version -cnotmatch '^\d+\.\d+\.\d+$') { throw 'Invalid release version' }
$tag = "v$version"
$name = "Prismanta-Studio-$version-windows-x64.zip"
$notes = @('--generate-notes')
if ($NotesFile) {
    if (!(Get-Content -LiteralPath $NotesFile -Raw).Trim()) { throw 'Empty release notes' }
    $notes = @('--notes-file', (Resolve-Path -LiteralPath $NotesFile).Path)
}

function Assert-PrismantaReleaseSource {
    if ((git rev-parse HEAD) -cne $sha -or (git status --porcelain)) {
        throw 'Build from a clean checkout without changing HEAD.'
    }
    $refs = git ls-remote --refs "https://github.com/$repo.git" refs/heads/main "refs/tags/$tag"
    if ($refs -cnotcontains "$sha`trefs/heads/main") { throw 'HEAD must match the pushed main commit.' }
    if (@($refs).Count -ne 1) { throw "Tag $tag already exists." }
}

Assert-PrismantaReleaseSource
$existing = gh release list --repo $repo --limit 100 --json tagName --jq '.[].tagName'
if ($existing -ccontains $tag) { throw "Release or draft $tag already exists." }
if (!$PackageDir) {
    ./.github/scripts/package.ps1 -Release
    $PackageDir = Join-Path (./studio/target.ps1) "packages/release/$tag"
    Assert-PrismantaReleaseSource
}

$zip = Join-Path $PackageDir $name
$hash = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash
if ((Get-Content -LiteralPath "$zip.sha256" -Raw).Trim() -ne "$hash  $name") {
    throw "Invalid checksum for $name"
}

# Pin the draft to this commit even if main moves before publication.
gh release create $tag --repo $repo --draft --target $sha --title "Prismanta for LUMIX G100D $tag" @notes $zip "$zip.sha256"
$draft = gh release view $tag --repo $repo --json isDraft,targetCommitish,assets | ConvertFrom-Json
if (!$draft.isDraft -or $draft.targetCommitish -cne $sha -or $draft.assets.Count -ne 2) {
    throw "Unexpected draft for $tag. Review it before publishing."
}
foreach ($file in $zip,"$zip.sha256") {
    $asset = $draft.assets | Where-Object name -CEQ (Split-Path -Leaf $file)
    if ($asset.state -ne 'uploaded' -or $asset.digest -ne "sha256:$((Get-FileHash -LiteralPath $file).Hash)") {
        throw "Check the uploaded asset before publishing: $file"
    }
}
