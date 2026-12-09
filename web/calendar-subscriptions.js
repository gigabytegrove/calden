"use strict";
;(()=>{
 const panel=document.getElementById("calendar-subscription-panel"),form=document.getElementById("calendar-subscription-form"),list=document.getElementById("calendar-subscription-list"),status=document.getElementById("calendar-subscription-status");
 const field=n=>form.elements.namedItem(n),base="/api/calendar-subscriptions";
 let items=[],busy=false;
 const admin=()=>state.me?.role==="admin"&&!state.me?.is_child;
 function reset(){form.reset();field("id").value="";field("url").required=true;field("url").value=""}
 function edit(item){reset();for(const name of ["id","name","color","interval_minutes","school_subject_id"])field(name).value=item[name]??"";field("enabled").checked=item.enabled;field("url").required=false;field("name").focus()}
 function render(){
  list.replaceChildren();
  for(const item of items){
   const row=document.createElement("div");row.className="rewards-item";
   const info=document.createElement("div"),name=document.createElement("strong"),detail=document.createElement("small");
   name.textContent=item.name;detail.textContent=(!item.enabled?"Paused":item.last_error?item.last_error:item.last_success?"Last synced "+new Date(item.last_success).toLocaleString():"Pending initial refresh");
   info.append(name,detail);
   const actions=document.createElement("div");actions.className="rewards-controls";
   for(const [label,action] of [["Edit",()=>edit(item)],["Sync now",()=>run(async()=>{await api(base+"/"+item.id+"/sync",{method:"POST",body:"{}"});status.textContent="Refresh queued; check status in a minute."})],["Remove",()=>{if(confirm("Remove this subscription and its imported calendar events?"))run(async()=>{await api(base+"/"+item.id,{method:"DELETE"});reset();await load()})}]]){
    const button=document.createElement("button");button.type="button";button.className="button secondary compact";button.textContent=label;button.disabled=label==="Sync now"&&!item.enabled;button.addEventListener("click",action);actions.append(button);
   }
   row.append(info,actions);list.append(row);
  }
  if(!items.length)list.textContent="No subscriptions configured.";
 }
 async function load(){
  if(!admin())return;
  const token=state.token,owner=state.me.id;
  const [data,schools]=await Promise.all([api(base),state.settings?.school_enabled?api("/api/family/care/school"):Promise.resolve({items:[]})]);
  if(!admin()||state.token!==token||state.me?.id!==owner)return;
  items=data.items||[];const selected=field("school_subject_id").value;
  field("school_subject_id").replaceChildren(new Option("No school link",""));
  for(const school of schools.items||[])if(!school.archived)field("school_subject_id").add(new Option(school.name,school.id));
  field("school_subject_id").value=selected;render();
 }
 async function run(fn){if(!admin()||busy)return;busy=true;status.textContent="Working…";const token=state.token;const submit=form.querySelector("button[type=submit]");submit.disabled=true;try{await fn();if(state.token===token&&status.textContent==="Working…")status.textContent=""}catch(err){if(state.token===token)status.textContent=err.message}finally{busy=false;submit.disabled=false}}
 form.addEventListener("submit",event=>{
  event.preventDefault();if(!admin())return;
  const id=field("id").value,data={name:field("name").value.trim(),url:field("url").value.trim(),color:field("color").value,enabled:field("enabled").checked,interval_minutes:Number(field("interval_minutes").value),school_subject_id:field("school_subject_id").value||null};
  run(async()=>{await api(base+(id?"/"+id:""),{method:id?"PUT":"POST",body:JSON.stringify(data)});reset();await load();status.textContent="Saved. Enabled feeds refresh automatically."});
 });
 document.getElementById("calendar-subscription-reset").addEventListener("click",reset);
 document.getElementById("calendar-subscription-refresh").addEventListener("click",()=>run(load));
 const sync=()=>{panel.classList.toggle("hidden",!admin());if(admin()&&!panel.closest("[data-settings-pane]").classList.contains("hidden"))run(load);else{items=[];list.replaceChildren();reset()}};
 new MutationObserver(sync).observe(panel.closest("[data-settings-pane]"),{attributes:true,attributeFilter:["class"]});
 document.querySelectorAll('[data-settings-tab="integrations"]').forEach(b=>b.addEventListener("click",sync));
 reset();sync();
})();
