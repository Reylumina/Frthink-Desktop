param(
  [Parameter(Mandatory=$true)][string]$Src,
  [Parameter(Mandatory=$true)][string]$Dst,
  [Parameter(Mandatory=$true)][int]$Left,
  [Parameter(Mandatory=$true)][int]$Top,
  [Parameter(Mandatory=$true)][int]$CropWidth,
  [Parameter(Mandatory=$true)][int]$CropHeight,
  [int]$Scale = 2
)
Add-Type -AssemblyName System.Drawing
$bmp = [System.Drawing.Bitmap]::FromFile($Src)
$rect = New-Object System.Drawing.Rectangle($Left, $Top, $CropWidth, $CropHeight)
$crop = $bmp.Clone($rect, $bmp.PixelFormat)
$big = New-Object System.Drawing.Bitmap(($CropWidth * $Scale), ($CropHeight * $Scale))
$g = [System.Drawing.Graphics]::FromImage($big)
$g.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::NearestNeighbor
$g.PixelOffsetMode = [System.Drawing.Drawing2D.PixelOffsetMode]::Half
$g.DrawImage($crop, 0, 0, ($CropWidth * $Scale), ($CropHeight * $Scale))
$big.Save($Dst, [System.Drawing.Imaging.ImageFormat]::Png)
$g.Dispose(); $big.Dispose(); $crop.Dispose(); $bmp.Dispose()
