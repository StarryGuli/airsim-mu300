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
  var service=null,data={reason:'正在读取充电状态…'},busy=false,reading=false,disposed=false,revision=0;
  var labels={off:'已关闭',negotiating:'正在协商，尚未升流',active:'已生效 · 上限 3 A',rollback_pending:'正在回退，降流尚未确认'};
  var toggle=E('input',{type:'checkbox',change:change});
  var hint=E('p',{'class':'as-caption'});
  var notice=E('p',{'class':'as-caption','role':'status','aria-live':'polite'});
  var reload=device.action('刷新充电状态',function(){return refresh(true);});
  var values={};
  function row(key,label){
   values[key]=E('dd');
   return E('div',{'class':'as-row'},[E('dt',{},label),values[key]]);
  }
  var details=E('dl',{},[row('state','驱动状态'),row('limit','端口电压 / 限流'),row('battery','电池电流'),row('temp','电池温度')]);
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
   values.state.textContent=known?labels[data.state]:'不可用';
   values.limit.textContent=data.fixed_online===true?measurement(data.contract_uv,1e6,2,'V')+' / '+measurement(data.contract_ua,1e6,2,'A'):'—';
   values.battery.textContent=measurement(data.battery_ua,1000,0,'mA');
   values.temp.textContent=measurement(data.temp_decic,10,1,'°C');
   hint.textContent=!known?(data.reason||'充电状态未知，请刷新后再操作。'):
    data.state==='rollback_pending'?'若回退持续，请断开充电电源。':
    data.state==='off'&&!canStart?'请等待通话和音频空闲后再开启。':
    data.state==='off'?'无需关闭 AirSIM 服务。仅本次连接有效。':
    '仅本次连接有效。拔线、休眠或保护触发后需重新开启。';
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
    if((previous==='negotiating'||previous==='active')&&data.state==='off')
     notice.textContent='驱动已退出 3A 模式，请检查电源、温度与原厂限流。';
   }finally{reading=false;paint();}
  }
  async function change(){
   var enable=toggle.checked;
   paint();
   if(toggle.disabled||enable===toggle.checked)return;
   if(enable&&!window.confirm('仅本次连接申请固定 5 V PD，充电上限 3 A。请确认使用支持 5 V / 3 A 的电源和线缆。继续吗？'))return;
   revision++;busy=true;paint();notice.textContent=enable?'正在申请…':'正在退出…';
   try{
    var result=await device.write('power_3a_set',{mode:enable?'on':'off'});
    if(result.supported!==true||!(enable?['active','negotiating']:['off','rollback_pending']).includes(result.state))
     throw Error('驱动未确认目标状态');
    data=result;notice.textContent='';
   }catch(e){
    notice.textContent=(e.message||'操作结果未知')+'。已重新读取，不会自动重试。';
    data=await readPower();
   }finally{busy=false;paint();}
  }
  var card=ui.card('充电与供电',[
   appearance.switchField('3A 充电与 PD 协商',toggle),
   E('p',{'class':'as-caption'},'仅申请固定 5 V，最高 15 W。端口限流与电池实际电流会有差异。'),
   details,hint,E('div',{'class':'as-buttons'},[reload]),notice
  ]);
  function refreshPoll(){return refresh(false);}
  card.updateService=function(state){service=state;paint();};
  card.airsimDispose=function(){disposed=true;revision++;poll.remove(refreshPoll);};
  paint();
  // A slow or missing charger must not hold up the native dashboard.
  refreshPoll();
  poll.add(refreshPoll,3);
  return card;
 }
});
