const assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm');
class E{constructor(){this.dataset={requestSecret:'nonce'};this.handlers={};this.disabled=false;this.value='studio';this.textContent=''}addEventListener(k,f){this.handlers[k]=f}setAttribute(k,v){this[k]=v}}
(async()=>{const button=new E(),label=new E(),modeStatus=new E(),skin=new E(),skinStatus=new E();button.querySelector=()=>label;button.parentElement={querySelector:()=>modeStatus};const root={dataset:{appearance:'light',skin:'studio'}};const document={documentElement:root,querySelector:s=>({'[data-appearance-toggle]':button,'[data-skin-select]':skin,'[data-skin-status]':skinStatus})[s]};const window={matchMedia:()=>({matches:false,addEventListener:()=>{}})};let fail=true;const fetch=async(_,req)=>{const field=req.body.has('mode')?'mode':'skin';return {ok:!fail,json:async()=>({[field]:req.body.get(field)})}};vm.runInNewContext(fs.readFileSync('internal/localui/assets/appearance.js','utf8'),{document,window,fetch,URLSearchParams});await button.handlers.click();assert.equal(root.dataset.appearance,'light');assert.match(modeStatus.textContent,/could not be saved/);skin.value='test-palette';await skin.handlers.change();assert.equal(root.dataset.skin,'studio');assert.equal(skin.value,'studio');assert.match(skinStatus.textContent,/could not be saved/);fail=false;await button.handlers.click();assert.equal(root.dataset.appearance,'dark');skin.value='test-palette';await skin.handlers.change();assert.equal(root.dataset.skin,'test-palette');assert.equal(button.disabled,false);assert.equal(skin.disabled,false);console.log('Appearance interaction checks passed')})().catch(e=>{console.error(e);process.exitCode=1});

// A page may have a skin picker without a mode control.
(async () => {
  const skin = new E(), status = new E(), root = {dataset:{skin:'studio'}};
  const document = {documentElement:root, querySelector:s => ({'[data-skin-select]':skin, '[data-skin-status]':status})[s]};
  const window = {matchMedia:() => ({matches:false, addEventListener:()=>{}})};
  const fetch = async (_, request) => ({ok:true, json:async()=>({skin:request.body.get('skin')})});
  vm.runInNewContext(fs.readFileSync('internal/localui/assets/appearance.js','utf8'), {document,window,fetch,URLSearchParams});
  skin.value = 'test-palette';
  await skin.handlers.change();
  assert.equal(root.dataset.skin, 'test-palette');
})().catch(e => {console.error(e); process.exitCode=1});
