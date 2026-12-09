"use strict";
const test=require("node:test"),assert=require("node:assert/strict"),fs=require("node:fs"),path=require("node:path");
const read=p=>fs.readFileSync(path.join(__dirname,"..",p),"utf8");
const html=read("web/index.html"),css=read("web/calden-v2-pages.css");
test("all remaining pages have redesigned title areas",()=>{for(const page of ["dashboard","meals","shopping","routines","school","maintenance","pets","packages","bills","agenda","rewards","chores","people","calendars","categories","notifications","activity","settings"]){const start=html.indexOf('id="page-'+page+'"');assert.ok(start>=0,page);assert.ok(html.slice(start,start+1000).includes("v2-page-glyph"),page)}});
test("all native dialog and setup hooks remain",()=>{for(const id of ["event-dialog","event-details-dialog","bill-payment-dialog","recurrence-scope-dialog","calendar-delete-dialog","package-dialog","package-email-dialog","setup-form","login-form","new-event","v2-agenda-event-slot"])assert.equal((html.match(new RegExp('id="'+id+'"',"g"))||[]).length,1,id);assert.ok(html.includes('/calden-v2-pages.css?v=2.0.1'));assert.ok(css.includes("prefers-reduced-motion"));});
test("settings alerts tab is accepted by the navigation controller",()=>assert.ok(read("web/app.js").includes('["general","calendar","alerts","optional-features","account","integrations","updates","backups","devices"].includes(tab)')));
