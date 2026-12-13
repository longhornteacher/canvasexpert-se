(()=>{
const status=document.querySelector('[data-workload-status]'),refresh=document.querySelector('[data-workload-refresh]'),health=document.querySelector('[data-canvas-health]'),task=document.querySelector('[data-workload-task]'),primary=document.querySelector('[data-primary-tasks]'),more=document.querySelector('[data-more-tasks]'),all=document.querySelector('[data-all-tasks]');
if(!status||!refresh||!health)return;
const courses=[...document.querySelectorAll('[data-course-id]')],rows=[...document.querySelectorAll('[data-command]')].filter(r=>r!==task),taskName=task?.querySelector('[data-workload-task-name]');
const courseBadges=[...(document.querySelectorAll('[data-course-count]')||[])];
let snapshot=null,result='setup',started=false,sequence=0,timer=null,lastLayout='';
const selected=()=>courses.find(c=>c.getAttribute('aria-pressed')==='true');
const ids=()=>{const picked=selected();return picked?.dataset.courseId?[picked.dataset.courseId]:courses.filter(c=>c.dataset.courseId&&c.dataset.activeScope==='true').map(c=>c.dataset.courseId)};
const plural=(n,one,many)=>n+' '+(n===1?one:many);
function renderCourseBadges(byID,stale){
 for(const el of courseBadges){
  const id=el.dataset.courseCount;
  if(health.dataset.state==='not_connected'){el.textContent='Not connected';continue}
  if(result==='setup'||result==='pending'){el.textContent='Checking…';continue}
  if(result==='unavailable'||!byID){el.textContent='Unavailable';continue}
  const c=byID.get(id);
  if(!c||c.state!=='complete'){el.textContent='Check incomplete';continue}
  if(stale){el.textContent='Refresh to check';continue}
  if(c.candidate_count!==null&&c.candidate_count>0){el.textContent=c.candidate_count+' to grade'}
  else if(c.flagged_assignments>0){el.textContent=plural(c.flagged_assignments,'assignment','assignments')+' to check'}
  else {el.textContent='Caught up'}
 }
}
function layout(mode,title){
 if(!task||!primary||!more)return;
 const signature=mode+':'+title;if(taskName)taskName.textContent=title;
 if(signature===lastLayout)return;
 if(rows.some(r=>r.contains(document.activeElement))||task.contains(document.activeElement))return;
 lastLayout=signature;task.hidden=mode!=='action';
 let slots=mode==='action'?2:3;
 for(const row of rows){const stock=row.dataset.stockScoring==='true';row.hidden=mode==='action'&&stock;const showPrimary=!row.hidden&&slots>0&&!(mode==='caught'&&stock);if(showPrimary)slots--;const target=showPrimary?primary:more;if(row.parentNode!==target)target.appendChild(row)}
 if(all)all.hidden=more.children.length===0;
}
function render(){
 const wanted=ids();let text='',mode='normal',title='Check grading queue',canRefresh=false,byID=null,stale=false;
 if(!wanted.length||health.dataset.state==='not_connected'){text='Connect Canvas and choose courses to check your grading queue.'}
 else if(result==='setup'&&health.dataset.state!=='checking'&&health.dataset.state!=='connected'){text="Couldn't check your grading queue.";mode='action';canRefresh=true}
 else if(result==='setup'||result==='pending'){text='Checking.'}
 else if(result==='unavailable'||!snapshot){text="Couldn't check your grading queue.";mode='action';canRefresh=true}
 else {
  byID=new Map(snapshot.courses.map(c=>[String(c.course_id),c]));
  const current=wanted.map(id=>byID.get(id));
  stale=!Number.isFinite(Date.parse(snapshot.checked_at))||Date.now()-Date.parse(snapshot.checked_at)>=300000;
  if(current.some(c=>!c||c.state!=='complete')){text='Check incomplete.';mode='action';canRefresh=true}
  else if(stale){text='Last checked '+new Date(snapshot.checked_at).toLocaleString()+'.';mode='action';canRefresh=true}
  else {let flags=0,total=0,known=true;for(const c of current){flags+=c.flagged_assignments;if(c.candidate_count===null)known=false;else total+=c.candidate_count}
   if(known&&total>0){text=plural(total,'submission','submissions')+' to grade.';title='Grade '+plural(total,'submission','submissions');mode='action'}
   else if(flags>0){text=plural(flags,'assignment','assignments')+' to check.';mode='action'}
   else {text='Caught up.';mode='caught'}
   canRefresh=true;
  }
 }
 renderCourseBadges(byID,stale);
 status.textContent=text;refresh.hidden=!canRefresh;refresh.textContent=(result==='unavailable'||text==='Check incomplete.')?'Retry':'Refresh';layout(mode,title);
}
function load(force){if(health.dataset.state!=='connected'||!ids().length){result='setup';render();return}const request=++sequence;result='pending';render();fetch('/workload'+(force?'?refresh=1':''),{cache:'no-store',headers:{Accept:'application/json'}}).then(r=>{if(!r.ok)throw Error('request');return r.json()}).then(data=>{if(request!==sequence)return;result=data.state;snapshot=data.snapshot||null;if(timer)clearTimeout(timer);if(snapshot){const delay=Date.parse(snapshot.checked_at)+300000-Date.now();if(delay>0)timer=setTimeout(render,delay)}render()}).catch(()=>{if(request!==sequence)return;result='unavailable';snapshot=null;render()})}
function maybeStart(){if(!started&&health.dataset.state==='connected'&&ids().length){started=true;load(false)}else render()}
refresh.addEventListener('click',()=>load(true));document.addEventListener('cse:canvas-health',maybeStart);document.addEventListener('cse:scope',render);document.addEventListener('visibilitychange',()=>{if(!document.hidden)render()});document.addEventListener('focusout',()=>setTimeout(render,0));maybeStart();
})();
