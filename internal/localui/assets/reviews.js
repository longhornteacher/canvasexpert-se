(()=>{
 const section=document.querySelector('[data-reviews-section]'),list=document.querySelector('[data-reviews-list]'),refresh=document.querySelector('[data-reviews-refresh]');if(!section||!list||!refresh)return;
 let ids=[],explicit=false,sequence=0;
 const render=()=>{section.hidden=explicit||ids.length===0;list.replaceChildren();ids.forEach((id,i)=>{const li=document.createElement('li'),a=document.createElement('a');a.href='/workbench/review?id='+encodeURIComponent(id);a.target='_blank';a.rel='noopener noreferrer';a.textContent='Review '+(i+1);li.appendChild(a);list.appendChild(li)})};
 const load=()=>{const n=++sequence;fetch('/workbench/reviews',{cache:'no-store',headers:{Accept:'application/json'}}).then(r=>{if(!r.ok)throw Error('reviews');return r.json()}).then(data=>{if(n!==sequence)return;ids=Array.isArray(data.reviews)?data.reviews:[];render()}).catch(()=>{if(n!==sequence)return;ids=[];render()})};
 document.addEventListener('cse:scope',()=>{const chosen=[...document.querySelectorAll('[data-course-id]')].find(c=>c.getAttribute('aria-pressed')==='true');explicit=!!chosen?.dataset.courseId;render()});refresh.addEventListener('click',load);load();
})();
