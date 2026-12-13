const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
class Element {
  constructor(dataset = {}) { this.dataset = dataset; this.handlers = {}; this.attrs = {}; this.textContent = ''; this.value = ''; }
  addEventListener(name, fn) { this.handlers[name] = fn; }
  fire(name) { this.handlers[name](); }
  getAttribute(name) { return this.attrs[name]; }
  setAttribute(name, value) { this.attrs[name] = value; }
  focus() { this.focused = true; }
  select() { this.selected = true; }
  closest() { return this.details; }
}
async function run() {
  const all = new Element({courseId:'', courseName:'', promptScope:'one of my courses'}), a = new Element({courseId:'11', courseName:'Money $1', promptScope:'Money $1'}), b = new Element({courseId:'22', courseName:'Other', promptScope:'Other'});
  all.attrs['aria-pressed']='true';
  const input = new Element(), reset = new Element(), copy = new Element(), status = new Element(), label = new Element(), hint = new Element();
  input.details = {open:false};
  const row = new Element({index:'0', prompt:'<Task> {course} / {course}'});
  row.querySelector = selector => ({'[data-prompt-text]':input,'[data-reset-prompt]':reset,'[data-copy-prompt]':copy,'[data-copy-status]':status})[selector];
  const dynamicInput = new Element(), dynamicReset = new Element(), dynamicCopy = new Element(), dynamicStatus = new Element();
  const dynamic = new Element({index:'workload', workloadTask:'', prompt:'Score {course}'});
  dynamic.querySelector = selector => ({'[data-prompt-text]':dynamicInput,'[data-reset-prompt]':dynamicReset,'[data-copy-prompt]':dynamicCopy,'[data-copy-status]':dynamicStatus})[selector];
  const document = {querySelectorAll: selector => ({'[data-command]':[row,dynamic],'[data-course-id]':[all,a,b],'[data-scope-link]':[]})[selector],querySelector: selector => ({'[data-scope-label]':label,'[data-scope-hint]':hint})[selector]};
  let copied = '', reject = false;
  const navigator = {clipboard:{writeText: value => {copied=value; return reject ? Promise.reject(Error('denied')) : Promise.resolve();}}};
  vm.runInNewContext(fs.readFileSync('internal/localui/assets/home.js','utf8'), {document,navigator});
  assert.equal(input.value,'<Task> one of my courses / one of my courses');
  assert.equal(dynamicInput.value,'Score all my active courses');
  a.fire('click'); assert.equal(input.value,'<Task> Money $1 / Money $1');
  assert.equal(dynamicInput.value,'Score Money $1');
  input.value='Edited A'; input.fire('input'); b.fire('click'); assert.equal(input.value,'<Task> Other / Other');
  input.value='Edited B'; input.fire('input'); a.fire('click'); assert.equal(input.value,'Edited A');
  copy.fire('click'); await Promise.resolve(); assert.equal(copied,'Edited A'); assert.equal(status.textContent,'Copied.');
  reset.fire('click'); assert.equal(input.value,'<Task> Money $1 / Money $1');
  b.fire('click'); assert.equal(input.value,'Edited B'); reject=true; copy.fire('click'); await Promise.resolve();
  assert.equal(input.details.open,true); assert.equal(input.focused,true); assert.equal(input.selected,true); assert.match(status.textContent,/Copy unavailable/);
  all.fire('click'); assert.equal(input.value,'<Task> one of my courses / one of my courses');
  console.log('Home prompt interaction checks passed');
}
run().catch(e => {console.error(e);process.exitCode=1});
