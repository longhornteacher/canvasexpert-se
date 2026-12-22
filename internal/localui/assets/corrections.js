(()=>{
 const form=document.querySelector('[data-corrections-box]');if(!form)return;
 const search=form.querySelector('[data-alias-search]'),note=form.querySelector('[data-search-note]'),preview=form.querySelector('[data-preview]');
 const rows=[...form.querySelectorAll('[data-corr-row]')],box=row=>row.querySelector('input[name="pick"]'),score=row=>row.querySelector('[data-score]');
 function refresh(){if(!preview)return;const ticked=rows.filter(r=>box(r)&&box(r).checked);preview.hidden=!ticked.length;if(!ticked.length)return;preview.querySelector('[data-preview-text]').textContent=score(ticked[0]).value.trim()?ticked[0].dataset.comment.split('{to}').join(score(ticked[0]).value.trim()):'Type a new score for '+ticked[0].dataset.alias+'.';preview.querySelector('[data-preview-more]').textContent=ticked.length>1?'The other '+(ticked.length-1)+' get the same note with their own scores.':''}
 for(const row of rows){row.addEventListener('click',e=>{const b=box(row);if(!b||e.target===b||e.target.closest('label,[data-score]'))return;b.checked=!b.checked;refresh()});const b=box(row);if(b)b.addEventListener('change',refresh);const s=score(row);if(b&&s){s.addEventListener('input',()=>{b.checked=!!s.value.trim();refresh()});s.addEventListener('keydown',e=>{if(e.key==='Enter'){e.preventDefault();if(search)search.focus()}})}}
 if(search){search.addEventListener('keydown',e=>{
  if(e.key==='Escape'){search.value='';if(note)note.textContent='';e.preventDefault();return}
  if(e.key!=='Enter')return;e.preventDefault();const q=search.value.trim().toLocaleLowerCase();if(!q)return;
  const hit=rows.find(r=>r.dataset.alias.toLocaleLowerCase().startsWith(q));
  if(!hit){if(note)note.textContent='No student starts with "'+search.value.trim()+'".';return}
  const b=box(hit);if(!b){if(note)note.textContent=hit.dataset.alias+' can\'t be ticked here.';search.value='';return}
  b.checked=true;if(note)note.textContent='Ticked '+hit.dataset.alias+'.';search.value='';refresh();const s=score(hit);if(s&&!s.value.trim())s.focus()})}
 refresh();
})();
