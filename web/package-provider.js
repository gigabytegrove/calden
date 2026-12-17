"use strict";
;(()=>{
 const panel=document.getElementById("package-provider-config-panel"),form=document.getElementById("package-provider-config-form"),status=document.getElementById("package-provider-config-status");
 const admin=()=>state.me?.role==="admin"&&!state.me?.is_child;
 const who=()=>state.me?.id+"|"+state.token;
 let busy=false;
 const base="/api/integrations/package-provider";
 async function load(){
  panel.classList.toggle("hidden",!admin());
  if(!admin()||panel.closest("[data-settings-pane]").classList.contains("hidden")){form.reset();return}
  const owner=who();
  try{const data=await api(base);if(owner!==who()||!admin())return;form.elements.namedItem("enabled").checked=data.enabled;form.elements.namedItem("api_key").value="";status.textContent=data.configured?"API key saved.": "No API key configured."}
  catch(err){if(owner===who())status.textContent=err.message}
 }
 form.addEventListener("submit",async event=>{
  event.preventDefault();if(!admin()||busy)return;
  const owner=who(),button=form.querySelector("button");busy=true;button.disabled=true;
  try{
   await api(base,{method:"PUT",body:JSON.stringify({api_key:form.elements.namedItem("api_key").value,enabled:form.elements.namedItem("enabled").checked})});
   if(owner===who()){await load();status.textContent="Tracking configuration saved."}
  }catch(err){if(owner===who())status.textContent=err.message}finally{busy=false;button.disabled=false}
 });
 new MutationObserver(load).observe(panel.closest("[data-settings-pane]"),{attributes:true,attributeFilter:["class"]});
 document.querySelectorAll('[data-settings-tab="integrations"]').forEach(b=>b.addEventListener("click",load));
 load();
})();
