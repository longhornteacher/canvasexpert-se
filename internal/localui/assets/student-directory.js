(()=>{
 const form=document.querySelector('form[action="/students"]'),search=document.querySelector('[data-student-search]'),count=document.querySelector('[data-student-count]');if(!form||!search)return;
 const rows=[...form.querySelectorAll('[data-student-row]')],details=[...form.querySelectorAll('[data-student-detail]')];
 const filterButtons=form.querySelectorAll?[...form.querySelectorAll('[data-student-filter]')]:[];
 let activeFilter='all';
 const detail=row=>details.find(d=>d.dataset.studentDetail===row.dataset.studentRow),toggle=row=>row.querySelector('[data-student-toggle]');
 const matchesFilter=row=>{
  if(activeFilter==='all')return true;
  if(activeFilter==='monitored'){const cb=row.querySelector&&row.querySelector('input[name^="monitored_"]');return cb?cb.checked:row.dataset.monitored==='1'}
  if(activeFilter==='accommodations')return row.dataset.accommodations==='1';
  if(activeFilter==='no-contact')return row.dataset.hasContact==='0';
  return true;
 };
 function filter(){const q=search.value.trim().toLocaleLowerCase();let n=0;for(const row of rows){const d=detail(row);const inputs=[...(row.querySelectorAll('input[name^="goes_by_"],input[name^="alias_"]')||[]),...(d&&d.querySelectorAll?d.querySelectorAll('input[name^="alias_"]'):[])];const values=[row.dataset.studentSearchText,...inputs.map(e=>e.value)].join(' ').toLocaleLowerCase();const match=values.includes(q)&&matchesFilter(row);row.hidden=!match;if(d)d.hidden=!match||toggle(row).getAttribute('aria-expanded')!=='true';if(match)n++}if(count)count.textContent=(q||activeFilter!=='all')?(n?`${n} matching ${n===1?'student':'students'}`:'No matching students.'):`${n} ${n===1?'student':'students'}`}
 for(const row of rows){const b=toggle(row);b.addEventListener('click',()=>{const open=b.getAttribute('aria-expanded')!=='true';b.setAttribute('aria-expanded',String(open));detail(row).hidden=!open});if(row.querySelectorAll){for(const o of row.querySelectorAll('[data-student-open]')){o.addEventListener('click',()=>{const d=detail(row),target=o.dataset.studentOpen,panel=target==='contacts'?d.querySelector('.student-contacts'):target==='notes'?d.querySelector('.student-notes'):null;const alreadyOpen=b.getAttribute('aria-expanded')==='true'&&(!panel||panel.open);if(alreadyOpen){b.setAttribute('aria-expanded','false');d.hidden=true;return}b.setAttribute('aria-expanded','true');d.hidden=false;if(panel)panel.open=true})}}}
 for(const fb of filterButtons){fb.addEventListener('click',()=>{activeFilter=fb.dataset.studentFilter||'all';for(const x of filterButtons)x.setAttribute('aria-pressed',String(x===fb));filter()})}
 search.addEventListener('input',filter);form.addEventListener('invalid',e=>{const target=e.target.closest('tr'),ref=target?.dataset.studentRow||target?.dataset.studentDetail,row=rows.find(r=>r.dataset.studentRow===ref);if(!row)return;row.hidden=false;const d=detail(row);d.hidden=false;toggle(row).setAttribute('aria-expanded','true');const panel=e.target.closest('details');if(panel)panel.open=true},true);
 let dirty=form.dataset.contactDirty==='true';const contact=e=>e.target.closest('[data-contact-ref]');form.addEventListener('input',e=>{if(contact(e))dirty=true});form.addEventListener('change',e=>{if(contact(e))dirty=true;if(e.target&&e.target.name&&e.target.name.startsWith('monitored_')&&activeFilter==='monitored')filter()});form.addEventListener('click',e=>{if(e.target.closest('[data-add-contact],[data-remove-contact]'))dirty=true});form.addEventListener('submit',()=>{dirty=false});window.addEventListener('beforeunload',e=>{if(dirty){e.preventDefault();e.returnValue=''}});filter();
})();
