const $ = id => document.getElementById(id);
const video = {hls: $('hlsVideo'), rtc: $('rtcVideo')};
const view = {hls: $('hlsStats'), rtc: $('rtcStats')};
const canvas = document.createElement('canvas');
canvas.width = 640; canvas.height = 48;
const ctx = canvas.getContext('2d', {willReadFrequently: true});
let run, hls, pc, session, controller, timer, callbacks;
let lastReport;

function stats() {
  return {startupMs:null, stalls:0, frames:0, samples:[], lastSample:0, lastTimestamp:0};
}
function summarize(s) {
  const sorted = s.samples.map(x => x.latencyMs).sort((a,b) => a-b);
  const percentile = p => sorted.length ? sorted[Math.ceil(sorted.length*p)-1] : null;
  return {startupMs:s.startupMs, stalls:s.stalls, frames:s.frames, count:sorted.length,
    p50:percentile(.5), p95:percentile(.95), max:sorted.at(-1) ?? null};
}
function timestamp(v) {
  if (v.videoWidth !== 640 || v.videoHeight !== 360) return null;
  ctx.drawImage(v,0,0,640,48,0,0,640,48);
  const data = ctx.getImageData(0,24,640,1).data;
  let bits = '';
  for (let i=0;i<52;i++) bits += data[(i*12+6)*4] > 128 ? '1' : '0';
  if (!bits.startsWith('1010') || !bits.endsWith('0101')) return null;
  const n = parseInt(bits.slice(4,-4),2);
  return n > 1e12 && n < 2e12 ? n : null;
}
function observe(kind, current) {
  const v = video[kind], s = current[kind];
  const tick = () => {
    if (run !== current) return;
    s.frames++;
    if (s.startupMs === null) s.startupMs = Math.round(performance.now()-current.started);
    const now = Date.now();
    if (current.source === 'synthetic' && now-s.lastSample >= 200) {
      const ts = timestamp(v);
      if (ts !== null && ts !== s.lastTimestamp) {
        s.samples.push({at:now, sourceTimestamp:ts, latencyMs:now-ts-current.clockOffset});
        s.lastTimestamp = ts; s.lastSample = now;
      }
    }
    callbacks[kind] = v.requestVideoFrameCallback(tick);
  };
  v.onwaiting = () => {if(run === current && s.startupMs !== null) s.stalls++;};
  callbacks[kind] = v.requestVideoFrameCallback(tick);
}
async function connectRTC(path, signal) {
  const connection = new RTCPeerConnection();
  pc = connection;
  connection.addTransceiver('video',{direction:'recvonly'});
  connection.ontrack = e => {
    if (pc !== connection) return;
    video.rtc.srcObject = new MediaStream([e.track]);
    video.rtc.play().catch(console.error);
  };
  connection.onconnectionstatechange = () => {if (pc === connection) $('status').textContent = 'WebRTC: '+connection.connectionState;};
  await connection.setLocalDescription(await connection.createOffer());
  if (connection.iceGatheringState !== 'complete') {
    await new Promise((resolve,reject) => {
      const cleanup = () => {clearTimeout(timeout);connection.removeEventListener('icegatheringstatechange',change);signal.removeEventListener('abort',abort);};
      const change = () => {if(connection.iceGatheringState === 'complete'){cleanup();resolve();}};
      const abort = () => {cleanup();reject(new DOMException('Stopped','AbortError'));};
      const timeout = setTimeout(() => {cleanup();reject(new Error('ICE gathering timeout'));},10000);
      connection.addEventListener('icegatheringstatechange',change);
      signal.addEventListener('abort',abort,{once:true});
      change();
    });
  }
  const response = await fetch(path,{method:'POST',headers:{'Content-Type':'application/sdp'},body:connection.localDescription.sdp,signal});
  if (!response.ok) throw new Error('WHEP HTTP '+response.status);
  const location = response.headers.get('Location');
  if (!location) throw new Error('WHEP session Location missing');
  const locationUrl = new URL(location,response.url).href;
  if (signal.aborted) {await fetch(locationUrl,{method:'DELETE',keepalive:true});return;}
  session = locationUrl;
  await connection.setRemoteDescription({type:'answer',sdp:await response.text()});
}
async function refresh(current) {
  if (run !== current) return;
  const report = pc ? await pc.getStats().catch(()=>null) : null;
  if (run !== current) return;
  if (report) {
    for (const item of report.values()) {
      if (item.type === 'inbound-rtp' && item.kind === 'video') {
        current.rtc.transport = {packetsLost:item.packetsLost,jitterMs:item.jitter*1000,
          framesDecoded:item.framesDecoded,framesDropped:item.framesDropped,framesPerSecond:item.framesPerSecond,
          jitterBufferMs:item.jitterBufferEmittedCount ? item.jitterBufferDelay*1000/item.jitterBufferEmittedCount : null};
      }
      if(item.type === 'candidate-pair' && item.nominated && item.state === 'succeeded') current.rtc.rttMs = item.currentRoundTripTime*1000;
    }
  }
  for (const k of ['hls','rtc']) {
    view[k].textContent = JSON.stringify({...summarize(current[k]),...(k==='rtc'?{transport:current.rtc.transport,rttMs:current.rtc.rttMs}:{liveOffsetMs:hls?.latency*1000})},null,2);
  }
}
async function start() {
  if(run) return;
  const current = {source:$('source').value,clockOffset:Number($('offset').value),started:performance.now(),startedAt:new Date().toISOString(),hls:stats(),rtc:stats()};
  run=current; controller=new AbortController(); callbacks={};
  $('start').disabled=true; $('stop').disabled=false; $('status').textContent='Connecting…';
  for(const k of ['hls','rtc']) observe(k,current);
  const url = './hls/'+current.source+'/index.m3u8';
  if(Hls.isSupported()) {
    hls = new Hls({lowLatencyMode:true,liveSyncDuration:2,liveMaxLatencyDuration:5,maxLiveSyncPlaybackRate:1.2});
    hls.attachMedia(video.hls);
    hls.loadSource(url);
    hls.on(Hls.Events.MANIFEST_PARSED,()=>video.hls.play().catch(console.error));
    hls.on(Hls.Events.ERROR,(_,e)=>{if(e.fatal && run===current) $('status').textContent='HLS: '+e.details;});
  } else {video.hls.src=url;video.hls.play().catch(console.error);}
  timer=setInterval(()=>refresh(current),1000);
  try {await connectRTC('./whep/'+current.source+'/whep',controller.signal);}
  catch(e) {if(run===current) $('status').textContent=e.message;}
}
function stop() {
  if(!run) return;
  lastReport=run; lastReport.finishedAt=new Date().toISOString(); run=null;
  controller.abort();clearInterval(timer);
  for(const k of ['hls','rtc']) {
    video[k].cancelVideoFrameCallback(callbacks[k]);
    video[k].pause();video[k].srcObject=null;video[k].removeAttribute('src');video[k].load();
  }
  hls?.destroy();hls=null;pc?.close();pc=null;
  if(session) fetch(session,{method:'DELETE',keepalive:true}).catch(console.error);
  session=null;$('start').disabled=false;$('stop').disabled=true;$('status').textContent='Berhenti';
}
$('start').onclick=start;$('stop').onclick=stop;
$('export').onclick=()=>{
  const data=run||lastReport;if(!data)return;
  const blob=new Blob([JSON.stringify({...data,summary:{hls:summarize(data.hls),rtc:summarize(data.rtc)}},null,2)],{type:'application/json'});
  const url=URL.createObjectURL(blob),a=document.createElement('a');a.href=url;a.download='webrtc-lab-'+Date.now()+'.json';a.click();URL.revokeObjectURL(url);
};
window.addEventListener('pagehide',stop);
