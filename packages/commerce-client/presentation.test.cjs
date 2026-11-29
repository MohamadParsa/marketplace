const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm'),test=require('node:test'),assert=require('node:assert/strict');
const ts=require('../../apps/storefront-web/node_modules/typescript');
const helpers={};vm.runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname,'presentation.ts'),'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2020}}).outputText,{exports:helpers});

test('Structured addresses include each locality, house and unit once',()=>{
  assert.equal(helpers.addressText({province:'تهران',city:'تهران',street:'خیابان نمونه',house_number:'12',unit:'۴'}),'تهران، خیابان نمونه، پلاک ۱۲، واحد ۴');
  assert.equal(helpers.addressText({province:'تهران',city:'ری',street:'خیابان نمونه',house_number:'12'}),'تهران، ری، خیابان نمونه، پلاک ۱۲');
});
test('Legacy full-address snapshots retain detail without repeated known components',()=>{
  const address={province:'تهران',city:'تهران',full_address:'تهران، تهران، خیابان نمونه، پلاک ۱۲، واحد 4',street:'متن قدیمی دیگر',house_number:'12',unit:'۴'};
  const before=JSON.stringify(address);
  assert.equal(helpers.addressText(address),'تهران، خیابان نمونه، پلاک ۱۲، واحد ۴');
  assert.equal(JSON.stringify(address),before);
  assert.equal(helpers.addressText({province:'تهران',city:'تهران',full_address:'خیابان تهران، ساختمان 12، روبروی پلاک 120',house_number:'12',unit:'3'}),'تهران، خیابان تهران، ساختمان ۱۲، روبروی پلاک ۱۲۰، پلاک ۱۲، واحد ۳');
});
test('Image snapshots keep their URL; absent and invalid media never become a different current product',()=>{
  assert.equal(helpers.snapshotImageURL('/catalog/icons/old','https://api.example.test/'),'https://api.example.test/catalog/icons/old');
  assert.equal(helpers.snapshotImageURL('https://media.example.test/old','https://api.example.test'),'https://media.example.test/old');
  for(const src of ['',undefined,'//untrusted.test/a','javascript:x'])assert.equal(helpers.snapshotImageURL(src),undefined);
});
test('Missing names have a neutral fallback and display digits accept Arabic and ASCII',()=>{
  assert.equal(helpers.accountDisplayName(' فروشنده نمونه ','generic'),'فروشنده نمونه');
  assert.equal(helpers.accountDisplayName('','نام نشست'),'نام نشست');
  assert.equal(helpers.accountDisplayName(''),'حساب کاربری');
  assert.equal(helpers.persianText('12 ماه و ٦ ماه'),'۱۲ ماه و ۶ ماه');
});

test('Shared money display uses Persian digits without rounding exact decimal amounts',()=>{
  const types={};vm.runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname,'types.ts'),'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2020}}).outputText,{exports:types});
  assert.equal(types.money('2000000'),'۲٬۰۰۰٬۰۰۰ تومان');
  assert.equal(types.money('900719925474099.1'),'۹۰۰٬۷۱۹٬۹۲۵٬۴۷۴٬۰۹۹٫۱ تومان');
  assert.equal(types.money('-12.3'),'−۱۲٫۳ تومان');
});
