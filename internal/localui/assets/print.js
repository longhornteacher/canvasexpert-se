(()=>{
 document.querySelectorAll('[data-print]').forEach(b=>b.addEventListener('click',()=>window.print()));
 const input=document.querySelector('[data-roster-search]'),clear=document.querySelector('[data-roster-clear]'),count=document.querySelector('[data-roster-count]');if(!input)return;
 const initialQuery=typeof location!=='undefined'&&location.search?new URLSearchParams(location.search).get('q'):'';if(initialQuery&&!input.value)input.value=initialQuery;
 const rows=[...document.querySelectorAll('[data-roster-row]')];
 const update=()=>{const query=input.value.trim().toLocaleLowerCase();let visible=0;for(const row of rows){const match=row.textContent.toLocaleLowerCase().includes(query);row.classList.toggle('roster-filtered',!match);if(match)visible++}count.textContent=query?(visible?visible+' matching '+(visible===1?'student':'students'):'No matching students.'):(rows.length?rows.length+' saved '+(rows.length===1?'student':'students'):'No saved students to search.')};
 input.addEventListener('input',update);clear.addEventListener('click',()=>{input.value='';update();input.focus()});update();
})();
