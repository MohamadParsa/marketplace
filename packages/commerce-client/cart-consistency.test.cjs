const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm'),test=require('node:test'),assert=require('node:assert/strict');
const ts=require('../../apps/storefront-web/node_modules/typescript');
const helpers={};vm.runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname,'cart-consistency.ts'),'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2020}}).outputText,{exports:helpers});
const cart=(version,quantity=1)=>({id:'cart-a',version,items:[{offer_id:'offer-a',store_id:'store-a',quantity}],item_count:quantity});
test('Delayed reads cannot overwrite a completed cart mutation, including remove-to-empty',async()=>{
  const gate=new helpers.CartResponseGate();gate.accept(gate.begin(),cart(12));
  const delayed=gate.begin(),mutation=gate.begin();
  gate.accept(mutation,cart(13,2));
  assert.equal(gate.relevant(delayed),false,'late errors must not replace the current success');
  assert.equal(gate.accept(delayed,cart(12)).item_count,2);
  const pending=gate.begin();gate.accept(gate.begin(),{...cart(14,0),items:[]});
  assert.equal(gate.accept(pending,cart(13,2)).items.length,0);
});
test('Versions win over request order; equal-version projections use the latest request',()=>{
  const gate=new helpers.CartResponseGate(),a=gate.begin(),b=gate.begin();
  gate.accept(b,cart(3));assert.equal(gate.accept(a,cart(4)).version,4);
  const c=gate.begin(),d=gate.begin();gate.accept(d,{...cart(4),subtotal_toman:'new'});
  assert.equal(gate.accept(c,{...cart(4),subtotal_toman:'old'}).subtotal_toman,'new');
});
test('Logout/login epochs isolate late success even when the same account signs in again',()=>{
  const gate=new helpers.CartResponseGate(),old=gate.begin();gate.reset();
  assert.equal(gate.accept(old,cart(50)),null);
  const current=gate.begin();gate.accept(current,{...cart(1),id:'cart-b'});
  assert.equal(gate.accept(gate.begin(),cart(99)).id,'cart-b');
  gate.reset();assert.equal(gate.current(),null);assert.equal(gate.active(current),false);
});
test('Checkout requires the same cart/version, every offer and quantity, and exactly its shipping groups',()=>{
  const source={...cart(3),items:[...cart(3).items,{offer_id:'offer-b',quantity:1,store_id:'store-b'}]};
  const quote={cart_id:'cart-a',cart_version:3,lines:source.items,shipments:[{store_id:'store-b'},{store_id:'store-a'}]};
  assert.equal(helpers.checkoutMatchesCart(source,quote),true);
  for(const altered of [{...quote,cart_version:2},{...quote,cart_id:'other'},{...quote,lines:quote.lines.slice(0,1)},{...quote,lines:quote.lines.map((v,i)=>i?{...v,quantity:2}:v)},{...quote,shipments:quote.shipments.slice(0,1)},{...quote,shipments:[...quote.shipments,{store_id:'store-a'}]}])assert.equal(helpers.checkoutMatchesCart(source,altered),false);
  assert.equal(helpers.checkoutMatchesCart(null,quote),false);
});
