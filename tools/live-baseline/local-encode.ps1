param([ValidateSet('117','118')]$Camera)
$ErrorActionPreference='Stop'
if((Invoke-RestMethod http://127.0.0.1:8090/api/v1/local/round).data.state -in 'PREPARING','RUNNING'){throw 'Round still active'}
$id=((Get-Content local-app/runtime/mediamtx.yml -Raw | ConvertFrom-Json).paths.psobject.Properties | Where-Object {([uri]$_.Value.source).Host -eq "192.168.1.$Camera"}).Name
if(!$id -or @($id).Count -ne 1){throw 'No unique local hub mapping'}
$start=[datetime]::UtcNow
local-app/bin/ffmpeg.exe -hide_banner -loglevel error -rtsp_transport tcp -timeout 10000000 -i "rtsp://127.0.0.1:8554/$id" -map 0:v:0 -map '0:a:0?' -vf "scale=w='min(iw,1920)':h='min(ih,1080)':force_original_aspect_ratio=decrease:force_divisible_by=2" -threads:v 2 -c:v libx264 -preset veryfast -tune zerolatency -pix_fmt yuv420p -crf 20 -maxrate 6M -bufsize 12M -force_key_frames 'expr:gte(t,n_forced*2)' -c:a aac -b:a 128k -progress pipe:1 -nostats -stats_period 0.5 -t 25 -f flv -y NUL | ForEach-Object { "$(([datetime]::UtcNow-$start).TotalMilliseconds.ToString('F0')) $_" } | Set-Content ".agent-ctl/p0/local-$Camera.txt"
if($LASTEXITCODE){throw 'Benchmark failed'}
Get-Content ".agent-ctl/p0/local-$Camera.txt" -Tail 12
