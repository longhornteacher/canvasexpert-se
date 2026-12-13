(()=>{
const form=document.querySelector('form[action="/students"]');if(!form)return;
const key=form.dataset.draftKey?`contacts:${form.dataset.draftKey}`:null;let drafts={};
if(key){try{if(form.dataset.clearDraft==='true')sessionStorage.removeItem(key);else if(form.dataset.contactDirty!=='true')drafts=JSON.parse(sessionStorage.getItem(key)||'{}')}catch{}}
const sections=[...form.querySelectorAll('[data-contact-ref]')],rows=s=>[...s.querySelectorAll('.parent-contact')];
const renumber=s=>rows(s).forEach((r,i)=>r.querySelectorAll('input[type="radio"]').forEach(e=>e.name=`${e.name.startsWith('contact_send_email_')?'contact_send_email_':'contact_text_'}${s.dataset.contactRef}_${i}`));
const hint=r=>{const phone=r.querySelector('[data-contact-phone]').value.trim(),email=r.querySelector('input[type="email"]').value.trim(),selected=[...r.querySelectorAll('input[type="radio"]:checked')];r.querySelector('[data-contact-hint]').textContent=[selected.some(e=>e.name.startsWith('contact_text_')&&e.value==='yes')&&!phone?'Add a phone number to enable texting.':'',selected.some(e=>e.name.startsWith('contact_send_email_')&&e.value==='yes')&&!email?'Add an email address to enable email.':''].filter(Boolean).join(' ')};
for(const s of sections){
 const prototype=rows(s)[0].cloneNode(true);const blank=()=>{const r=prototype.cloneNode(true);r.querySelectorAll('input').forEach(e=>{if(e.type==='radio')e.checked=e.value==='no';else e.value=''});return r};const saved=drafts[s.dataset.contactRef];
 if(saved){s.querySelector('input[name^="student_email_"]').value=saved.email;s.querySelector('[data-contact-rows]').replaceChildren();for(const item of saved.rows){const r=blank();s.querySelector('[data-contact-rows]').append(r);renumber(s);r.querySelector('[data-contact-phone]').value=item.phone;r.querySelector('input[type="email"]').value=item.email;r.querySelectorAll('input[type="radio"]').forEach(e=>e.checked=e.value===(e.name.startsWith('contact_text_')?item.text:item.send))}s.open=true;form.dataset.contactDirty='true'}
 s.addEventListener('click',e=>{if(e.target.closest('[data-add-contact]')){s.querySelector('[data-contact-rows]').append(blank());renumber(s)}const remove=e.target.closest('[data-remove-contact]');if(remove){remove.closest('.parent-contact').remove();renumber(s)}});
 const onChange=e=>{const r=e.target.closest('.parent-contact');if(r)hint(r)};s.addEventListener('input',onChange);s.addEventListener('change',onChange);
 s.addEventListener('focusout',e=>{if(e.target.matches('[data-contact-phone]')){let d=e.target.value.replace(/\D/g,'');if(d.length===11&&d.startsWith('1'))d=d.slice(1);if(d.length===10&&/^[\d\s()+.\-]*$/.test(e.target.value))e.target.value=`${d.slice(0,3)}-${d.slice(3,6)}-${d.slice(6)}`}if(e.target.type==='email')e.target.value=e.target.value.trim()});rows(s).forEach(hint);
}
if(Object.keys(drafts).length){const p=document.createElement('p');p.className='draft-restored';p.textContent='Previously saved unsent contact details are shown. ';const b=document.createElement('button');b.type='button';b.textContent='Discard old contact draft';b.onclick=()=>{sessionStorage.removeItem(key);location.reload()};p.append(b);form.prepend(p)}
})();
