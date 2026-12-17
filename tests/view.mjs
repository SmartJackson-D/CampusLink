import {readFileSync} from 'node:fs';
import assert from 'node:assert/strict';
import { webcrypto } from 'node:crypto';
const src=readFileSync('pkg/campuslink.js','utf8');
const status={result:'ok',mode:'none',active:false,configured:false,code:'new',revision:0,timing:{interval:15,confirm:3,cooldown:600,keep:50}};
let p={origin:'',ac_id:'',suffix:''},modal;
const E=(tag,attr={},children=[])=>({tag,attr,...attr,style:{},children:[children].flat(),value:'',focus(){},replaceChildren(...a){this.children=a}});
const all=o=>typeof o==='object'?[o,...o.children.flatMap(all)]:[];
const rpc={declare:({method,params})=>async(...vals)=>{
  const data=Object.fromEntries(params.map((n,i)=>[n,vals[i]]));
  if(method==='gateway'){p=data;status.configured=true;}
  if(method==='timing')status.timing=data;
  return {...status,profile:p}
}};
const render=async protocol=>{
 const win={location:{protocol},crypto:webcrypto,isSecureContext:true,confirm:()=>true};
 const view=new Function('window','rpc','view','ui','poll','E',src)(win,rpc,{extend:o=>o},{showModal:(t,c)=>{modal=E('div',{},c)},addNotification(){throw Error('UI failure')}},{add(){}},E);
 return view.render(await view.load());
};
const node=(page,tag,label)=>all(page).find(o=>o.tag===tag&&(o.children[0]===label||o.attr['aria-label']===label));
const page=await render('https:');
for(const [key,val] of Object.entries({'认证网关':'https://172.20.0.1','AC ID':'7','账号后缀':'@isp'})){
 const f=node(page,'input',key);assert.equal(f.disabled,false);f.value=val;f.oninput();
}
await node(page,'button','保存认证设置').onclick();
assert.equal(p.suffix,'@isp');
await node(page,'button','设置账号').onclick();
const secrets=all(modal).filter(f=>f.tag==='input');
assert.equal(secrets.length,5);assert(secrets.every(f=>f.type==='password'));
const time=node(page,'input','重试冷却时间');
time.value='350';time.oninput();await node(page,'button','保存检测设置').onclick();
assert.equal(status.timing.cooldown,350);
status.mode='locked';
const locked=await render('https:');
assert(node(locked,'button','更换账号或解锁密码'));
assert(node(locked,'input','认证网关').disabled);
assert.equal(node(locked,'input','认证网关').value,p.origin);
const http=await render('http:');
assert(!node(http,'button','解锁并启动'));
assert.equal(node(http,'input','认证网关').value,'');
console.log('LuCI simulated controls passed');
