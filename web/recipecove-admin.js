;(function(){
 const form=document.getElementById("cove-admin-form");
 if(!form)return;
 const status=document.getElementById("cove-admin-status");
 const field=name=>form.elements.namedItem(name);
 const test=document.getElementById("cove-admin-test");
 const refresh=document.getElementById("cove-admin-refresh");
 let current=null,busy=false;
 const authorized=()=>state.me?.role==="admin"&&!state.me?.is_child;
 function sync(){
  const managed=field("mode").value==="managed";
  field("origin").disabled=busy||!managed;field("origin").required=managed;
  field("key").disabled=busy||!managed;field("mode").disabled=busy;
  form.querySelector('[type="submit"]').disabled=busy||!current;
  test.disabled=busy||!current?.configured;refresh.disabled=busy;
 }
 function show(value){
  current=value;field("mode").value=value.mode;field("origin").value=value.origin||"";field("key").value="";
  field("key").placeholder=value.has_key?"Blank retains key for the same origin":"fnk_ integration key";
  status.textContent=value.configured?"RecipeCove configured.":value.mode==="disabled"?"RecipeCove disabled.":"RecipeCove not configured.";
 }
 async function load(){
  if(!authorized()||busy)return;
  busy=true;sync();
  try{show(await api("/api/integrations/recipecove/config"))}catch(e){current=null;status.textContent=e.message}
  finally{busy=false;sync()}
 }
 field("mode").addEventListener("change",sync);
 refresh.addEventListener("click",load);
 test.addEventListener("click",async()=>{
  if(!authorized()||busy||!current?.configured)return;
  busy=true;sync();
  try{await api("/api/integrations/recipecove/test",{method:"POST"});status.textContent="RecipeCove connection verified."}catch(e){status.textContent=e.message}
  finally{busy=false;sync()}
 });
 form.addEventListener("submit",async e=>{
  e.preventDefault();if(!authorized()||busy||!current)return;
  const mode=field("mode").value;
  if(mode!=="managed"&&mode!==current.mode&&!confirm(mode==="disabled"?"Disable household meal planning?":"Restore the deployment configuration and remove the managed key?"))return;
  const payload={mode,origin:mode==="managed"?field("origin").value.trim():"",key:mode==="managed"?field("key").value.trim():""};
  busy=true;sync();
  try{show(await api("/api/integrations/recipecove/config",{method:"PUT",body:JSON.stringify(payload)}));status.textContent="RecipeCove configuration saved."}catch(e){status.textContent=e.message}
  finally{payload.key="";field("key").value="";busy=false;sync()}
 });
 sync();
 window.caldenCoveAdmin={load};
})();
