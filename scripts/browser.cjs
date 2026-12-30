const {chromium}=require('playwright-core');
const assert=require('node:assert/strict');
(async()=>{
 const browser=await chromium.launch({channel:'chrome'});
 try{
 const page=await browser.newPage({viewport:{width:1366,height:950},reducedMotion:'reduce'});
 const errors=[];page.on('pageerror',e=>errors.push(String(e)));
 await page.goto('http://127.0.0.1:50922');
 await page.waitForSelector('#online:text("Connected")');
 await page.click('#play');
 await page.waitForSelector('#victim:text("birch")',{timeout:12000});
 await page.check('#reveal');
 await page.waitForSelector('td:text("ready")');
 await page.waitForTimeout(650);
 for(const [name,width] of [['desktop',1366],['mobile',390]]){
 await page.setViewportSize({width,height:950});
 if(width===390)await page.click('#theme');
 assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
 await page.screenshot({path:'docs/'+name+'.png',fullPage:true});
 }
 await page.selectOption('#source','server');
 await page.waitForSelector('#metricTitle:text("TCP server")');
 await page.click('#reset');
 await page.fill('#cmd','SET <b> hello');
 await page.press('#cmd','Enter');
 await page.waitForSelector('td:text("<b>")');
 assert.equal(await page.locator('td b').count(),0);
 await page.click('#reset');
 assert.deepEqual(errors,[]);
 console.log('Chrome checks passed');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
