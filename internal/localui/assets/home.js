(()=>{
const rows=[...document.querySelectorAll('[data-command]')],courses=[...document.querySelectorAll('[data-course-id]')],label=document.querySelector('[data-scope-label]'),drafts=new Map();
const interventions=[...document.querySelectorAll('[data-intervention-row]')],intCount=document.querySelector('[data-intervention-count]'),intEmpty=document.querySelector('[data-intervention-empty]');
const selected=()=>courses.find(b=>b.getAttribute('aria-pressed')==='true');
let scope=selected()?.dataset.courseId||'';
const key=(row,id)=>JSON.stringify([row.dataset.index,id||'all']);
const source=(row)=>row.dataset.prompt.split('{course}').join(selected()?.dataset.courseId?selected().dataset.promptScope:(row.dataset.workloadTask!==undefined?'all my active courses':'one of my courses'));
const draw=()=>{
 const c=selected(),id=c?.dataset.courseId||'',name=c?.dataset.courseName||'';
 if(label)label.textContent=name||'All active courses';
 const hint=document.querySelector('[data-scope-hint]');if(hint)hint.hidden=!!id;
 document.querySelectorAll('[data-scope-link]').forEach(a=>{a.href=(a.dataset.scopeLink==='roster'||a.dataset.scopeLink==='checklist')?'/students/roster?course='+(id||'all&scope=active')+(a.dataset.scopeLink==='checklist'?'&view=checklist':''):'/students'+(id?'?course='+id:'')});
 const lookupCourse=document.querySelector('.lookup-form input[name="course"]');if(lookupCourse)lookupCourse.value=id||'all';
 const lookupScope=document.querySelector('.lookup-form input[name="scope"]');if(lookupScope)lookupScope.disabled=!!id;
 if(interventions.length){
  let visible=0;
  for(const item of interventions){const show=!id||item.dataset.interventionCourse===id;item.hidden=!show;if(show)visible++}
  if(intCount)intCount.textContent=String(visible);
  if(intEmpty)intEmpty.hidden=visible>0;
 }
 rows.forEach(row=>{const input=row.querySelector('[data-prompt-text]');input.value=drafts.has(key(row,id))?drafts.get(key(row,id)):source(row);row.querySelector('[data-copy-status]').textContent=''});
};
courses.forEach(b=>b.addEventListener('click',()=>{rows.forEach(row=>drafts.set(key(row,scope),row.querySelector('[data-prompt-text]').value));courses.forEach(x=>x.setAttribute('aria-pressed',x===b?'true':'false'));scope=b.dataset.courseId||'';draw();if(document.dispatchEvent)document.dispatchEvent(new Event('cse:scope'))}));
rows.forEach(row=>{const input=row.querySelector('[data-prompt-text]'),status=row.querySelector('[data-copy-status]');input.addEventListener('input',()=>drafts.set(key(row,scope),input.value));row.querySelector('[data-reset-prompt]').addEventListener('click',()=>{drafts.delete(key(row,scope));input.value=source(row);status.textContent='Prompt reset.'});row.querySelector('[data-copy-prompt]').addEventListener('click',()=>{const failed=()=>{input.closest('details').open=true;input.focus();input.select();status.textContent='Copy unavailable. Press Ctrl+C or Command+C to copy the selected text.'};if(!navigator.clipboard){failed();return}navigator.clipboard.writeText(input.value).then(()=>{status.textContent='Copied.'},failed)})});draw();
})();
