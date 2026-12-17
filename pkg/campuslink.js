'use strict';
'require view';
'require rpc';
'require poll';
'require ui';

function api(name, fields) {
 return rpc.declare({object:'campuslink',method:name,params:fields||[]});
}
var statusCall=api('status'), check=api('check'), stop=api('stop');
var prepare=api('prepare'), first=api('first'), unlock=api('unlock',['box']), enroll=api('enroll',['box']);
var profileCall=api('profile'),gatewayCall=api('gateway',['origin','ac_id','suffix']),forgetCall=api('forget',['confirm']),replaceCall=api('replace');
var labels={settings:'请先配置认证网关',new:'等待检测',online:'校园网已认证',offline:'校园网未认证',missing_ip:'等待获取校园网 IP',
 unknown:'无法确认网络状态',limited:'网关限制查询频率',waiting:'重试冷却中',challenge:'认证握手失败',
 restored:'已重新认证',rejected:'认证被拒，已锁定',uncertain:'结果未确认，已锁定',storage:'请检查加密文件',unavailable:'后台进程未响应'};
var errors={settings:'请在认证设置中填写有效的内网 IPv4 网关、AC ID 和后缀。',invalid:'解锁密码错误或文件损坏。请稍后再试。',expired:'请求已过期，请重新打开解锁窗口。',
 changed:'状态发生变化，请刷新页面。',cooldown:'请等 5 秒后重试。',portal:'无法识别校园网，请检查路由器能否直连认证页。',
 legacy:'发现旧版明文账号，请用 SSH 命令 campuslink encrypted-setup 更新。',storage:'加密文件读写失败，请检查可用空间和权限。',
 worker:'后台进程未响应，请检查启动项。',memory:'无法锁定密钥内存，已停止解锁。'};
function stamp(n){return n?new Date(n*1000).toLocaleString():'—';}
function bytes(s){return Uint8Array.from(atob(s),function(x){return x.charCodeAt(0);});}
function join(parts){
 var b=new Uint8Array(parts.reduce(function(n,p){return n+p.length;},0)),i=0;
 parts.forEach(function(p){b.set(p,i);i+=p.length;});return b;
}
function random(n){return window.crypto.getRandomValues(new Uint8Array(n));}
async function wrap(t,phrase,user,pass){
 var subtle=window.crypto.subtle, enc=new TextEncoder(), salt=bytes(t.salt), pub=bytes(t.pub);
 var raw=enc.encode(phrase), k, plain, shared, vault;
 try{
  var root=await subtle.importKey('raw',raw,'PBKDF2',false,['deriveBits']);
  k=new Uint8Array(await subtle.deriveBits({name:'PBKDF2',hash:'SHA-256',salt:salt,iterations:600000},root,256));
  if(user){
   var iv=random(12), head=join([enc.encode('CLVAULT2'),salt,iv]);
   var aes=await subtle.importKey('raw',k,'AES-GCM',false,['encrypt']);
   plain=new Uint8Array(154);plain[0]=user.length;plain[1]=pass.length;
   enc.encodeInto(user,plain.subarray(2,26));enc.encodeInto(pass,plain.subarray(26));
   vault=join([head,new Uint8Array(await subtle.encrypt({name:'AES-GCM',iv:iv,additionalData:join([head,bytes(t.binding)])},aes,plain))]);
  }
  var alg={name:'ECDH',namedCurve:'P-256'};
  var remote=await subtle.importKey('raw',pub,alg,false,[]);
  var local=await subtle.generateKey(alg,false,['deriveBits']);
  shared=new Uint8Array(await subtle.deriveBits({name:'ECDH',public:remote},local.privateKey,256));
  var kek=await subtle.importKey('raw',await subtle.digest('SHA-256',shared),'AES-GCM',false,['encrypt']);
  var nonce=random(12),message=vault?join([k,vault]):k;
  var box=await subtle.encrypt({name:'AES-GCM',iv:nonce,additionalData:pub},kek,message);
  message.fill(0);
  var tmp=join([new Uint8Array(await subtle.exportKey('raw',local.publicKey)),nonce,new Uint8Array(box)]);
  return btoa(String.fromCharCode.apply(null,tmp));
 }finally{[raw,k,plain,shared].forEach(function(b){if(b)b.fill(0);});}
}
function button(title,fn,disabled){
 var btn=E('button',{type:'button','class':'cbi-button cbi-button-action',style:'min-height:40px;white-space:normal'},title);
 btn.disabled=!!disabled;btn.onclick=function(){return fn(btn);};return btn;
}
function trusted(){return window.location.protocol==='https:'&&window.isSecureContext&&window.crypto&&window.crypto.subtle;}
return view.extend({
 load:async function(){
  var s=await statusCall(),p=null;
  if(trusted()){try{p=(await profileCall()).profile;}catch(e){}}
  return [s,p];
 },
 render:function(loaded){
 var initial=loaded[0],initialProfile=loaded[1];
 var panel=E('div',{'class':'cbi-section',style:'max-width:740px;box-sizing:border-box;padding:16px;border-radius:10px'});
 var busy=false;
 function notify(txt){ui.addNotification(null,E('p',{},txt),'warning');}
 async function action(fn,b){
  if(busy)return;busy=true;b.disabled=true;
  try{var s=await fn();if(s.result!=='ok')notify(errors[s.result]||'操作未完成。');show(s);}
  catch(e){notify('请刷新页面确认操作结果。');}finally{busy=false;b.disabled=false;}
 }
 function promptUser(create,replace){
  if(profileDirty){notify('请先保存修改过的认证设置。');return;}
  if(!profileSaved||!profileSaved.origin){notify('请先保存认证设置或刷新页面。');return;}
  if(replace&&!window.confirm('新账号加密保存成功后会覆盖原账号。请重新输入账号、校园网密码和新的解锁密码。继续？'))return;
  if(!trusted()){notify('请使用已验证的 HTTPS 路由器后台。');return;}
  var fields=[],content=[E('p',{style:'overflow-wrap:anywhere'},'请核对认证网关 '+profileSaved.origin+'，AC ID '+profileSaved.ac_id+'，后缀 '+(profileSaved.suffix||'无')+'。')];
  function field(label,num){
   var input=E('input',{type:'password',autocomplete:'off',inputmode:'text',autocapitalize:'none',spellcheck:'false',maxlength:num?'24':'128',style:'display:block;width:100%;font-size:16px;box-sizing:border-box;margin:4px 0 12px;'});
   fields.push(input);content.push(E('label',{style:'display:block'},[label,input]));return input;
  }
  if(create){
   var id=field('校园网账号（不含后缀）',true),campus=field('校园网密码'),repeat=field('再次输入校园网密码');
  }
  var secret=field(create?'单独设置解锁密码（14 至 128 位英文、数字或符号，可含空格）':'解锁密码');
  if(create)var confirmSecret=field('再次输入解锁密码');
  var msg=E('p',{style:'color:#b85b22','role':'alert'},'');
  function wipe(){fields.forEach(function(f){f.value='';});}
  var cancel=button('取消',function(){wipe();ui.hideModal();});
  var submit=button(create?'加密保存并启动':'解锁并启动',async function(b){
   if(busy||!trusted())return;
   var u=create?id.value:'',p=create?campus.value:'',pw=secret.value;
   if(create&&(!/^[A-Za-z0-9_.-]{1,24}$/.test(u)||!/^[ -~]{1,128}$/.test(p)||p!==repeat.value)){msg.textContent='账号限 1–24 位字母、数字、点、下划线或短横线。请核对两次密码。密码仅支持可打印的 ASCII 字符。';return;}
   if(!/^[ -~]{14,128}$/.test(pw)||(create&&(pw===p||pw===u||pw!==confirmSecret.value))){msg.textContent='请检查解锁密码的长度、字符和两次输入，避免与账号或校园网密码相同。';return;}
   busy=true;cancel.disabled=b.disabled=true;msg.textContent='正在验证…';
   try{
    var t=await (replace?replaceCall():(create?first():prepare()));
    if(t.result!=='ok'){msg.textContent=errors[t.result]||'请求失败，请刷新。';return;}
    if(!same(t.profile,profileSaved)){msg.textContent='网关信息已变化，请刷新后再操作。';return;}
    var sealed=await wrap(t,pw,u,p);
    var result=await (create?enroll(sealed):unlock(sealed));
    if(result.result!=='ok'||!result.active){msg.textContent=errors[result.result]||'解锁未完成，请刷新。';return;}
    wipe();ui.hideModal();show(result);
   }catch(e){msg.textContent='未能确认操作结果，请刷新检查或通过 SSH 解锁。';}
   finally{secret.value='';if(create)confirmSecret.value='';busy=false;cancel.disabled=b.disabled=false;}
  });
  content.push(msg,E('div',{style:'display:flex;justify-content:flex-end;gap:10px;flex-wrap:wrap'},[cancel,submit]));
  ui.showModal(replace?'更换账号或解锁密码':create?'首次设置 · 校园网重连':'解锁校园网重连',content);
  fields[0].focus();
 }
 var settingsCall=api('timing',['interval','confirm','cooldown','keep']), historyCall=api('history'), clearCall=api('clearlog');
 var current=null,dirty=false,seen=-1,loading=false;
 var sectionStyle='max-width:740px;padding:16px;box-sizing:border-box;border-radius:10px;margin-top:14px';
 var hint=E('span',{'role':'status',style:'display:block;overflow-wrap:anywhere'});
 function say(text,problem){hint.textContent=text;hint.style.color=problem?'#be5c21':'#16845e';}
 function field(name,min,max){
  var f=E('input',{type:'number',min:String(min),max:String(max),step:'1',inputmode:'numeric','aria-label':name,
    style:'display:block;width:100%;min-width:0;box-sizing:border-box;font-size:16px;height:40px;margin:6px 0'});
  f.oninput=function(){dirty=true;say('有未保存的修改',true);};
  return f;
 }
 var profileDirty=false, profileSaved=null, latest=initial;
 function same(a,b){return a&&b&&a.origin===b.origin&&a.ac_id===b.ac_id&&a.suffix===b.suffix;}
 function gatewayField(name,example,length){
  var f=E('input',{type:'text',placeholder:example,'aria-label':name,autocomplete:'off',spellcheck:'false',
   autocapitalize:'none',maxlength:String(length),style:'display:block;width:100%;box-sizing:border-box;font-size:16px;min-width:0;margin:6px 0;height:40px'});
  f.oninput=function(){profileDirty=true;gatewayHint.textContent='有未保存的修改';};
  return f;
 }
 var server=gatewayField('认证网关','协议和内网 IPv4 地址，可含端口',60);
 var ac=gatewayField('AC ID','数字',8), suffix=gatewayField('账号后缀','可留空',49);
 ac.inputMode='numeric';
 var gatewayHint=E('span',{role:'status',style:'overflow-wrap:anywhere'});
 var gatewayHelp=E('p',{});
 function fillProfile(p){
  profileSaved=p;profileDirty=false;
  server.value=p.origin||'';ac.value=p.ac_id||'';suffix.value=p.suffix||'';
 }
 function readFields(){
  return {origin:server.value.trim().replace(/\/$/,''),ac_id:ac.value.trim(),suffix:suffix.value.trim()};
 }
 var saveGateway=button('保存认证设置',async function(b){
  if(busy||!trusted()||latest.mode!=='none')return;
  var p=readFields();
  if(!/^https?:\/\/[0-9.]+(:[0-9]{1,5})?$/.test(p.origin)||!/^[0-9]{1,8}$/.test(p.ac_id)||!/^(@[a-zA-Z0-9._-]{1,48})?$/.test(p.suffix)){
   gatewayHint.textContent='请检查网关协议、内网 IPv4、数字 AC ID 和后缀格式。';return;
  }
  if(p.origin.startsWith('http:')&&!window.confirm('认证网关使用 HTTP，无法验证服务器身份。请确认这是可信网络中的官方地址。继续保存？'))return;
  busy=true;disableProfile(true);gatewayHint.textContent='正在保存…';
  try{
   var s=await gatewayCall(p.origin,p.ac_id,p.suffix);
   if(s.result!=='ok'){gatewayHint.textContent=errors[s.result]||'未保存，请检查管理权限。';return;}
   fillProfile(p);
   gatewayHint.textContent='已保存。请先点「立即检测」核对认证状态。';
   show(s);
  }catch(e){gatewayHint.textContent='未能确认保存结果，请刷新核对。';}
  finally{busy=false;disableProfile(latest.mode!=='none'||!trusted());}
 });
 function disableProfile(value){
  [server,ac,suffix,saveGateway].forEach(function(f){f.disabled=!!value;});
 }
 var profilePanel=E('div',{'class':'cbi-section',style:sectionStyle},[
  E('h3',{},'认证设置'),gatewayHelp,
  controls('认证网关','填写 http:// 或 https:// 加内网 IPv4，可带端口。不要粘贴含路径或参数的登录链接。',server),
  E('div',{style:'display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,180px),1fr));gap:14px;margin:12px 0'},[
   controls('AC ID','认证页的 ac_id 参数，1–8 位数字。',ac),
   controls('账号后缀','如 @isp。没有后缀时留空，账号中无需重复填写。',suffix)]),
  E('div',{style:'display:flex;align-items:center;flex-wrap:wrap;gap:10px'},[saveGateway,gatewayHint])
 ]);
 if(initialProfile)fillProfile(initialProfile);
 function profileStatus(s){
  latest=s;
  disableProfile(s.mode!=='none'||!trusted());
  if(!trusted())gatewayHelp.textContent='请在可信的 HTTPS 后台或通过 SSH 配置认证信息。';
  else if(!initialProfile&&!profileSaved)gatewayHelp.textContent='未能读取配置。请确认具有管理权限并刷新。';
  else if(s.mode==='none')gatewayHelp.textContent='使用当前网络的官方认证参数。保存后再录入账号。';
  else gatewayHelp.textContent='账号已和本组参数绑定。要更换认证网关、AC ID 或后缀，请先上锁并清除已存账号，再重新录入。';
 }
 async function forgetAccount(b){
  if(!trusted()||busy||latest.mode!=='locked')return;
  if(window.prompt('将删除本机加密账号和本次登录记录。保留认证设置和检测时间，需重新输入账号。输入 DELETE 确认。')!=='DELETE')return;
  await action(function(){return forgetCall('DELETE');},b);
 }
 var regular=field('正常检测间隔',5,3600),again=field('掉线复查间隔',1,300);
 var cooldown=field('重试冷却时间',60,43200),keep=field('保留登录记录',0,50);
 var inputs=[regular,again,cooldown,keep];
 function controls(label,range,input){
  return E('label',{style:'min-width:0;display:block;line-height:1.5'},[E('strong',{},label),input,E('small',{style:'opacity:.85'},range)]);
 }
 function syncTimes(t){
  if(!t)return;
  current=t;
  if(!dirty){regular.value=String(t.interval);again.value=String(t.confirm);cooldown.value=String(t.cooldown);keep.value=String(t.keep);}
 }
 var saveBtn=button('保存检测设置',async function(b){
  if(busy)return;
  var values=inputs.map(function(f){return Number(f.value);});
  if(inputs.some(function(f,i){return f.value.trim()===''||!Number.isInteger(values[i])||values[i]<Number(f.min)||values[i]>Number(f.max);})){
   say('请在每一栏填写指定范围内的整数。',true);return;
  }
  if(current&&values[3]<current.keep&&!window.confirm('减少保留条数会立即丢弃超出的旧记录，是否继续？'))return;
  busy=true;inputs.concat([b,resetBtn]).forEach(function(f){f.disabled=true;});
  try{
   var reply=await settingsCall.apply(null,values);
   if(reply.result!=='ok'||!reply.timing){say('未保存，请检查管理权限和存储空间。',true);return;}
   dirty=false;show(reply);await reloadLog(false);say('已保存，设置立即生效。');
  }catch(e){say('保存结果未确认，请刷新后核对。',true);}
  finally{busy=false;inputs.concat([b,resetBtn]).forEach(function(f){f.disabled=false;});}
 });
 var resetBtn=button('填入默认值',function(){inputs.forEach(function(f,i){f.value=String([15,3,600,50][i]);});dirty=true;say('点击保存后生效。',true);});
 var timingPanel=E('div',{'class':'cbi-section',style:sectionStyle},[
  E('h3',{},'检测与记录'),
  E('div',{style:'display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,230px),1fr));gap:14px;margin:12px 0'},[
   controls('正常检测间隔（秒）','5–3600，默认 15。',regular),
   controls('掉线复查间隔（秒）','1–300，默认 3。',again),
   controls('重试冷却时间（秒）','60–43200，默认 600。',cooldown),
   controls('保留登录记录（条）','0–50，填 0 关闭记录。',keep)]),
  E('p',{},'连续两次确认下线才会尝试登录。冷却时间限制同一次运行中两次尝试的最小间隔。'),
  E('div',{style:'display:flex;align-items:center;flex-wrap:wrap;gap:10px'},[saveBtn,resetBtn,hint])]);
 var resultNames={restored:'登录成功',challenge:'握手失败，未提交',rejected:'登录被拒，已锁定',uncertain:'结果未确认，已锁定'};
 var list=E('div',{style:'max-height:330px;overflow:auto;margin-top:8px'});
 var count=E('span',{style:'font-size:.9em;opacity:.8'});
 function displayLog(r){
  seen=r.revision;
  var rows=r.rows||[];count.textContent=rows.length+' / '+r.timing.keep;clearBtn.disabled=!rows.length;
  var nodes=rows.map(function(x){
   return E('div',{style:'border-top:1px solid #8797aa42;padding:11px 0;display:flex;gap:8px;align-items:center;flex-wrap:wrap;justify-content:space-between'},[
    E('div',{},[E('div',{},stamp(x.start)),E('small',{style:'opacity:.75'},'尝试登录 · '+Math.max(0,x.end-x.start)+' 秒')]),
    E('strong',{style:'color:'+(x.outcome==='restored'?'#16845e':'#bb6121')},resultNames[x.outcome]||'结果未知')]);
  });
  if(!rows.length)nodes.push(E('p',{style:'padding:14px 0;text-align:center;opacity:.8'},r.timing.keep?'还没有自动登录记录':'已关闭登录记录'));
  list.replaceChildren.apply(list,nodes);
 }
 async function reloadLog(clearIt){
  if(loading)return;
  if(clearIt&&!window.confirm('清空本次运行的登录记录？账号和检测时间不受影响。'))return;
  loading=true;
  try{var r=await (clearIt?clearCall():historyCall());if(r.result!=='ok')throw Error();displayLog(r);}
  catch(e){notify('未能读取登录记录，请刷新重试。');}
  finally{loading=false;}
 }
 var clearBtn=button('清空记录',function(){return reloadLog(true);},true);
 var logPanel=E('div',{'class':'cbi-section',style:sectionStyle},[
  E('div',{style:'display:flex;align-items:center;flex-wrap:wrap;gap:10px'},[
   E('h3',{style:'margin:0'},'自动登录记录'),count,E('span',{style:'flex:1'}),
   button('刷新记录',function(){return reloadLog(false);}),clearBtn]),
  E('p',{style:'margin:10px 0;opacity:.8'},'每次尝试和结果合并为一条。仅保存在内存中，服务重启后清空。'),
  list]);

 function show(s){
  syncTimes(s.timing);profileStatus(s);
  if(s.revision!=null&&s.revision!==seen)reloadLog(false);

  var modes={unlocked:'已解锁',locked:'已加密 · 等待解锁',none:'未设置',legacy:'旧版明文待处理'};
  var secure=trusted(), canOpen=s.configured&&(s.mode==='locked'||s.mode==='none');
  var actions=[];
  if(s.active)actions.push(button('上锁并暂停',function(b){return action(stop,b);}));
  else if(canOpen&&secure)actions.push(button(s.mode==='none'?'设置账号':'解锁并启动',function(){promptUser(s.mode==='none');}));
  if(secure&&s.mode==='locked'){
   if(s.configured)actions.push(button('更换账号或解锁密码',function(){promptUser(true,true);}));
   actions.push(button('清除已存账号',forgetAccount));
  }
  if(s.configured)actions.push(button('立即检测',function(b){return action(check,b);}));
  var help=s.active?'可关闭此页面。连续两次确认校园网下线后，插件会尝试重新登录。上锁不会注销当前网络。':'解锁后自动检查，路由器重启或服务重新启动后需再次解锁。';
  if(s.mode==='legacy')help=errors.legacy;
  if(s.mode==='none')help='请只在可信固件和校园网络上设置。若网关使用 HTTP，将无法验证服务器身份。';
  var items=[
   E('div',{style:'font-size:1.35em;font-weight:600;margin-bottom:12px;color:'+(s.active?'#16845e':'#b36a18')},s.active?'自动重连已开启':'自动重连未开启'),
   E('div',{style:'display:grid;grid-template-columns:repeat(auto-fit,minmax(165px,1fr));gap:10px;margin:14px 0'},
    [['账号状态',modes[s.mode]||'未知'],['最近检测',labels[s.code]||'未知'],['检测时间',stamp(s.when)],['上次重连成功',stamp(s.lastok)]].map(function(row){return E('div',{style:'border:1px solid #8597a855;border-radius:9px;padding:11px'},[E('div',{style:'opacity:.75;margin-bottom:5px'},row[0]),E('strong',{},row[1])]);})),
   E('p',{},help)
  ];
  if(s.configured&&!secure)items.push(E('p',{},'认证设置仅在可信 HTTPS 页面显示。'));
  if(!s.configured){
   items.push(E('p',{style:'color:#b36a18'},'请先填写下方认证设置，或通过 SSH 运行 campuslink configure。'));
  }
  if(!secure){
   items.push(E('p',{style:'color:#b36a18'},'当前页面无法安全输入密码。请使用证书可信的 HTTPS 后台，也可以通过 SSH 解锁。'));
   if(window.location.protocol==='http:')items.push(E('p',{},[E('a',{href:'https://'+window.location.hostname+window.location.pathname},'打开 HTTPS 后台')]));
  }
  items.push(E('div',{style:'display:flex;flex-wrap:wrap;gap:10px'},actions));
  panel.replaceChildren.apply(panel,items);
 }
 show(initial);
 poll.add(function(){if(!busy)return statusCall().then(function(s){if(!busy)show(s);});},10);
 return E('div',{},[E('h2',{},'校园网重连'),E('p',{},'CampusLink · SRun　/　v1.3.1'),panel,profilePanel,timingPanel,logPanel,
 E('p',{},'本机保存加密账号。请记好解锁密码，遗忘后需要重新配置。关闭浏览器不会上锁。')]);
 },
 handleSaveApply:null,handleSave:null,handleReset:null
});
