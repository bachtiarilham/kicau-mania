const {spawn} = require('node:child_process');
const {setTimeout:delay} = require('node:timers/promises');
const assert = require('node:assert/strict');
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');

async function browserSmoke() {
  if (!process.env.PLAYWRIGHT_CORE || !process.env.BROWSER || !process.env.HLS_SCRIPT) return;
  const {chromium} = require(process.env.PLAYWRIGHT_CORE);
  const contentTypes = {'.html':'text/html','.js':'text/javascript','.css':'text/css'};
  const server = http.createServer(async (req,res) => {
    try {
      const [prefix,...rest] = req.url.slice(1).split('/');
      if (prefix === 'hls' || prefix === 'whep') {
        const upstream = 'http://127.0.0.1:'+(prefix==='hls'?18888:18889)+'/'+rest.join('/');
        const headers = {...req.headers}; delete headers.host;
        const response = await fetch(upstream,{method:req.method,headers,body:['GET','HEAD'].includes(req.method)?undefined:req,duplex:'half'});
        const responseHeaders = Object.fromEntries(response.headers.entries());
        if (responseHeaders.location) responseHeaders.location = '/'+prefix+new URL(responseHeaders.location,upstream).pathname;
        delete responseHeaders['content-encoding'];
        delete responseHeaders['transfer-encoding'];
        res.writeHead(response.status,responseHeaders);
        if(response.body) for await(const chunk of response.body) res.write(chunk);
        res.end();
      } else {
        const name = req.url === '/' ? 'index.html' : req.url.slice(1);
        if (!['index.html','style.css','player.js','hls.min.js'].includes(name)) {res.writeHead(404);res.end();return;}
        const file = name === 'hls.min.js' ? process.env.HLS_SCRIPT : path.join(__dirname,name);
        res.writeHead(200,{'Content-Type':contentTypes[path.extname(file)]});
        res.end(fs.readFileSync(file));
      }
    } catch(e){res.writeHead(502);res.end(e.message);}
  });
  await new Promise(resolve=>server.listen(18887,'127.0.0.1',resolve));
  let browser;
  try {
    browser=await chromium.launch({executablePath:process.env.BROWSER,headless:true});
    const page=await browser.newPage();
    page.on('pageerror',e=>console.error('Browser:',e.message));
    page.on('requestfailed',r=>console.error('Request failed:',r.url(),r.failure()?.errorText));
    await page.goto('http://127.0.0.1:18887/');
    await page.click('#start');
    try { await page.waitForFunction(()=> {
      try {return ['hlsStats','rtcStats'].every(id=>JSON.parse(document.getElementById(id).textContent).count>=5);}
      catch{return false;}
    },{},{timeout:30000}); } catch(e) {
      console.error('Browser state:', await page.locator('main').innerText());
      throw e;
    }
    console.log('Browser HLS',await page.locator('#hlsStats').textContent());
    console.log('Browser WebRTC',await page.locator('#rtcStats').textContent());
    await page.click('#stop');
  } finally {
    await browser?.close();
    server.closeAllConnections();
    await new Promise(resolve=>server.close(resolve));
  }
}

async function smoke() {
  const mediaBinary = process.env.MEDIAMTX;
  const ffmpeg = process.env.FFMPEG;
  if (!mediaBinary || !ffmpeg) throw Error('Set MEDIAMTX and FFMPEG binaries');
  const passphrase = 'local-smoke-passphrase-1234567890123456';
  const env = {...process.env, MTX_SRTADDRESS:'127.0.0.1:18890',
    MTX_HLSADDRESS:'127.0.0.1:18888', MTX_WEBRTCADDRESS:'127.0.0.1:18889',
    MTX_WEBRTCLOCALUDPADDRESS:'127.0.0.1:18189', MTX_PATHDEFAULTS_SRTPUBLISHPASSPHRASE:passphrase,
    SRT_HOST:'127.0.0.1', SRT_PORT:'18890', SRT_PASSPHRASE:passphrase};
  const media = spawn(mediaBinary,['mediamtx.yml'],{cwd:__dirname,env,stdio:'inherit'});
  let publisher;
  try {
    await delay(1500);
    assert.equal(media.exitCode,null);
    publisher = spawn(process.execPath,['publish.cjs','synthetic'],{cwd:__dirname,env,stdio:'inherit'});
    let ready = false;
    for(let attempt=0;attempt<15;attempt++){
      await delay(1000);
      assert.equal(publisher.exitCode,null);
      try {
        const response=await fetch('http://127.0.0.1:18888/synthetic/index.m3u8',{signal:AbortSignal.timeout(2000)});
        if(response.ok && (await response.text()).includes('#EXTM3U')){
          const whep=await fetch('http://127.0.0.1:18889/synthetic/',{signal:AbortSignal.timeout(2000)});
          assert.equal(whep.status,200);
          console.log('SRT publisher, HLS manifest and WebRTC reader endpoint available');
          ready = true;
          break;
        }
      } catch(e){console.log(e.message);}
    }
    if (!ready) throw Error('HLS did not become ready');
    await delay(4000);
    await browserSmoke();
  } finally {
    if(publisher) publisher.kill();
    media.kill();
  }
}
smoke().catch(e=>{console.error(e);process.exitCode=1;});



