const assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm');
class Element {constructor(dataset={}){this.dataset=dataset;this.attrs={};this.hidden=false;this.children=[];this.listeners={};this.textContent='';this.parentNode=null}addEventListener(k,f){this.listeners[k]=f}getAttribute(k){return this.attrs[k]}contains(x){return x===this.editing}appendChild(c){if(c.parentNode)c.parentNode.children=c.parentNode.children.filter(x=>x!==c);this.children.push(c);c.parentNode=this}fire(k){this.listeners[k]?.()}}
async function flush(){for(let i=0;i<8;i++)await Promise.resolve()}
async function main(){
 const status=new Element(),refresh=new Element(),health=new Element({state:'connected'}),task=new Element({workloadTask:''}),name=new Element(),primary=new Element(),more=new Element(),all=new Element();task.querySelector=()=>name;
 const base=new Element({courseId:'',activeScope:'false'}),one=new Element({courseId:'11',activeScope:'true'}),two=new Element({courseId:'22',activeScope:'true'});base.attrs['aria-pressed']='true';
 const stock=new Element({stockScoring:'true'}),custom=new Element({stockScoring:'false'}),third=new Element({stockScoring:'false'}),fourth=new Element({stockScoring:'false'});primary.appendChild(task);primary.appendChild(stock);primary.appendChild(custom);primary.appendChild(third);more.appendChild(fourth);
 const listeners={};const document={activeElement:null,hidden:false,querySelector:s=>({'[data-workload-status]':status,'[data-workload-refresh]':refresh,'[data-canvas-health]':health,'[data-workload-task]':task,'[data-primary-tasks]':primary,'[data-more-tasks]':more,'[data-all-tasks]':all})[s],querySelectorAll:s=>({'[data-course-id]':[base,one,two],'[data-command]':[task,stock,custom,third,fourth]})[s],addEventListener:(n,f)=>{listeners[n]=f}};
 let calls=0,requests=[];const fetch=()=>{calls++;return new Promise(resolve=>requests.push(resolve))};let now=Date.parse('2026-12-13T00:00:00Z');class Clock extends Date {static now(){return now}}
 vm.runInNewContext(fs.readFileSync('internal/localui/assets/workload.js','utf8'),{document,fetch,Date:Clock,Map,Number,setTimeout:()=>1,clearTimeout:()=>{}});
 assert.equal(calls,1);assert.equal(status.textContent,'Checking.');
 requests.shift()({ok:true,json:()=>Promise.resolve({state:'complete',snapshot:{checked_at:new Date(now).toISOString(),courses:[{course_id:11,state:'complete',candidate_count:2,flagged_assignments:1},{course_id:22,state:'complete',candidate_count:null,flagged_assignments:1}]}})});await flush();
 assert.equal(status.textContent,'2 assignments to check.');assert.equal(name.textContent,'Check grading queue');assert.equal(stock.hidden,true);assert.equal(primary.children.includes(fourth),false);assert.equal(calls,1);
 base.attrs['aria-pressed']='false';one.attrs['aria-pressed']='true';listeners['cse:scope']();assert.equal(status.textContent,'2 submissions to grade.');assert.equal(name.textContent,'Grade 2 submissions');assert.equal(calls,1);
 refresh.fire('click');requests.shift()({ok:true,json:()=>Promise.resolve({state:'partial',snapshot:{checked_at:new Date(now).toISOString(),courses:[{course_id:11,state:'complete',candidate_count:2,flagged_assignments:1},{course_id:22,state:'unavailable',candidate_count:null,flagged_assignments:0}]}})});await flush();assert.equal(status.textContent,'2 submissions to grade.');
 const editing={};custom.editing=editing;document.activeElement=editing;refresh.fire('click');requests.shift()({ok:true,json:()=>Promise.resolve({state:'complete',snapshot:{checked_at:new Date(now).toISOString(),courses:[{course_id:11,state:'complete',candidate_count:0,flagged_assignments:0},{course_id:22,state:'complete',candidate_count:0,flagged_assignments:0}]}})});await flush();assert.equal(status.textContent,'Caught up.');assert.equal(custom.parentNode,primary);assert.equal(document.activeElement,editing);
 document.activeElement=null;listeners['focusout'](); // timer is intentionally inert; visibility update applies layout.
 listeners['visibilitychange']();assert.equal(task.hidden,true);assert.equal(stock.hidden,false);assert.equal(stock.parentNode,more);
 now+=300000;listeners['visibilitychange']();assert.match(status.textContent,/Last checked/);assert.equal(calls,3);
 console.log('Workload display checks passed');
}
main().catch(e=>{console.error(e);process.exitCode=1});
