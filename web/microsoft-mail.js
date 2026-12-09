"use strict";
;(()=>{
 const configBase="/api/integrations/microsoft-mail/config",base="/api/packages/microsoft";
 const panel=document.getElementById("microsoft-config-panel"),form=document.getElementById("microsoft-config-form"),configStatus=document.getElementById("microsoft-config-status"),dialog=document.getElementById("package-email-dialog"),status=document.getElementById("microsoft-mail-status");
 const connect=document.getElementById("microsoft-connect"),toggle=document.getElementById("microsoft-toggle"),check=document.getElementById("microsoft-check"),disconnect=document.getElementById("microsoft-disconnect");
 const admin=()=>state.me?.role==="admin"&&!state.me?.is_child,adult=()=>state.me&&!state.me.is_child&&state.me.role!=="restricted",field=n=>form.elements.namedItem(n);
 const session=()=>({token:state.token,user:state.me?.id}),same=c=>state.token===c.token&&state.me?.id===c.user;
 let config=null,mail=null,busy=false,configBusy=false;
 function renderConfig(){
  field("client_id").value=config?.client_id||"";field("tenant").value=config?.tenant||"common";field("redirect_uri").value=config?.redirect_uri||location.origin+"/api/packages/microsoft/callback";field("client_secret").value="";field("enabled").checked=!!config?.enabled;
 }
 async function loadConfig(){if(!admin())return;const c=session(),data=await api(configBase);if(same(c)&&admin()){config=data;renderConfig()}}
 async function showConfig(){
  panel.classList.toggle("hidden",!admin());
  if(!admin()||panel.closest("[data-settings-pane]").classList.contains("hidden")){config=null;form.reset();return}
  try{await loadConfig();configStatus.textContent=""}catch(err){configStatus.textContent=err.message}
 }
 form.addEventListener("submit",async event=>{
  event.preventDefault();if(!admin()||configBusy)return;
  const c=session(),data={client_id:field("client_id").value.trim(),tenant:field("tenant").value.trim(),redirect_uri:field("redirect_uri").value.trim(),client_secret:field("client_secret").value,enabled:field("enabled").checked};
  if(config?.configured&&(config.client_id!==data.client_id||config.tenant!==data.tenant)&&!confirm("Changing the Microsoft app or tenant disconnects all Microsoft mailboxes. Continue?"))return;
  const submit=form.querySelector("button[type=submit]");configBusy=true;submit.disabled=true;configStatus.textContent="Saving configuration…";
  try{config=await api(configBase,{method:"PUT",body:JSON.stringify(data)});if(same(c)){renderConfig();configStatus.textContent="Configuration saved. Members can now authorize their mailboxes."}}catch(err){if(same(c))configStatus.textContent=err.message}
  finally{configBusy=false;submit.disabled=false}
 });
 async function load(){
  if(!adult()||!dialog.open)return;const c=session(),data=await api(base);if(!same(c)||!dialog.open)return;
  mail=data;connect.disabled=!data.available;connect.textContent=data.connected?"Reconnect Microsoft mailbox":"Connect Microsoft mailbox";
  for(const b of [toggle,check,disconnect])b.classList.toggle("hidden",!data.connected);
  toggle.textContent=data.enabled?"Pause scans":"Resume scans";toggle.disabled=!data.available;check.disabled=!data.enabled||!data.available;
  status.textContent=!data.available?"Microsoft OAuth is not enabled by your administrator.":!data.connected?"No Microsoft mailbox connected.":(data.enabled?"Automatic inbox checks enabled. ":"Inbox checks paused. ")+(data.last_scan?"Last check: "+new Date(data.last_scan).toLocaleString()+". ":"First check pending. ")+(data.last_scan?"Packages imported: "+Number(data.last_imported||0)+". ":"")+(data.last_error||"");
 }
 async function run(work){
  if(!adult()||busy)return;const c=session();busy=true;status.textContent="Working…";connect.disabled=true;toggle.disabled=true;check.disabled=true;disconnect.disabled=true;
  try{await work();if(same(c)&&status.textContent==="Working…")await load()}catch(err){if(same(c)&&dialog.open)status.textContent=err.message}finally{busy=false;disconnect.disabled=false;connect.disabled=!mail?.available;toggle.disabled=!mail?.available;check.disabled=!mail?.available||!mail?.enabled}
 }
 connect.addEventListener("click",()=>run(async()=>{const result=await api(base+"/authorize",{method:"POST",body:"{}"});const target=new URL(result.authorization_url);if(target.protocol!=="https:"||target.hostname!=="login.microsoftonline.com")throw Error("Invalid Microsoft authorization URL");location.assign(target.href)}));
 toggle.addEventListener("click",()=>run(async()=>{await api(base,{method:"PUT",body:JSON.stringify({enabled:!mail.enabled})});await load()}));
 check.addEventListener("click",()=>run(async()=>{await api(base+"/check",{method:"POST",body:"{}"});status.textContent="Inbox check queued. Refresh status shortly."}));
 disconnect.addEventListener("click",()=>{if(confirm("Disconnect this Microsoft mailbox? Existing packages will be retained. You can also revoke the application in your Microsoft account."))run(async()=>{await api(base,{method:"DELETE"});await load()})});
 document.getElementById("microsoft-status-refresh").addEventListener("click",()=>run(load));
 new MutationObserver(()=>{if(dialog.open)run(load);else{mail=null;status.textContent=""}}).observe(dialog,{attributes:true,attributeFilter:["open"]});
 new MutationObserver(showConfig).observe(panel.closest("[data-settings-pane]"),{attributes:true,attributeFilter:["class"]});
 document.querySelectorAll('[data-settings-tab="integrations"]').forEach(b=>b.addEventListener("click",showConfig));
 const result=new URLSearchParams(location.search).get("microsoft");
 if(["connected","cancelled","failed"].includes(result)){
  const showResult=()=>{if(!adult()||state.currentPage!=="packages")return false;const node=document.getElementById("packages-status");node.textContent=result==="connected"?"Microsoft mailbox connected. The initial inbox scan is queued.":result==="cancelled"?"Microsoft authorization was cancelled.":"Microsoft authorization failed. Check the app registration, redirect URL and consent, then try again.";history.replaceState({calden:true},"","/packages");return true};
  let attempts=0;const timer=setInterval(()=>{if(showResult()||++attempts>=30)clearInterval(timer)},500);
 }
 showConfig();
})();
