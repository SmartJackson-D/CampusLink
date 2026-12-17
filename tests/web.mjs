// Exercise the actual LuCI Web Crypto code with a local Go worker and fake portal.
import { spawn, execFileSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createInterface } from 'node:readline';
import { webcrypto } from 'node:crypto';
import assert from 'node:assert/strict';
const dir = mkdtempSync(join(tmpdir(),'campuslink-test-'));
mkdirSync(join(dir,'cfg'),{mode:0o700});
const src=readFileSync('pkg/campuslink.js','utf8');
const wrap = new Function('window','rpc','view',src+'\n')(
  {crypto:webcrypto},{declare:()=>()=>{}},{extend:v=>v});
assert.equal(typeof wrap.render,'function');
const encrypt = new Function('window',src.slice(src.indexOf('function bytes('),src.indexOf('function button('))+'\nreturn wrap;')({crypto:webcrypto});
const binary=join(dir,'browser-test');
execFileSync('go',['test','-c','-o',binary,'.']);
const child=spawn(binary,['-test.run=^TestBrowserHelper$','-test.timeout=45s'],{
  env:{...process.env,CL_TEST_HELPER:'yes',CL_TEST_DIR:dir},stdio:['pipe','pipe','inherit']});
const exit=new Promise(resolve=>child.on('close',resolve));
const lines=createInterface({input:child.stdout})[Symbol.asyncIterator]();
async function send(Method,object={}) {
  child.stdin.write(JSON.stringify({Method,Payload:JSON.stringify(object)})+'\n');
  const {value,done}=await lines.next();
  assert(!done,'Go helper exited');
  if(Method==='verify-fixture')return value;
  return JSON.parse(value);
}
try {
  const key='testing separate phrase 250';
  const settings={origin:'https://172.20.0.1',ac_id:'7',suffix:'@isp'};
  assert.equal((await send('gateway',{...settings,origin:'http://example.org'})).result,'settings');
  assert.equal((await send('gateway',settings)).result,'ok');
  assert.deepEqual((await send('profile')).profile,settings);
  const first=await send('first');
  assert.equal(first.result,'ok');
  const box=await encrypt(first,key,'123456','test<>&!@88');
  assert.equal((await send('enroll',{box})).active,true);
  assert.equal(await send('verify-fixture'),'verified');
  assert.equal((await send('stop')).active,false);
  const challenge=await send('prepare');
  const unlock=await encrypt(challenge,key,'','');
  assert.equal((await send('unlock',{box:unlock})).active,true);
  await send('stop');
  assert.equal((await send('unlock',{box:unlock})).result,'expired');
  assert.equal((await send('gateway',{...settings,ac_id:'8'})).result,'changed');
  assert.equal((await send('forget',{confirm:'no'})).result,'bad');
  const replace=await send('replace');
  const next=await encrypt(replace,key,'demo-2','fake password');
  assert.equal((await send('enroll',{box:next})).active,true);
  assert.equal((await send('forget',{confirm:'DELETE'})).result,'changed');
  await send('stop');
  assert.equal((await send('forget',{confirm:'DELETE'})).mode,'none');
  assert.equal((await send('gateway',{...settings,ac_id:'8'})).result,'ok');
  assert.equal((await send('timing',{interval:30,confirm:2,cooldown:400,keep:8})).result,'ok');
  assert.deepEqual((await send('status')).timing,{interval:30,confirm:2,cooldown:400,keep:8});
  assert.equal((await send('shell-seal')).mode,'locked');
  const fromSSH=await send('prepare');
  const viaWeb=await encrypt(fromSSH,key,'','');
  assert.equal((await send('unlock',{box:viaWeb})).active,true);
  child.stdin.end();
  assert.equal(await exit,0);
  console.log('Web Crypto + RPC round trip passed');
} finally {
  child.kill();
  rmSync(dir,{recursive:true,force:true});
}
