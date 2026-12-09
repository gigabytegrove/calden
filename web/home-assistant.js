"use strict";
;(()=>{
 const base="/api/integrations/home-assistant",panel=document.getElementById("ha-config-panel"),form=document.getElementById("ha-config-form"),grantForm=document.getElementById("ha-grant-form"),status=document.getElementById("ha-config-status"),list=document.getElementById("ha-grants-list"),people=document.getElementById("ha-grant-people"),section=document.getElementById("ha-grants-section"),dash=document.getElementById("ha-dashboard-panel"),devices=document.getElementById("ha-dashboard-devices"),dashStatus=document.getElementById("ha-dashboard-status");
 const field=(f,n)=>f.elements.namedItem(n),admin=()=>state.me?.role==="admin"&&!state.me?.is_child,adult=()=>state.me&&!state.me.is_child&&state.me.role!=="restricted";
 const active=()=>({token:state.token,user:state.me?.id}),same=c=>state.token===c.token&&state.me?.id===c.user;
 let current=null,catalog=[],busy=false,dashBusy=false;
 const button=(label,fn)=>{const b=document.createElement("button");b.type="button";b.className="button secondary compact";b.textContent=label;b.addEventListener("click",fn);return b};
 function clearGrant(){
  grantForm.reset();fillEntities("");fillPeople([],[]);
 }
 function fillEntities(selected){
  const select=field(grantForm,"entity_id");select.replaceChildren(new Option("Choose a device",""));
  const seen=new Set();
  for(const item of [...catalog,...(current?.grants||[]).map(g=>({entity_id:g.entity_id,name:g.label}))]){
   if(seen.has(item.entity_id))continue;seen.add(item.entity_id);select.add(new Option((item.name||item.entity_id)+" · "+item.entity_id,item.entity_id));
  }
  select.value=selected;
 }
 function controllable(id){return /^(light|switch|fan)\./.test(id)}
 function fillPeople(view,control){
  people.replaceChildren();
  for(const person of state.users||[]){
   if(person.active===false||person.is_child||person.role==="restricted")continue;
   const row=document.createElement("div");row.className="form-actions";
   const name=document.createElement("strong");name.textContent=person.display_name;row.append(name);
   for(const [kind,values] of [["view",view],["control",control]]){
    const label=document.createElement("label"),input=document.createElement("input");input.type="checkbox";input.name=kind;input.value=person.id;input.checked=values.includes(person.id);
    if(kind==="control")input.disabled=!controllable(field(grantForm,"entity_id").value);
    label.append(input,document.createTextNode(kind==="view"?" View":" Control"));row.append(label);
    input.addEventListener("change",()=>{if(kind==="control"&&input.checked)row.querySelector('[name="view"]').checked=true;if(kind==="view"&&!input.checked)row.querySelector('[name="control"]').checked=false});
   }
   people.append(row);
  }
 }
 function edit(g){fillEntities(g.entity_id);field(grantForm,"label").value=g.label;fillPeople(g.view_users||[],g.control_users||[])}
 function renderConfig(){
  field(form,"origin").value=current.origin||"";field(form,"token").value="";field(form,"enabled").checked=!!current.enabled;section.classList.toggle("hidden",!current.configured);list.replaceChildren();
  for(const g of current.grants||[]){
   const row=document.createElement("div");row.className="rewards-item";const name=document.createElement("strong");name.textContent=g.label+" · "+g.entity_id;row.append(name);
   const actions=document.createElement("div");actions.className="rewards-controls";
   actions.append(button("Edit",()=>edit(g)),button("Revoke",()=>{if(confirm("Remove all Calden access to this device?"))run(async()=>{await api(base+"/grants/"+encodeURIComponent(g.entity_id),{method:"DELETE"});await loadConfig()})}));row.append(actions);list.append(row);
  }
  if(!list.children.length)list.textContent="No devices are shared.";
  clearGrant();
 }
 async function loadConfig(){if(!admin())return;const c=active(),result=await api(base+"/config");if(!same(c)||!admin())return;current=result;renderConfig()}
 async function run(fn){if(!admin()||busy)return;const c=active();busy=true;status.textContent="Working…";try{await fn();if(same(c)&&status.textContent==="Working…")status.textContent=""}catch(e){if(same(c))status.textContent=e.message}finally{busy=false}}
 form.addEventListener("submit",event=>{event.preventDefault();const origin=field(form,"origin").value.trim();if(current?.configured&&current.origin!==origin&&!confirm("Changing servers removes all previous device grants. Continue?"))return;run(async()=>{await api(base+"/config",{method:"PUT",body:JSON.stringify({origin,token:field(form,"token").value,enabled:field(form,"enabled").checked})});catalog=[];await loadConfig();status.textContent="Connection verified and saved."})});
 document.getElementById("ha-disconnect").addEventListener("click",()=>{if(confirm("Disconnect Home Assistant and revoke all Calden device grants?"))run(async()=>{await api(base+"/config",{method:"DELETE"});catalog=[];await loadConfig()})});
 document.getElementById("ha-discover").addEventListener("click",()=>run(async()=>{const result=await api(base+"/discover");catalog=result.items||[];clearGrant();status.textContent=catalog.length+" supported entities found."}));
 field(grantForm,"entity_id").addEventListener("change",()=>{const id=field(grantForm,"entity_id").value,existing=current?.grants?.find(g=>g.entity_id===id);if(existing){edit(existing);return}field(grantForm,"label").value=catalog.find(g=>g.entity_id===id)?.name||id;fillPeople([],[])});
 document.getElementById("ha-grant-clear").addEventListener("click",clearGrant);
 grantForm.addEventListener("submit",event=>{event.preventDefault();const id=field(grantForm,"entity_id").value,values=new FormData(grantForm);run(async()=>{await api(base+"/grants/"+encodeURIComponent(id),{method:"PUT",body:JSON.stringify({label:field(grantForm,"label").value.trim(),view_users:values.getAll("view"),control_users:values.getAll("control")})});await loadConfig();status.textContent="Device permissions saved."})});
 async function loadDevices(){
  if(!adult()){dash.classList.add("hidden");devices.replaceChildren();return}
  if(dashBusy)return;dashBusy=true;const c=active();
  try{
   const data=await api(base+"/devices");if(!same(c))return;
   devices.replaceChildren();dash.classList.toggle("hidden",!data.enabled||!(data.items||[]).length);dashStatus.textContent="";
   for(const item of data.items||[]){
    const row=document.createElement("div");row.className="rewards-item";const info=document.createElement("div"),name=document.createElement("strong"),detail=document.createElement("small");name.textContent=item.label;detail.textContent=item.state+(item.unit?" "+item.unit:"");info.append(name,detail);row.append(info);
    if(item.can_control){
     const action=item.state==="on"?"turn_off":"turn_on",b=button(action==="turn_on"?"Turn on":"Turn off",async()=>{
      if(dashBusy||!same(c)||!confirm((action==="turn_on"?"Turn on ":"Turn off ")+item.label+"?"))return;
      dashBusy=true;b.disabled=true;try{await api(base+"/devices/"+encodeURIComponent(item.entity_id)+"/action",{method:"POST",body:JSON.stringify({action})});dashBusy=false;await loadDevices();if(same(c))dashStatus.textContent="Command accepted. Check the reported device state."}catch(err){if(same(c))dashStatus.textContent=err.message}finally{dashBusy=false;b.disabled=false}
     });row.append(b);
    }
    devices.append(row);
   }
  }catch(e){if(same(c)){devices.replaceChildren();dash.classList.remove("hidden");dashStatus.textContent=e.message}}finally{dashBusy=false}
 }
 const showAdmin=()=>{panel.classList.toggle("hidden",!admin());if(admin()&&!panel.closest("[data-settings-pane]").classList.contains("hidden"))run(loadConfig);else{current=null;catalog=[];list.replaceChildren();form.reset();section.classList.add("hidden")}};
 new MutationObserver(showAdmin).observe(panel.closest("[data-settings-pane]"),{attributes:true,attributeFilter:["class"]});
 document.querySelectorAll('[data-settings-tab="integrations"]').forEach(x=>x.addEventListener("click",showAdmin));
 const page=document.getElementById("page-dashboard");
 new MutationObserver(()=>{if(!page.classList.contains("hidden"))loadDevices();else{dash.classList.add("hidden");devices.replaceChildren()}}).observe(page,{attributes:true,attributeFilter:["class"]});
 document.getElementById("ha-dashboard-refresh").addEventListener("click",loadDevices);showAdmin();
})();
