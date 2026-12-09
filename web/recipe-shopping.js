"use strict";
;(()=>{
 const dialog=document.getElementById("recipe-shopping-dialog"),form=document.getElementById("recipe-shopping-form"),host=document.getElementById("recipe-shopping-items"),preview=document.getElementById("recipe-shopping-preview"),plan=document.getElementById("recipe-shopping-plan"),status=document.getElementById("recipe-shopping-status"),confirmButton=document.getElementById("recipe-shopping-confirm"),close=document.getElementById("recipe-shopping-close");
 const units=["each","pack","box","bag","lb","oz","kg","g","L","mL"];
 const aliases={each:"each",piece:"each",pieces:"each",pack:"pack",packs:"pack",package:"pack",packages:"pack",box:"box",boxes:"box",bag:"bag",bags:"bag",lb:"lb",lbs:"lb",pound:"lb",pounds:"lb",oz:"oz",ounce:"oz",ounces:"oz",kg:"kg",kilogram:"kg",kilograms:"kg",g:"g",gram:"g",grams:"g",l:"L",liter:"L",liters:"L",ml:"mL",milliliter:"mL",milliliters:"mL"};
 let context=null,busy=false,pending=null,uncertain=false;
 function quantity(value){
  value=String(value||"").trim().replace(/[¼½¾⅓⅔⅛⅜⅝⅞]/g,c=>" "+({"¼":"1/4","½":"1/2","¾":"3/4","⅓":"1/3","⅔":"2/3","⅛":"1/8","⅜":"3/8","⅝":"5/8","⅞":"7/8"}[c])).trim();
  if(!/^\d+(?:\.\d+|\/\d+)?(?:\s+\d+\/\d+)?$/.test(value))return null;
  const result=value.split(/\s+/).reduce((sum,part)=>{const p=part.split("/").map(Number);return sum+(p.length===1?p[0]:p[0]/p[1])},0);
  return Number.isFinite(result)&&result>0?result:null;
 }
 function parseAmount(raw,ratio){
  const m=String(raw||"").trim().match(/^([\d\s./¼½¾⅓⅔⅛⅜⅝⅞]+)\s*([a-zA-Z. ]*)$/);
  if(!m)return null;
  const n=quantity(m[1]),unit=aliases[m[2].trim().toLowerCase().replace(/\.$/,"")||"each"];
  if(!n||!unit||ratio===null)return null;
  const amount=Math.round(n*ratio*1000)/1000;
  return amount>=0.001&&amount<=1000000?{amount,unit}:null;
 }
 function requestID(){const b=crypto.getRandomValues(new Uint8Array(16));b[6]=(b[6]&15)|64;b[8]=(b[8]&63)|128;const h=[...b].map(x=>x.toString(16).padStart(2,"0")).join("");return h.slice(0,8)+"-"+h.slice(8,12)+"-"+h.slice(12,16)+"-"+h.slice(16,20)+"-"+h.slice(20)}
 const active=c=>dialog.open&&context===c&&state.token===c.token&&state.me?.id===c.owner;
 function invalidate(){if(uncertain)return;pending=null;preview.classList.add("hidden");plan.replaceChildren()}
 function setBusy(value){busy=value;close.disabled=value;confirmButton.disabled=value;form.querySelectorAll("input,select,button").forEach(x=>x.disabled=value||uncertain)}
 function rowFor(item,ratio){
  const row=document.createElement("div");row.className="stack recipe-ingredient";
  const parsed=parseAmount(item.amount,ratio),label=document.createElement("label"),checked=document.createElement("input");
  checked.type="checkbox";checked.checked=!!parsed;checked.className="recipe-include";label.append(checked,document.createTextNode(" "+item.name+" · "+(item.amount||"Quantity unspecified")));row.append(label);
  const fields=document.createElement("div");fields.className="family-pref-grid";
  const qLabel=document.createElement("label");qLabel.textContent="Quantity";const q=document.createElement("input");q.type="number";q.min="0.001";q.max="1000000";q.step="0.001";q.className="recipe-quantity";q.value=parsed?.amount??"";qLabel.append(q);
  const unitLabel=document.createElement("label");unitLabel.textContent="Unit";const unit=document.createElement("select");unit.className="recipe-unit";for(const u of units)unit.add(new Option(u,u));unit.value=parsed?.unit||"each";unitLabel.append(unit);fields.append(qLabel,unitLabel);row.append(fields);
  row.dataset.name=String(item.name);row.dataset.note="RecipeCove: "+String(item.amount||"quantity unspecified");
  if(!parsed){const note=document.createElement("p");note.className="muted";note.textContent="Review measurement and select this ingredient manually.";row.append(note)}
  return row;
 }
 async function open(meal){
  if(dialog.open||!state.me||state.me.is_child||state.me.role==="restricted")return;
  const c={token:state.token,owner:state.me.id};context=c;pending=null;uncertain=false;host.replaceChildren();plan.replaceChildren();preview.classList.add("hidden");dialog.showModal();status.textContent="Loading ingredients and shopping lists…";setBusy(true);
  try{
   const [recipe,lists]=await Promise.all([api("/api/integrations/recipecove/recipes/"+encodeURIComponent(meal.recipe_id)+"/ingredients"),api("/api/shopping/lists")]);
   if(!active(c))return;
   if(!Array.isArray(recipe.items))throw Error("RecipeCove did not return ingredients.");
   const original=quantity(recipe.servings),target=Number(meal.servings);
   const ratio=original&&target>0?target/original:null;
   document.getElementById("recipe-shopping-source").textContent=recipe.title+" · "+target+" planned servings"+(ratio===null?" · Recipe serving count needs manual review":" · Scaled from "+original+" servings");
   const select=form.elements.namedItem("list_id");select.replaceChildren(new Option("Choose a list",""));
   for(const list of lists.items||[])if(!list.archived)select.add(new Option(list.name,list.id));
   for(const item of recipe.items)host.append(rowFor(item,ratio));
   status.textContent=recipe.items.length?"":"This recipe has no ingredients.";
  }catch(err){if(active(c))status.textContent=err.message}
  finally{if(active(c))setBusy(false)}
 }
 form.addEventListener("input",invalidate);form.addEventListener("change",invalidate);
 form.addEventListener("submit",async event=>{
  event.preventDefault();const c=context;if(!c||!active(c)||busy||uncertain)return;
  const items=[];
  for(const row of host.querySelectorAll(".recipe-ingredient"))if(row.querySelector(".recipe-include").checked){
   const q=Number(row.querySelector(".recipe-quantity").value),unit=row.querySelector(".recipe-unit").value;
   if(!Number.isFinite(q)||q<0.001||q>1000000){status.textContent="Enter a valid quantity for every selected ingredient.";return}
   items.push({name:row.dataset.name,quantity:q,unit,notes:row.dataset.note});
  }
  if(!items.length){status.textContent="Select at least one ingredient.";return}
  const list=form.elements.namedItem("list_id").value;if(!list)return;
  invalidate();setBusy(true);status.textContent="Reconciling list quantities…";
  try{
   const payload={request_id:requestID(),items},result=await api("/api/shopping/lists/"+encodeURIComponent(list)+"/recipe-preview",{method:"POST",body:JSON.stringify(payload)});
   if(!active(c))return;
   pending={list,payload:{...payload,preview_token:result.preview_token}};
   plan.replaceChildren();
   for(const item of result.items||[]){const line=document.createElement("p");line.textContent=item.name+": "+(item.existing_id?item.before+" + "+item.add+" = "+item.after:item.after+" (new item)")+" "+item.unit+(item.warning?" · "+item.warning:"");plan.append(line)}
   preview.classList.remove("hidden");status.textContent="Review the changes, then confirm.";
  }catch(err){if(active(c))status.textContent=err.message}
  finally{if(active(c))setBusy(false)}
 });
 confirmButton.addEventListener("click",async()=>{
  const c=context,p=pending;if(!c||!active(c)||busy||!p)return;
  setBusy(true);status.textContent="Importing ingredients…";
  try{
   await api("/api/shopping/lists/"+encodeURIComponent(p.list)+"/recipe-import",{method:"POST",body:JSON.stringify(p.payload)});
   if(!active(c))return;
   uncertain=false;invalidate();status.textContent="Ingredients imported into your shopping list.";host.replaceChildren();form.classList.add("hidden");
  }catch(err){if(active(c)){
    uncertain=!err.status||err.status>=500||err.message.includes("could not be confirmed");
    if(!uncertain)invalidate();
    status.textContent=uncertain?"Import outcome uncertain. Retry Confirm import using this same request.":err.message;
  }}finally{if(active(c))setBusy(false)}
 });
 close.addEventListener("click",()=>{if(!busy&&(!uncertain||confirm("The import may have completed. Check the shopping list before starting a new import. Close anyway?")))dialog.close()});
 dialog.addEventListener("cancel",event=>{if(busy||uncertain)event.preventDefault()});
 dialog.addEventListener("close",()=>{context=null;pending=null;uncertain=false;busy=false;host.replaceChildren();plan.replaceChildren();status.textContent="";form.classList.remove("hidden");form.reset()});
 window.caldenRecipeShopping={open};
})();
