"use strict";
const test=require("node:test"),assert=require("node:assert/strict"),fs=require("node:fs"),path=require("node:path");
const read=p=>fs.readFileSync(path.join(__dirname,"..",p),"utf8");
test("Calden 2.0 preserves DOM hooks and official artwork",()=>{const html=read("web/index.html");const version=read("VERSION").trim();assert.match(version,/^\d+\.\d+\.\d+$/);for(const id of ["calendar-view","calendar-strip","calendar-person-filter","calendar-category-filter","calendar-search","new-event","v2-mini-calendar","v2-people","sidebar","mobile-menu","nav-add"])assert.equal((html.match(new RegExp('id="'+id+'"',"g"))||[]).length,1,id);assert.ok(html.includes('/assets/calden-logo.svg'));assert.ok(html.includes('/calden-v2.css?v='+version));assert.ok(html.includes('/calden-v2.js?v='+version))});
test("scripts parse",()=>{for(const p of ["web/app.js","web/packages.js","web/calden-v2.js"])assert.doesNotThrow(()=>new Function(read(p)))});
test("month grid uses whole weeks",()=>{const js=read("web/app.js");assert.ok(js.includes("if(state.viewDays===30)anchor.setDate(1)"));assert.ok(js.includes("Math.ceil(Math.round((monthEnd-start)/86400000)/7)*7"))});
