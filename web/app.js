'use strict';
const $ = id => document.getElementById(id);
const log = $('log'), cmd = $('cmd'), story = $('story');
let previous, points = [], busy = false, running = false, state;
function add(text) {
  const line = document.createElement('div');
  line.textContent = text;
  log.append(line);
  while (log.children.length > 40) log.firstElementChild.remove();
  log.scrollTop = log.scrollHeight;
}
function clearChart() { previous = undefined; points = []; }
function render(data) {
  const d = data.demo, s = data[$('source').value];
  $('used').textContent = d.Used+' / '+d.Limit+' B';
  $('evictions').textContent = d.Evicted+' evicted · '+d.Expired+' expired';
  document.querySelector('progress').value = d.Used;
  const body = document.querySelector('tbody');
  body.replaceChildren();
  for (const r of d.Rows || []) {
    const row = body.insertRow();
    for (const x of [r.Name || '""',r.Preview,r.Bytes+' B',r.TTL<0?'∞':(r.TTL/1000).toFixed(1)+'s']) row.insertCell().textContent=x;
    if (r.TTL>=0) row.lastChild.className='expiry';
  }
  if (!d.Keys) {
    const cell = body.insertRow().insertCell();
    cell.colSpan=4; cell.textContent='No demo keys yet. Run the example or enter SET.';
  }
  $('victim').textContent=d.Evicted?'Last eviction · '+d.Victim+' was least recently used.':'';
  $('metricTitle').textContent=(s===d?'Demo':'TCP server')+' counters';
  const dl=$('stats'); dl.replaceChildren();
  for (const [k,v] of [
    ['Hits / misses',s.Hits+' / '+s.Misses],
    ['p50 / p95 / p99',[s.P50,s.P95,s.P99].join(' / ')+' µs'],
    ['Keys / evictions',s.Keys+' / '+s.Evicted],
    ['Bytes',s.Used+' / '+s.Limit],
    ['AOF · '+s.Policy,s.Failed?'Write failure':s.Persistence]
  ]) {
    const a=document.createElement('dt'),b=document.createElement('dd');
    a.textContent=k;b.textContent=v;dl.append(a,b);
  }
  const t=performance.now();
  if (!previous || s.Calls<previous.calls) {clearChart();previous={t,calls:s.Calls};}
  if (t-previous.t>=450) {
    points.push((s.Calls-previous.calls)*1000/(t-previous.t));
    if(points.length>60) points.shift();
    previous={t,calls:s.Calls};
  }
  $('rate').textContent=points.length?points.at(-1).toFixed(1):'—';
  const scale=Math.max(1,...points);
  document.querySelector('polyline').setAttribute('points',points.map((n,i)=>[600-(points.length-i-1)*10,87-n/scale*82].join(',')).join(' '));
}
let queue=Promise.resolve();
function api(args=[],reset=false) {
  const task=queue.then(async()=>{
    busy=true;
    try {
      const res=await fetch('/api',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({args,reset,reveal:$('reveal').checked}),signal:AbortSignal.timeout(3000)});
      if(!res.ok) throw Error('Request rejected');
      state=await res.json();
      $('online').textContent='Connected';$('online').className='';
      if(reset){log.replaceChildren();clearChart();}
      if(args.length){add('› '+args.join(' '));add(state.result);}
      render(state);
    } catch(e) {
      $('online').textContent='Offline';$('online').className='off';
      story.textContent='Connection lost or request rejected. Check the local server and retry.';
      throw e;
    } finally {busy=false;}
  });
  queue=task.catch(()=>{});
  return task;
}
$('theme').onclick=()=>{$('theme').textContent=document.body.classList.toggle('light')?'Dark mode':'Light mode';};
$('reveal').onchange=()=>api();
$('source').onchange=()=>{clearChart();if(state)render(state);};
$('reset').onclick=async()=>{await api([],true);story.textContent='Demo cleared. TCP data is unchanged.';};
document.querySelector('form').onsubmit=e=>{
  e.preventDefault();if(running)return;
  const args=cmd.value.trim().split(/\s+/);
  if(args[0]){api(args);cmd.value='';}
};
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
$('play').onclick=async()=>{
  running=true;
  const controls=document.querySelectorAll('#play,#reset,form button,#cmd');
  controls.forEach(x=>x.disabled=true);
  try {
    $('source').value='demo';await api([],true);
    story.textContent='1 / 3   Watch ticket:42 count down. At zero, the engine removes it.';
    await api(['SET','ticket:42','boarding','PX','3000']);
    do {await delay(400);await api();} while(state.demo.Keys && state.demo.Expired===0 && state.demo.Rows.some(r=>r.Name==='ticket:42'));
    story.textContent='2 / 3   The ticket expired. Fill three slots, then read atlas to keep it hot.';
    for(const key of ['atlas','birch','cedar']) {await api(['SET',key,'ready']);await delay(450);}
    await api(['GET','atlas']);await delay(1200);
    await api(['SET','delta','ready','EX','30']);
    story.textContent='3 / 3   '+state.demo.Victim+' left first. GET moved atlas to the front, so LRU made room for delta by removing the coldest key.';
  } finally {running=false;controls.forEach(x=>x.disabled=false);}
};
api();setInterval(()=>{if(!busy)api();},500);
