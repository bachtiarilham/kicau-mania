$ErrorActionPreference='Stop'
$deadline=(Get-Date).AddHours(1)
$cpuCount=[Environment]::ProcessorCount
$net=[Net.NetworkInformation.NetworkInterface]::GetAllNetworkInterfaces() | Where-Object { $_.OperationalStatus -eq 'Up' -and $_.NetworkInterfaceType -ne 'Loopback' }
while((Get-Date) -lt $deadline -and !(Test-Path stop)){
  $now=[DateTime]::UtcNow.ToString('o')
  $procs=Get-Process -Name 'ffmpeg','mediamtx','api','edge-p0','local-server','kicau-mania-desktop','msedge','ffprobe','node','pwsh' -ErrorAction SilentlyContinue | ForEach-Object { @{$_.Id.ToString()=@($_.ProcessName,$_.CPU,$_.WorkingSet64,$_.PrivateMemorySize64)} }
  $adapters=foreach($nic in $net){$n=$nic.GetIPStatistics();@{id=$nic.Id;rx=$n.BytesReceived;tx=$n.BytesSent;discard=$n.IncomingPacketsDiscarded;errors=$n.IncomingPacketsWithErrors}}
  $gpu=nvidia-smi --query-gpu=utilization.gpu,utilization.encoder,utilization.decoder,memory.used --format=csv,noheader,nounits
  $os=Get-CimInstance Win32_PerfFormattedData_PerfOS_Processor -Filter "Name='_Total'"
  @{at=$now;cores=$cpuCount;cpu=$os.PercentProcessorTime;gpu=$gpu;processes=$procs;network=$adapters} | ConvertTo-Json -Depth 6 -Compress | Add-Content resources.jsonl
  Start-Sleep -Milliseconds 900
}
