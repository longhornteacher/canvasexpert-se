(()=>{
 const form=document.querySelector('[data-corrections-box]');if(!form)return;
 const search=form.querySelector('[data-alias-search]'),note=form.querySelector('[data-search-note]'),preview=form.querySelector('[data-preview]');
 const rows=[...form.querySelectorAll('[data-corr-row]')],box=row=>row.querySelector('input[name="pick"]');
 function refresh(){if(!preview)return;const ticked=rows.filter(r=>box(r)&&box(r).checked);preview.hidden=!ticked.length;if(!ticked.length)return;preview.querySelector('[data-preview-text]').textContent=ticked[0].dataset.comment;preview.querySelector('[data-preview-more]').textContent=ticked.length>1?'The other '+(ticked.length-1)+' get the same note with their own scores.':''}
 for(const row of rows){row.addEventListener('click',e=>{const b=box(row);if(!b||e.target===b||e.target.closest('label'))return;b.checked=!b.checked;refresh()});const b=box(row);if(b)b.addEventListener('change',refresh)}
 if(search){search.addEventListener('keydown',e=>{
  if(e.key==='Escape'){search.value='';if(note)note.textContent='';e.preventDefault();return}
  if(e.key!=='Enter')return;e.preventDefault();const q=search.value.trim().toLocaleLowerCase();if(!q)return;
  const hit=rows.find(r=>r.dataset.alias.toLocaleLowerCase().startsWith(q));
  if(!hit){if(note)note.textContent='No student starts with "'+search.value.trim()+'".';return}
  const b=box(hit);if(!b){if(note)note.textContent=hit.dataset.alias+' can\'t be ticked here.';search.value='';return}
  b.checked=true;if(note)note.textContent='Ticked '+hit.dataset.alias+'.';search.value='';refresh()})}
 refresh();
})();
