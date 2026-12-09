"use strict";
;(()=>{
 const dialog=document.getElementById("record-attachments-dialog");
 const form=document.getElementById("record-attachments-form");
 const list=document.getElementById("record-attachments-list");
 const status=document.getElementById("record-attachments-status");
 let context=null,generation=0,busy=false;
 const current=c=>context===c&&c.token===state.token&&c.user===state.me?.id&&dialog.open;
 const message=(c,value)=>{if(current(c))status.textContent=value};
 function setBusy(c,value){
  if(!current(c))return;
  busy=value;form.querySelector("button").disabled=value;
  list.querySelectorAll("button").forEach(b=>b.disabled=value);
  document.getElementById("record-attachments-close").disabled=value;
 }
 async function load(c){
  const result=await api(c.path);
  if(!current(c))return;
  const items=Array.isArray(result?.items)?result.items:[];
  list.replaceChildren();
  if(!items.length){const p=document.createElement("p");p.className="muted";p.textContent="No attachments yet.";list.append(p)}
  for(const item of items){
   const row=document.createElement("div");row.className="rewards-item";
   const name=document.createElement("strong");name.textContent=item.filename;
   const info=document.createElement("small");info.textContent=Math.ceil(item.size/1024)+" KB";
   const details=document.createElement("div");details.append(name,info);
   const actions=document.createElement("div");actions.className="rewards-controls";
   const download=document.createElement("button");download.type="button";download.className="button secondary compact";download.textContent="Download";
   download.addEventListener("click",()=>run(c,async()=>{
    const response=await fetch(c.path+"/"+encodeURIComponent(item.id),{cache:"no-store",headers:{Authorization:"Bearer "+c.token}});
    if(!response.ok)throw new Error("Could not download attachment.");
    const blob=await response.blob();if(!current(c))return;
    const url=URL.createObjectURL(blob),a=document.createElement("a");a.href=url;a.download=item.filename;document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);
   }));
   actions.append(download);
   if(c.canWrite){
    const remove=document.createElement("button");remove.type="button";remove.className="button danger compact";remove.textContent="Delete";
    remove.addEventListener("click",()=>{if(confirm("Permanently delete this attachment?"))run(c,async()=>{await api(c.path+"/"+encodeURIComponent(item.id),{method:"DELETE"});await load(c);message(c,"Attachment deleted.")})});
    actions.append(remove);
   }
   row.append(details,actions);list.append(row);
  }
 }
 async function run(c,work){
  if(!current(c)||busy)return;
  setBusy(c,true);message(c,"Working…");
  try{await work();if(current(c)&&status.textContent==="Working…")message(c,"")}
  catch(err){message(c,err.message||"Could not complete attachment operation.")}
  finally{setBusy(c,false)}
 }
 form.addEventListener("submit",event=>{
  event.preventDefault();const c=context;if(!c||!c.canWrite||busy)return;
  const file=form.elements.namedItem("file").files[0];if(!file)return;
  if(file.size>10485760){message(c,"Choose a file up to 10 MB.");return}
  run(c,async()=>{const data=new FormData();data.append("file",file);await apiForm(c.path,data);if(!current(c))return;form.reset();await load(c);message(c,"Attachment saved.")});
 });
 document.getElementById("record-attachments-close").addEventListener("click",()=>{if(!busy)dialog.close()});
 dialog.addEventListener("cancel",event=>{if(busy)event.preventDefault()});
 dialog.addEventListener("close",()=>{context=null;busy=false;form.reset();list.replaceChildren();status.textContent=""});
 window.caldenRecordAttachments={open(path,title,canWrite){
  if(dialog.open||!state.token||!state.me)return;
  const c={path,canWrite,user:state.me.id,token:state.token,generation:++generation};context=c;
  document.getElementById("record-attachments-title").textContent=title;
  form.classList.toggle("hidden",!canWrite);form.reset();list.replaceChildren();dialog.showModal();run(c,()=>load(c));
 }};
})();
