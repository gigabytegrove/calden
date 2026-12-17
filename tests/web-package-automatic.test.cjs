"use strict";
const {test}=require("node:test"),assert=require("node:assert/strict"),fs=require("node:fs");
const {JSDOM}=require("jsdom");
const read=p=>fs.readFileSync(p,"utf8");
test("automatic package scripts load and all controls exist uniquely",()=>{
 const html=read("web/index.html");
 for(const script of ["gmail-mail.js","package-mail-previews.js","package-provider.js"]){
  assert.doesNotThrow(()=>new Function(read("web/"+script)));
  assert.ok(html.includes("/"+script+"?v="));
 }
 const dom=new JSDOM(html);
 for(const id of ["package-discovery-form","package-mail-preview-panel","package-mail-day","package-mail-clear","gmail-connect","gmail-config-form","package-provider-config-form"]){
  assert.equal(dom.window.document.querySelectorAll("#"+id).length,1,id);
 }
 dom.window.close();
});
test("mail preview renders only authorized API image content and private settings",async()=>{
 const dom=new JSDOM(read("web/index.html"),{url:"https://calden.example/packages",runScripts:"outside-only"});
 const w=dom.window;w.state={settings:{packages_enabled:true},me:{id:"owner",role:"admin"},token:"session"};
 let saved;
 w.api=async(path,opts)=>{
  if(path.endsWith("mail-preferences")){
   if(opts){saved=JSON.parse(opts.body);return saved}
   return {carriers:["usps","ups"],mail_previews:true,provider_tracking:false,delivery_photos:false,monita_alerts:false};
  }
  if(path.endsWith("mail-previews"))return {items:[{id:"preview",date:"2026-12-17"}]};
  if(path==="/api/packages/mail-previews/image/preview")return {jpeg_base64:"AAAA"};
  throw Error("unexpected route "+path);
 };
 w.eval(read("web/package-mail-previews.js"));
 await w.caldenPackageMail.load();
 const image=w.document.querySelector("#package-mail-images img");
 assert.ok(image);assert.equal(image.getAttribute("src"),"data:image/jpeg;base64,AAAA");
 const dialog=w.document.getElementById("package-email-dialog");dialog.setAttribute("open","");
 await new Promise(resolve=>setTimeout(resolve,10));
 const form=w.document.getElementById("package-discovery-form");
 assert.equal(form.elements.namedItem("mail_previews").checked,true);
 form.elements.namedItem("provider_tracking").checked=true;
 form.elements.namedItem("delivery_photos").checked=true;
 form.elements.namedItem("monita_alerts").checked=true;
 form.dispatchEvent(new w.Event("submit",{cancelable:true}));
 await new Promise(resolve=>setTimeout(resolve,10));
 assert.deepEqual(saved,{carriers:["ups","usps"],mail_previews:true,provider_tracking:true,delivery_photos:true,monita_alerts:true});
 w.state.me={id:"another",role:"restricted"};await w.caldenPackageMail.load();
 assert.equal(w.document.querySelectorAll("#package-mail-images img").length,0);
 dom.window.close();
});
