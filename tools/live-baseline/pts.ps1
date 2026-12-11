param([ValidateSet('117','118')]$Camera)
$ErrorActionPreference='Stop'
if((Invoke-RestMethod http://127.0.0.1:8090/api/v1/local/round).data.state -in 'PREPARING','RUNNING'){throw 'Round still active'}
$id=((Get-Content local-app/runtime/mediamtx.yml -Raw | ConvertFrom-Json).paths.psobject.Properties | Where-Object {([uri]$_.Value.source).Host -eq "192.168.1.$Camera"}).Name
if(!$id -or @($id).Count -ne 1){throw 'No unique local hub mapping'}
$enc=@('-threads:v','2','-c:v','libx264','-preset','veryfast','-tune','zerolatency','-pix_fmt','yuv420p','-crf','20','-maxrate','6M','-bufsize','12M','-force_key_frames','expr:gte(t,n_forced*2)','-c:a','aac','-b:a','128k','-t','12','-f','framecrc')
$filter='[0:v]scale=1920:1080,split=2[v0][raw];[raw]setpts=PTS-STARTPTS[v1];[0:a]asplit=2[a0][audio];[audio]asetpts=PTS-STARTPTS[a1]'
local-app/bin/ffmpeg.exe -hide_banner -loglevel error -rtsp_transport tcp -timeout 10000000 -i "rtsp://127.0.0.1:8554/$id" -filter_complex $filter -map '[v0]' -map '[a0]' @enc -y ".agent-ctl/p0/pts-$Camera-original.txt" -map '[v1]' -map '[a1]' @enc -y ".agent-ctl/p0/pts-$Camera-normalized.txt" 2>&1 | Where-Object {$_ -match 'POC|RPS|timestamp|corrupt|Error'} | Set-Content ".agent-ctl/p0/pts-$Camera-errors.txt"
if($LASTEXITCODE){throw 'Timestamp comparison failed'}
