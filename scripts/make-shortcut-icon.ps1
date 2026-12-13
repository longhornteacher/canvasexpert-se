# Builds the multi-size desktop shortcut icon embedded in the Engine and packaged
# into UserInstall: the psychedelic-pop winged one-eyed book mascot from the WebUI
# background, framed in a bold ink-bordered rounded tile.
# Needs Windows PowerShell 5.1 (System.Drawing):
#   powershell.exe -File scripts\make-shortcut-icon.ps1
param(
    [string]$Source = (Join-Path $PSScriptRoot 'shortcut-icon-source.jpg'),
    [string[]]$Out = @(
        (Join-Path $PSScriptRoot '..\internal\platform\assets\CanvasExpert.ico'),
        (Join-Path $PSScriptRoot 'canvasexpert.ico')
    ),
    # Optional folder for one PNG per size, to inspect the rendered output.
    [string]$PreviewDir
)
Add-Type -AssemblyName System.Drawing
$ErrorActionPreference = 'Stop'

function RoundRect([float]$x, [float]$y, [float]$w, [float]$h, [float]$r) {
    $p = New-Object System.Drawing.Drawing2D.GraphicsPath
    $d = 2 * $r
    $p.AddArc($x, $y, $d, $d, 180, 90)
    $p.AddArc($x + $w - $d, $y, $d, $d, 270, 90)
    $p.AddArc($x + $w - $d, $y + $h - $d, $d, $d, 0, 90)
    $p.AddArc($x, $y + $h - $d, $d, $d, 90, 90)
    $p.CloseFigure()
    return $p
}

function Render([System.Drawing.Image]$src, [int]$S) {
    $bmp = New-Object System.Drawing.Bitmap($S, $S, [System.Drawing.Imaging.PixelFormat]::Format32bppArgb)
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.SmoothingMode = 'AntiAlias'
    $g.InterpolationMode = 'HighQualityBicubic'
    $g.PixelOffsetMode = 'HighQuality'
    $g.CompositingQuality = 'HighQuality'
    $g.Clear([System.Drawing.Color]::Transparent)
    $g.ScaleTransform(($S / 256.0), ($S / 256.0))

    $small = $S -le 24
    $pad = if ($small) { 4.0 } else { 8.0 }
    $border = if ($small) { 11.0 } else { 9.0 }
    $radius = if ($small) { 48.0 } else { 52.0 }
    $inset = $pad + ($border / 2.0)
    $tile = RoundRect $inset $inset (256.0 - 2.0 * $inset) (256.0 - 2.0 * $inset) ($radius - ($border / 2.0))

    # Slight zoom at tiny sizes so the winged one-eyed book stays recognizable at 16-24 px.
    $cropFrac = if ($small) { 0.08 } else { 0.0 }
    $srcX = [int][Math]::Round($src.Width * $cropFrac)
    $srcY = [int][Math]::Round($src.Height * ($cropFrac * 1.1))
    $srcW = [int][Math]::Round($src.Width * (1.0 - 2.0 * $cropFrac))
    $srcH = [int][Math]::Round($src.Height * (1.0 - 2.0 * $cropFrac))

    $attrs = New-Object System.Drawing.Imaging.ImageAttributes
    $attrs.SetWrapMode([System.Drawing.Drawing2D.WrapMode]::TileFlipXY)

    $g.SetClip($tile)
    $destRect = New-Object System.Drawing.Rectangle([int]$pad, [int]$pad, [int](256 - 2 * $pad), [int](256 - 2 * $pad))
    $g.DrawImage($src, $destRect, $srcX, $srcY, $srcW, $srcH, [System.Drawing.GraphicsUnit]::Pixel, $attrs)
    $g.ResetClip()

    # Bold black ink outline matching the psychedelic-pop WebUI art.
    $pen = New-Object System.Drawing.Pen([System.Drawing.Color]::FromArgb(255, 17, 17, 17), $border)
    $pen.LineJoin = 'Round'
    $g.DrawPath($pen, $tile)

    $pen.Dispose()
    $attrs.Dispose()
    $tile.Dispose()
    $g.Dispose()
    return $bmp
}

$sourcePath = [IO.Path]::GetFullPath($Source)
if (-not (Test-Path -LiteralPath $sourcePath)) {
    throw "Shortcut icon source image not found: $sourcePath"
}
$srcImg = [System.Drawing.Image]::FromFile($sourcePath)

$sizes = 16, 20, 24, 32, 40, 48, 64, 128, 256
$pngs = @()
try {
    if ($PreviewDir) {
        New-Item -ItemType Directory -Force -Path $PreviewDir | Out-Null
    }
    foreach ($s in $sizes) {
        $bmp = Render $srcImg $s
        $ms = New-Object System.IO.MemoryStream
        $bmp.Save($ms, [System.Drawing.Imaging.ImageFormat]::Png)
        if ($PreviewDir) {
            $bmp.Save((Join-Path $PreviewDir "icon-$s.png"), [System.Drawing.Imaging.ImageFormat]::Png)
        }
        $bmp.Dispose()
        $pngs += , $ms.ToArray()
        $ms.Dispose()
    }
} finally {
    $srcImg.Dispose()
}

# Build ICO container with PNG-compressed entries (supported since Windows Vista).
$icoMs = New-Object System.IO.MemoryStream
$bw = New-Object System.IO.BinaryWriter($icoMs)
$bw.Write([uint16]0); $bw.Write([uint16]1); $bw.Write([uint16]$sizes.Count)
$offset = 6 + 16 * $sizes.Count
for ($i = 0; $i -lt $sizes.Count; $i++) {
    $s = $sizes[$i]; $b = if ($s -ge 256) { 0 } else { $s }
    $bw.Write([byte]$b); $bw.Write([byte]$b); $bw.Write([byte]0); $bw.Write([byte]0)
    $bw.Write([uint16]1); $bw.Write([uint16]32)
    $bw.Write([uint32]$pngs[$i].Length); $bw.Write([uint32]$offset)
    $offset += $pngs[$i].Length
}
foreach ($p in $pngs) { $bw.Write($p) }
$bw.Flush()
$icoBytes = $icoMs.ToArray()
$bw.Close()

foreach ($target in $Out) {
    $full = [IO.Path]::GetFullPath($target)
    New-Item -ItemType Directory -Force -Path ([IO.Path]::GetDirectoryName($full)) | Out-Null
    [System.IO.File]::WriteAllBytes($full, $icoBytes)
}
