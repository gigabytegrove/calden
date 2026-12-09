"use strict";
;(()=>{
 const panel=document.getElementById("personal-export-panel"),form=document.getElementById("personal-export-form"),status=document.getElementById("personal-export-status");
 if(!panel||!form)return;
 const sync=()=>panel.classList.toggle("hidden",!state.me||!!state.me.is_child);
 document.querySelectorAll('[data-settings-tab="account"],[data-page="settings"]').forEach(b=>b.addEventListener("click",sync));
 // The account view can also be reached through a direct route.
 new MutationObserver(sync).observe(panel.closest("[data-settings-pane]"),{attributes:true,attributeFilter:["class"]});
 form.addEventListener("submit",async event=>{
  event.preventDefault();if(!state.me||state.me.is_child)return;
  const sections=[...new FormData(form).getAll("section")];
  if(!sections.length){status.textContent="Choose at least one section.";return}
  const button=form.querySelector("button[type=submit]"),token=state.token,user=state.me.id;button.disabled=true;status.textContent="Preparing your private export…";
  try{
   const response=await fetch("/api/me/export",{method:"POST",cache:"no-store",headers:{"Content-Type":"application/json",Authorization:"Bearer "+token},body:JSON.stringify({sections})});
   if(!response.ok){const body=await response.json().catch(()=>null);throw new Error(body?.error||"Export could not be created.")}
   const blob=await response.blob();
   if(state.token!==token||state.me?.id!==user)return;
   const url=URL.createObjectURL(blob),a=document.createElement("a");a.href=url;a.download="calden-my-data.json";document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);
   status.textContent="Your selected records were downloaded.";
  }catch(err){if(state.token===token&&state.me?.id===user)status.textContent=err.message}
  finally{button.disabled=false}
 });
 sync();
})();
