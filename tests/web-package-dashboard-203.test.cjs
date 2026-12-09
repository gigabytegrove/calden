"use strict";
const test=require("node:test"),assert=require("node:assert/strict"),fs=require("node:fs"),vm=require("node:vm"),path=require("node:path");
const read=p=>fs.readFileSync(path.join(__dirname,"..",p),"utf8");
test("archive remains separate from authenticated permanent owner deletion",()=>{
 const go=read("internal/api/packages.go"),api=read("internal/api/api.go"),html=read("web/index.html"),js=read("web/packages.js");
 assert.match(api,/DELETE \/api\/packages\/\{id\}\/permanent", s\.auth/);
 assert.ok(go.includes("DELETE FROM package_shipments WHERE id=$1 AND owner_id=$2"));
 assert.ok(go.includes("WHERE archived AND owner_id=$1"));
 assert.ok(go.includes("SET archived=true"));
 assert.ok(read("internal/store/migrations/041_package_tracking.sql").includes("REFERENCES package_shipments(id) ON DELETE CASCADE"));
 assert.ok(html.includes('id="package-permanent-delete"'));
 assert.ok(html.includes('value="archived"'));
 assert.ok(js.includes('/permanent'));
 assert.doesNotThrow(()=>new vm.Script(js));
});
test("browser dashboard identifier is scoped to its authenticated member",()=>{
 const go=read("internal/api/dashboard_preferences.go"),js=read("web/app.js");
 assert.ok(go.includes("WHERE user_id=$1 AND device_id=$2"));
 assert.ok(go.includes("currentActor(r).ID,device"));
 assert.ok(go.includes("sanitizeChildDashboard(out,currentActor(r))"));
 assert.ok(read("internal/store/migrations/044_dashboard_device_preferences.sql").includes("PRIMARY KEY(user_id,device_id)"));
 assert.ok(js.includes('headers["X-Calden-Dashboard-Device"]=device'));
 assert.doesNotThrow(()=>new vm.Script(js));
});
