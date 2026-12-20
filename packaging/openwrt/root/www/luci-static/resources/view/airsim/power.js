'use strict';
'require baseclass';
'require poll';
'require view.airsim.ui as ui';
'require view.airsim.device as device';
'require view.airsim.appearance as appearance';

function readPower(){
 return device.read('power_3a').catch(function(){return {reason:'无法读取充电状态，请检查插件版本和设备连接。'};});
}
function measurement(value,scale,digits,unit){
 return Number.isInteger(value)?(value/scale).toFixed(digits)+' '+unit:'—';
}
return baseclass.extend({
 render:function(){
  var service=null,data={reason:'正在读取充电状态…'},policy=null,led=null,busy=false,policyBusy=false,ledBusy=false,reading=false,disposed=false,revision=0;
  var labels={off:'已暂停或关闭',negotiating:'正在协商，尚未升流',active:'已生效 · 上限 3 A',rollback_pending:'正在回退，降流尚未确认'};
  var toggle=E('input',{type:'checkbox',change:change});
  var hint=E('p',{'class':'as-caption'});
  var notice=E('p',{'class':'as-caption','role':'status','aria-live':'polite'});
  var reload=device.action('刷新充电状态',function(){return refresh(true);});
  var autoPolicy=E('input',{type:'checkbox'});
  var stopC=device.input('number');stopC.min='40';stopC.max='50';stopC.step='1';
  var resumeC=device.input('number');resumeC.min='30';resumeC.max='49';resumeC.step='1';
  var retryS=device.input('number');retryS.min='10';retryS.max='600';retryS.step='10';
  var savePolicy=device.action('保存充电参数',function(){return writePolicy();});
  var policyNotice=E('p',{'class':'as-caption','role':'status','aria-live':'polite'});
  var ledTimeout=device.input('number');ledTimeout.min='0';ledTimeout.max='86400';ledTimeout.step='1';
  var ledNetwork=E('input',{type:'checkbox'});
  var ledWifi=E('input',{type:'checkbox'});
  var ledBattery=E('input',{type:'checkbox'});
  var ledBoot=E('input',{type:'checkbox'});
  var ledBrightness=device.input('number');ledBrightness.min='1';ledBrightness.max='100';ledBrightness.step='1';
  var ledThermal=device.select([['siren','警笛循环'],['blink','红灯闪烁'],['off','关闭热警报灯']]);
  var resetTimeout=device.action('恢复默认超时',function(){return setLED('timeout','default');});
  var ledNotice=E('p',{'class':'as-caption','role':'status','aria-live':'polite'});
  var values={};
  function row(key,label){
   values[key]=E('dd');
   return E('div',{'class':'as-row'},[E('dt',{},label),values[key]]);
  }
  var details=E('dl',{},[
   row('state','驱动状态'),
   row('policy','自动策略'),
   row('limit','端口合同 / 上限'),
   row('battery','电池电流'),
   row('battery_voltage','电池电压'),
   row('power','电池充放电功率'),
   row('temp','电池温度')
  ]);
  function paint(){
   var known=data.supported===true&&Object.prototype.hasOwnProperty.call(labels,data.state);
   var stopped=service&&service.running===false&&service.service_alive===false;
   var calls=service&&service.calls;
   var idle=service&&service.running===true&&calls&&calls.available===true&&
    Array.isArray(calls.calls)&&calls.calls.length===0&&service.audio&&service.audio.active===false;
   var canStart=stopped||idle;
   toggle.checked=known&&data.state!=='off';
   toggle.disabled=disposed||busy||!known||(!toggle.checked&&!canStart);
   reload.disabled=busy||reading;
   savePolicy.disabled=disposed||policyBusy||!policy;
   [ledTimeout,ledNetwork,ledWifi,ledBattery,ledBoot,ledBrightness,ledThermal,resetTimeout]
    .forEach(function(node){node.disabled=disposed||ledBusy||!led;});
   values.state.textContent=known?labels[data.state]:'不可用';
   values.policy.textContent=policy?
    (policy.auto===1?'自动':'关闭')+' · '+policy.stop_c+'°C 暂停 / '+
    policy.resume_c+'°C 恢复 · '+policy.retry_s+' 秒检查':'读取中…';
   values.limit.textContent=data.fixed_online===true?measurement(data.contract_uv,1e6,2,'V')+' / '+measurement(data.contract_ua,1e6,2,'A'):'—';
   values.battery.textContent=measurement(data.battery_ua,1000,0,'mA');
   values.battery_voltage.textContent=measurement(data.battery_uv,1e6,2,'V');
   values.power.textContent=measurement(data.battery_uv*data.battery_ua,1e12,2,'W');
   values.temp.textContent=measurement(data.temp_decic,10,1,'°C');
   hint.textContent=!known?(data.reason||'充电状态未知，请刷新后再操作。'):
    data.state==='rollback_pending'?'若回退持续，请断开充电电源。':
    data.state==='off'&&!canStart?'当前通话或音频占用中；请等待空闲后再手动启用。':
    data.state==='off'?'自动策略已启用：条件恢复后自动复查，重新插线会恢复默认自动快充。':
    data.state==='negotiating'?'正在协商固定 5 V / 3 A，通常会自动完成。':
    '固定 5 V / 3 A，输入上限 15 W；电池功率已扣除设备负载。';
  }
  async function refresh(manual){
   if(disposed||busy||reading)return;
   var id=revision;
   reading=true;reload.disabled=true;
   try{
    var result=await readPower();
    if(id!==revision)return;
    var previous=data.state;
    data=result;
    if(manual)notice.textContent='';
    if(previous==='off'&&data.state==='active')
     notice.textContent='自动快充已恢复。';
    else if((previous==='negotiating'||previous==='active')&&data.state==='off')
     notice.textContent='驱动已暂停 3A 快充；温度或供电条件恢复后会自动重新检查。';
   }finally{reading=false;paint();}
  }
  async function change(){
   var enable=toggle.checked;
   paint();
   if(toggle.disabled||enable===toggle.checked)return;
   if(enable&&!window.confirm('为本次连接立即启用固定 5 V / 3 A。请确认使用支持 5 V / 3 A 的电源和线缆。继续吗？'))return;
   revision++;busy=true;paint();notice.textContent=enable?'正在申请…':'正在退出…';
   try{
    var result=await device.write('power_3a_set',{mode:enable?'on':'off'});
    if(result.supported!==true||!(enable?['active','negotiating']:['off','rollback_pending']).includes(result.state))
     throw Error('驱动未确认目标状态');
    data=result;
    notice.textContent=enable?'': '已关闭当前连接的自动快充；重新插线后恢复默认自动快充。';
   }catch(e){
    notice.textContent=(e.message||'操作结果未知')+'。已重新读取状态。';
    data=await readPower();
   }finally{busy=false;paint();}
  }
  function policyValues(){
   return {
    auto:autoPolicy.checked?1:0,
    stop_c:Number(stopC.value),
    resume_c:Number(resumeC.value),
    retry_s:Number(retryS.value)
   };
  }
  function showPolicy(result){
   policy=result;
   autoPolicy.checked=result.auto===1;
   stopC.value=String(result.stop_c);
   resumeC.value=String(result.resume_c);
   retryS.value=String(result.retry_s);
   paint();
  }
  async function readPolicy(){
   try{
    var result=await device.read('power_policy');
    if(result.supported!==true||![0,1].includes(result.auto))
     throw Error(result.reason||'当前驱动不支持可调参数。');
    showPolicy(result);
   }catch(e){
    policy=null;savePolicy.disabled=true;
    policyNotice.textContent=e.message||'无法读取充电参数。';
    paint();
   }
  }
  async function writePolicy(){
   if(policyBusy)return;
   var values=policyValues();
   if(!Number.isInteger(values.stop_c)||values.stop_c<40||values.stop_c>50||
      !Number.isInteger(values.resume_c)||values.resume_c<30||
      values.resume_c>=values.stop_c||!Number.isInteger(values.retry_s)||
      values.retry_s<10||values.retry_s>600){
    policyNotice.textContent='请输入有效范围，且恢复温度必须低于暂停温度。';return;
   }
   policyBusy=true;paint();policyNotice.textContent='正在保存…';
   try{
    var result=await device.write('power_policy_set',values);
    showPolicy(result);
    policyNotice.textContent='已保存并立即生效，重启后保持。';
   }catch(e){
    policyNotice.textContent=e.message||'参数未确认，请刷新状态。';
   }finally{
    policyBusy=false;paint();
   }
  }
  function showLED(result){
   led=result;
   ledTimeout.value=String(result.timeout);
   ledNetwork.checked=result.network===true;
   ledWifi.checked=result.wifi===true;
   ledBattery.checked=result.battery===true;
   ledBoot.checked=result.boot===true;
   ledBrightness.value=String(result.battery_brightness||100);
   ledThermal.value=result.thermal||'siren';
   paint();
  }
  async function readLED(){
   try{
    showLED(await device.read('u30_led'));
   }catch(e){
    led=null;ledNotice.textContent=e.message||'无法读取指示灯设置。';paint();
   }
  }
  async function setLED(key,value){
   if(ledBusy||!led)return;
   ledBusy=true;paint();ledNotice.textContent='正在保存…';
   try{
    var result=await device.write('u30_led_set',{key:key,value:String(value)});
    showLED(result);ledNotice.textContent='已保存并立即生效。';
   }catch(e){
    ledNotice.textContent=e.message||'设置未确认，请刷新后重试。';await readLED();
   }finally{
    ledBusy=false;paint();
   }
  }
  ledTimeout.addEventListener('change',function(){return setLED('timeout',String(ledTimeout.value));});
  ledNetwork.addEventListener('change',function(){return setLED('network',ledNetwork.checked?'1':'0');});
  ledWifi.addEventListener('change',function(){return setLED('wifi',ledWifi.checked?'1':'0');});
  ledBattery.addEventListener('change',function(){return setLED('battery',ledBattery.checked?'1':'0');});
  ledBoot.addEventListener('change',function(){return setLED('boot',ledBoot.checked?'1':'0');});
  ledBrightness.addEventListener('change',function(){return setLED('battery_brightness',String(ledBrightness.value));});
  ledThermal.addEventListener('change',function(){return setLED('thermal',ledThermal.value);});
  var card=ui.card('充电与供电',[
   appearance.switchField('自动 3A 快充（当前连接）',toggle),
   E('p',{'class':'as-caption'},'默认自动快充：固定 5 V / 3 A，输入上限 15 W。可在下方修改自动开关、温度回差和恢复检查间隔。'),
   details,hint,E('div',{'class':'as-buttons'},[reload]),notice,
   E('hr',{}),
   E('p',{'class':'as-caption'},'可调参数会实时写入驱动并保存到设备，重启和重新插线后保持。'),
   appearance.switchField('默认自动快充',autoPolicy),
   device.field('暂停温度（°C，40–50）',stopC),
   device.field('恢复温度（°C，30–暂停温度以下）',resumeC),
   device.field('恢复检查间隔（秒，10–600）',retryS),
   E('div',{'class':'as-buttons'},[savePolicy]),policyNotice,
   E('hr',{}),
   E('p',{'class':'as-caption'},'指示灯设置直接调用原项目的 mu300-led 配置，保存后会立即刷新。电池亮度仅作用于可调光的电池灯。'),
   ledNotice,
   device.field('指示灯亮灯超时（秒，0 为常亮）',ledTimeout),
   E('div',{'class':'as-buttons'},[resetTimeout]),
   appearance.switchField('网络灯',ledNetwork),
   appearance.switchField('Wi-Fi 灯',ledWifi),
   appearance.switchField('电池灯',ledBattery),
   device.field('电池灯亮度（1–100）',ledBrightness),
   appearance.switchField('开机彩灯（LED_BOOT）',ledBoot),
   device.field('过温报警灯',ledThermal)
  ]);
  function refreshPoll(){return refresh(false);}
  card.updateService=function(state){service=state;paint();};
  card.airsimDispose=function(){disposed=true;revision++;poll.remove(refreshPoll);};
  paint();
  // A slow or missing charger must not hold up the native dashboard.
  refreshPoll();
  poll.add(refreshPoll,3);
  readPolicy();
  readLED();
  return card;
 }
});
