"use strict";
;(()=>{
 const $=id=>document.getElementById(id);
 const panel=$("package-mail-preview-panel"),dialog=$("package-email-dialog"),form=$("package-discovery-form"),select=$("package-mail-day"),host=$("package-mail-images"),status=$("package-mail-preview-status"),prefStatus=$("package-discovery-status");
 const allowed=()=>state.settings?.packages_enabled===true&&state.me&&!state.me.is_child&&state.me.role!=="restricted";
 const identity=()=>state.me?.id+"|"+state.token;
 let entries=[],generation=0,owner=null;
 function reset(){generation++;entries=[];owner=null;host.replaceChildren();select.replaceChildren();panel.classList.add("hidden")}
 async function render(){
  const version=++generation,who=identity(),day=select.value;
  host.replaceChildren();
  const list=entries.filter(item=>item.date===day).slice(0,10);
  status.textContent=list.length?"Loading digest images…":"No embedded mail images for this date.";
  for(const [index,item] of list.entries()){
   try{
    const data=await api("/api/packages/mail-previews/image/"+encodeURIComponent(item.id));
    if(version!==generation||who!==identity()||!allowed())return;
    if(!/^[A-Za-z0-9+/]+={0,2}$/.test(data.jpeg_base64)||data.jpeg_base64.length>350000)throw Error("Invalid image");
    const img=document.createElement("img");img.src="data:image/jpeg;base64,"+data.jpeg_base64;
    img.alt="USPS mail preview "+(index+1)+" for "+day;img.loading="lazy";host.append(img);
   }catch(err){if(version!==generation||who!==identity())return;status.textContent="Some previews could not be loaded."}
  }
  if(version===generation&&who===identity()&&status.textContent==="Loading digest images…")status.textContent=list.length+" mail preview"+(list.length===1?"":"s")+" · email supplied, not verified";
 }
 async function load(){
  if(!allowed()){reset();return}
  const who=identity();if(owner!==who)reset();owner=who;
  const version=++generation;
  try{
   const data=await api("/api/packages/mail-previews");
   if(version!==generation||who!==identity()||!allowed())return;
   entries=Array.isArray(data.items)?data.items:[];
   const previous=select.value;select.replaceChildren();
   for(const day of [...new Set(entries.map(x=>x.date))]){
    const option=document.createElement("option");option.value=day;option.textContent=day;select.append(option);
   }
   if([...select.options].some(o=>o.value===previous))select.value=previous;
   panel.classList.toggle("hidden",!entries.length);await render();
  }catch(err){if(version===generation&&who===identity()){panel.classList.remove("hidden");host.replaceChildren();status.textContent=err.message}}
 }
 async function loadPreferences(){
  if(!allowed()||!dialog.open)return;
  const who=identity();prefStatus.textContent="Loading discovery settings…";
  const controls=[...form.querySelectorAll("input,button")];controls.forEach(el=>el.disabled=true);
  try{
   const data=await api("/api/packages/mail-preferences");
   if(who!==identity()||!dialog.open)return;
   form.querySelectorAll('[name="carrier"]').forEach(el=>el.checked=data.carriers.includes(el.value));
   form.elements.namedItem("mail_previews").checked=data.mail_previews;
   form.elements.namedItem("provider_tracking").checked=data.provider_tracking;
   form.elements.namedItem("delivery_photos").checked=data.delivery_photos;
   form.elements.namedItem("monita_alerts").checked=data.monita_alerts;
   prefStatus.textContent="";
   controls.forEach(el=>el.disabled=false);
  }catch(err){if(who===identity()&&dialog.open)prefStatus.textContent=err.message}
 }
 form.addEventListener("submit",async e=>{
  e.preventDefault();if(!allowed())return;
  const who=identity(),button=form.querySelector("button");button.disabled=true;
  try{
   await api("/api/packages/mail-preferences",{method:"PUT",body:JSON.stringify({carriers:[...form.querySelectorAll('[name="carrier"]:checked')].map(el=>el.value),mail_previews:form.elements.namedItem("mail_previews").checked,provider_tracking:form.elements.namedItem("provider_tracking").checked,delivery_photos:form.elements.namedItem("delivery_photos").checked,monita_alerts:form.elements.namedItem("monita_alerts").checked})});
   if(who===identity()){prefStatus.textContent="Discovery settings saved.";load()}
  }catch(err){if(who===identity())prefStatus.textContent=err.message}finally{button.disabled=false}
 });
 select.addEventListener("change",render);
 $("package-mail-clear").addEventListener("click",async()=>{
  if(!allowed()||!confirm("Permanently delete your saved USPS mail previews? Packages will be retained."))return;
  try{await api("/api/packages/mail-previews",{method:"DELETE"});await load()}catch(err){status.textContent=err.message}
 });
 new MutationObserver(()=>{if(dialog.open)loadPreferences();else form.reset()}).observe(dialog,{attributes:true,attributeFilter:["open"]});
 // Clear sensitive content when the active account, session or feature changes.
 setInterval(()=>{if(owner&&(!allowed()||identity()!==owner))reset()},1000);
 window.caldenPackageMail={load,reset};
})();
