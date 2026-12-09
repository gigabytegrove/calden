;(function(){
"use strict";
const id=x=>document.getElementById(x),all=x=>Array.from(document.querySelectorAll(x)),safe=escapeHTML,attr=escapeAttr;
const icons={"dashboard":"<svg class=\"v2-icon\" viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.8\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"><path d=\"m3 10 9-7 9 7v11h-7v-7h-4v7H3z\"/></svg>","calendar":"<svg class=\"v2-icon\" viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.8\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"><rect x=\"3\" y=\"5\" width=\"18\" height=\"16\" rx=\"2\"/><path d=\"M7 3v4m10-4v4M3 10h18\"/></svg>","bills":"<svg class=\"v2-icon\" viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.8\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"><path d=\"M6 3h12v18l-3-2-3 2-3-2-3 2V3Zm3 5h6m-6 4h6m-6 4h4\"/></svg>","packages":"<svg class=\"v2-icon\" viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.8\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"><path d=\"m12 2 9 5v10l-9 5-9-5V7l9-5Zm0 10 9-5m-9 5-9-5m9 5v10M7.5 4.5l9 5\"/></svg>","meals":"<svg class=\"v2-icon\" viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.8\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"><path d=\"M4 3v7m4-7v7M6 10v11M3 10h6m9-7v18m0-18c-5 2-5 10 0 11\"/></svg>","more":"<svg class=\"v2-icon\" viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.8\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"><path d=\"M4 12h.01M12 12h.01M20 12h.01\" stroke-width=\"3.5\"/></svg>","search":"<svg class=\"v2-icon\" viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.8\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"><circle cx=\"10.5\" cy=\"10.5\" r=\"6.5\"/><path d=\"m16 16 5 5\"/></svg>","settings":"<svg class=\"v2-icon\" viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.8\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"><circle cx=\"12\" cy=\"12\" r=\"3\"/><path d=\"m12 2 2 3 4-1 2 4-2 3 2 3-2 4-4-1-2 4-2-4-4 1-2-4 2-3-2-3 2-4 4 1z\"/></svg>"};
const sidebar=id("sidebar"),home=id("new-event").parentElement;
const allowed=page=>{const el=document.querySelector('.primary-nav [data-page="'+page+'"]');return !!el&&!el.classList.contains("hidden")};
const empty=t=>'<p class="v2-empty">'+safe(t)+'</p>';
function sync(){
  all("[data-v2-sync]").forEach(x=>x.classList.toggle("hidden",!allowed(x.dataset.v2Sync)));
  const avatar=id("sidebar-avatar"),target=id("v2-account-avatar");
  if(avatar.innerHTML!==target.innerHTML)target.innerHTML=avatar.innerHTML;
  const open=sidebar.classList.contains("open");
  id("mobile-menu").setAttribute("aria-expanded",String(open));id("v2-more").setAttribute("aria-expanded",String(open));
  id("v2-search").classList.toggle("hidden",!allowed("calendar"));
  id("v2-mobile-unread").classList.toggle("hidden",!state.unreadNotifications);
  all(".view-switcher button").forEach(b=>b.setAttribute("aria-pressed",String(Number(b.dataset.days)===state.viewDays)));
}
function mini(){
  const a=state.anchorDate,first=new Date(a.getFullYear(),a.getMonth(),1),next=new Date(a.getFullYear(),a.getMonth()+1,1);
  const week=(state.me?.week_start||state.settings?.week_start)==="monday"?1:0,start=addDays(first,-((first.getDay()-week+7)%7));
  const count=Math.ceil(Math.round((next-start)/86400000)/7)*7;
  let out='<div class="v2-mini-heading"><button type="button" data-v2-month="-1" aria-label="Previous month">‹</button><strong>'+safe(formatDate(first,{month:"short",year:"numeric"}))+'</strong><button type="button" data-v2-month="1" aria-label="Next month">›</button></div><div class="v2-mini-grid">';
  for(let i=0;i<7;i++)out+='<span>'+safe(formatDate(addDays(start,i),{weekday:"short"}))+'</span>';
  for(let i=0;i<count;i++){const d=addDays(start,i),sel=sameDay(d,a),today=sameDay(d,new Date());out+='<button type="button" class="'+(sel?"selected ":"")+(today?"today ":"")+(d.getMonth()!==a.getMonth()?"outside":"")+'" data-v2-date="'+attr(dateInputValue(d))+'" aria-label="'+attr(formatDate(d,{weekday:"long",month:"long",day:"numeric",year:"numeric"}))+'" aria-pressed="'+sel+'"'+(today?' aria-current="date"':'')+'>'+d.getDate()+'</button>'}
  id("v2-mini-calendar").innerHTML=out+"</div>";
}
function members(){
  id("v2-people").innerHTML=[{id:"",display_name:"All members"},...state.users.filter(u=>u.active!==false)].map(u=>'<button class="v2-person" type="button" data-v2-person="'+attr(u.id)+'" aria-pressed="'+(state.filters.person===u.id)+'"><span class="v2-check" aria-hidden="true">'+(state.filters.person===u.id?"✓":"")+'</span><span class="v2-avatar">'+(u.id?avatarMarkup(u):icons.dashboard)+'</span><span>'+safe(u.display_name)+'</span></button>').join("");
}
function row(e,bill){
  const when=bill?"Due "+formatDate(eventStartDate(e),{weekday:"short",month:"short",day:"numeric"}):e.all_day?"All day":formatTime(new Date(e.starts_at));
  const remaining=bill?billRemaining(e):null;
  return '<button type="button" class="v2-row '+(bill?"v2-bill":"v2-agenda")+'" data-v2-event="'+attr(eventKey(e))+'">'+(bill?"":'<span class="v2-time">'+safe(when)+'</span>')+'<span class="v2-row-icon">'+icons[bill?"bills":"calendar"]+'</span><span class="v2-row-copy"><strong>'+safe(e.title)+'</strong>'+(bill?'<small>'+safe(when)+'</small>':(e.location?'<small>'+safe(e.location)+'</small>':"")+avatarMini(e))+'</span>'+(bill?'<span class="v2-amount">'+safe(remaining===null?"Amount pending":(e.bill_amount_is_estimate?"~":"")+money(remaining))+'</span>':"")+'</button>';
}
function overview(){
  const today=startOfDay(new Date()),tomorrow=addDays(today,1),source=state.v2TodayEvents||state.events;
  const events=source.filter(e=>!isBillCalendar(e.calendar_id)&&eventStartDate(e)<tomorrow&&eventEndDate(e)>today).sort((a,b)=>eventStartDate(a)-eventStartDate(b));
  const billsAllowed=state.settings?.bills_enabled!==false&&!state.me?.is_child&&state.calendars.some(c=>c.calendar_type==="bill_pay");
  const bills=billsAllowed?source.filter(e=>isBillCalendar(e.calendar_id)&&!["paid","cleared","no_balance"].includes(billPaymentStatus(e))&&eventStartDate(e)>=addDays(today,-30)&&eventStartDate(e)<addDays(today,32)).sort((a,b)=>eventStartDate(a)-eventStartDate(b)):[];
  const packsAllowed=!!state.settings?.packages_enabled&&!state.me?.is_child,packages=packsAllowed?(window.caldenPackages?.overview()||[]):[];
  const heading=(k,t)=>'<h3>'+icons[k]+'<span>'+t+'</span></h3>';
  let out='<section class="v2-overview-section v2-today">'+heading("calendar","Today")+'<p class="v2-today-date">'+safe(formatDate(today,{weekday:"short",month:"short",day:"numeric",year:"numeric"}))+'</p><div class="v2-timeline">'+(state.v2TodayError?empty("Could not load today’s events."):events.length?events.slice(0,8).map(e=>row(e,false)).join(""):empty("Nothing scheduled today."))+'</div>'+(events.length>8&&allowed("agenda")?'<a href="/agenda" data-v2-route="agenda">View agenda</a>':"")+'</section>';
  if(billsAllowed)out+='<section class="v2-overview-section">'+heading("bills","Outstanding bills")+(state.v2TodayError?empty("Could not load bills."):bills.length?bills.slice(0,4).map(e=>row(e,true)).join(""):empty("No outstanding bills in this period."))+'<a href="/bills" data-v2-route="bills">View bills</a></section>';
  if(packsAllowed)out+='<section class="v2-overview-section">'+heading("packages","Incoming deliveries")+(packages.length?packages.slice(0,4).map(p=>'<button class="v2-row" type="button" data-v2-package="'+attr(p.id)+'"><span class="v2-row-icon">'+icons.packages+'</span><span class="v2-row-copy"><strong>'+safe(p.label)+'</strong><small>'+(p.date?"Arrives "+safe(formatDate(calendarDate(p.date),{weekday:"short",month:"short",day:"numeric"})):"Delivery date pending")+'</small></span><span class="v2-delivery">'+safe(p.status)+'</span></button>').join(""):empty(id("packages-status")?.textContent.startsWith("Couldn't")?"Could not load deliveries.":"No incoming deliveries."))+'<a href="/packages" data-v2-route="packages">View packages</a></section>';
  all(".v2-overview-content").forEach(el=>el.innerHTML=out);
}
function render(){if(!state.me)return;sync();mini();members();overview()}
async function changeDate(d){state.anchorDate=startOfDay(d);history.pushState({calden:true},"",caldenPageURL("calendar"));try{await loadEvents();renderCalendar();renderAgenda()}catch(err){id("calendar-view").textContent="Could not load calendar: "+err.message}}
id("v2-mini-calendar").addEventListener("click",e=>{const day=e.target.closest("[data-v2-date]"),month=e.target.closest("[data-v2-month]");if(day)changeDate(calendarDate(day.dataset.v2Date));else if(month)changeDate(new Date(state.anchorDate.getFullYear(),state.anchorDate.getMonth()+Number(month.dataset.v2Month),1))});
id("v2-people").addEventListener("click",e=>{const b=e.target.closest("[data-v2-person]");if(b){state.filters.person=b.dataset.v2Person;renderCalendar();renderAgenda()}});
all(".v2-overview-content").forEach(el=>el.addEventListener("click",e=>{const b=e.target.closest("[data-v2-event]"),p=e.target.closest("[data-v2-package]"),link=e.target.closest("[data-v2-route]");if(b){const event=(state.v2TodayEvents||state.events).find(x=>eventKey(x)===b.dataset.v2Event);if(event)openEventDetails(event)}if(p)window.caldenPackages?.openPackage(p.dataset.v2Package);if(link&&!e.ctrlKey&&!e.metaKey&&!e.shiftKey&&!e.altKey){e.preventDefault();navigate(link.dataset.v2Route)}}));
id("v2-more").addEventListener("click",()=>{sidebar.classList.toggle("open");sync()});
id("mobile-menu").addEventListener("click",sync);
function searchCalendar(){navigate("calendar");if(state.currentPage==="calendar")id("calendar-search").focus()}
id("v2-search").addEventListener("click",searchCalendar);
id("v2-mobile-search").addEventListener("click",searchCalendar);
document.addEventListener("click",e=>{if(!sidebar.contains(e.target)&&!e.target.closest("#v2-more")){sidebar.classList.remove("open");all(".v2-household,.v2-account").forEach(x=>x.open=false);sync()}});
document.addEventListener("keydown",e=>{if(e.key==="Escape"){const menu=document.activeElement?.closest(".v2-household,.v2-account");if(menu?.open){menu.open=false;menu.querySelector("summary").focus()}if(sidebar.classList.contains("open")){sidebar.classList.remove("open");id("v2-more").focus()}sync()}});
function onNavigate(page){id("app").dataset.page=page;(page==="calendar"?id("v2-event-slot"):page==="agenda"?id("v2-agenda-event-slot"):home).appendChild(id("new-event"));all(".v2-household,.v2-account").forEach(x=>x.open=false);sync()}
const observer=new MutationObserver(sync);observer.observe(document.querySelector(".primary-nav"),{subtree:true,attributes:true,attributeFilter:["class"]});observer.observe(id("sidebar-avatar"),{childList:true,subtree:true});observer.observe(id("notification-nav-badge"),{childList:true,subtree:true,attributes:true,attributeFilter:["class"]});
window.caldenV2={render,navigate:onNavigate};
if(state.me){onNavigate(state.currentPage);render()}
})();