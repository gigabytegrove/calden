package api

import (
 "context"
 "crypto/hmac"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "math"
 "net/http"
 "sort"
 "strconv"
 "strings"
 "time"

 "github.com/google/uuid"
 "github.com/jackc/pgx/v5"
)
func(s *server)coveRecipeIngredients(w http.ResponseWriter,r *http.Request){
 if !allowCoveUser(w,r){return}
 id,err:=strconv.ParseInt(r.PathValue("id"),10,64)
 if err!=nil||id<1{writeError(w,400,"Invalid recipe");return}
 s.coveProxy(w,r,"GET","/recipes/"+strconv.FormatInt(id,10)+"/ingredients",nil)
}
type recipeShoppingItem struct{
 Name string `json:"name"`
 Quantity float64 `json:"quantity"`
 Unit string `json:"unit"`
 Notes string `json:"notes"`
}
type recipeShoppingRequest struct{
 RequestID uuid.UUID `json:"request_id"`
 Items []recipeShoppingItem `json:"items"`
 PreviewToken string `json:"preview_token,omitempty"`
}
type recipeShoppingLine struct{
 Name string `json:"name"`
 Unit string `json:"unit"`
 Notes string `json:"notes"`
 Add float64 `json:"add"`
 Before float64 `json:"before"`
 After float64 `json:"after"`
 ExistingID *uuid.UUID `json:"existing_id,omitempty"`
 ExistingUpdatedAt *time.Time `json:"existing_updated_at,omitempty"`
 Warning string `json:"warning,omitempty"`
}
type recipeShoppingExisting struct{ID uuid.UUID;Name,Unit string;Quantity float64;UpdatedAt time.Time}
func recipeShoppingKey(name,unit string)string{return strings.ToLower(strings.Join(strings.Fields(name)," "))+"\x00"+unit}
func recipeShoppingUnit(unit string)(string,float64){
 switch unit{
 case "kg":return "g",1000
 case "g":return "g",1
 case "lb":return "g",453.59237
 case "oz":return "g",28.349523125
 case "L":return "mL",1000
 case "mL":return "mL",1
 default:return unit,1
 }
}
func recipeRound(v float64)float64{return math.Round(v*1000)/1000}
func normalizeRecipeShopping(items []recipeShoppingItem)([]recipeShoppingItem,bool){
 if len(items)==0||len(items)>200{return nil,false}
 merged:=map[string]recipeShoppingItem{}
 for _,item:=range items{
  item.Name=strings.Join(strings.Fields(item.Name)," ");item.Notes=strings.TrimSpace(item.Notes)
  normalized,ok:=normalizeShoppingItem(shoppingItemInput{Name:item.Name,Quantity:item.Quantity,Unit:item.Unit,Notes:item.Notes})
  if !ok{return nil,false}
  item.Name=normalized.Name;item.Unit=normalized.Unit;item.Quantity=recipeRound(item.Quantity)
  family,factor:=recipeShoppingUnit(item.Unit);key:=recipeShoppingKey(item.Name,family)
  old,exists:=merged[key]
  if exists{
   _,oldFactor:=recipeShoppingUnit(old.Unit)
   old.Quantity=recipeRound(old.Quantity+item.Quantity*factor/oldFactor)
   if old.Notes!=item.Notes&&item.Notes!=""{if old.Notes!=""{old.Notes+="; "};old.Notes+=item.Notes}
   if old.Quantity>1000000||len(old.Notes)>2000{return nil,false};merged[key]=old
  }else{merged[key]=item}
 }
 keys:=make([]string,0,len(merged));for k:=range merged{keys=append(keys,k)};sort.Strings(keys)
 out:=make([]recipeShoppingItem,0,len(keys));for _,key:=range keys{out=append(out,merged[key])};return out,true
}
func buildRecipeShoppingPlan(items []recipeShoppingItem,existing []recipeShoppingExisting)([]recipeShoppingLine,error){
 out:=make([]recipeShoppingLine,0,len(items))
 for _,item:=range items{
  line:=recipeShoppingLine{Name:item.Name,Unit:item.Unit,Notes:item.Notes,Add:item.Quantity,After:item.Quantity}
  family,factor:=recipeShoppingUnit(item.Unit)
  matches:=[]recipeShoppingExisting{}
  for _,old:=range existing{oldFamily,_:=recipeShoppingUnit(old.Unit);if recipeShoppingKey(old.Name,oldFamily)==recipeShoppingKey(item.Name,family){matches=append(matches,old)}}
  if len(matches)==1{
   old:=matches[0];_,oldFactor:=recipeShoppingUnit(old.Unit)
   line.Name=old.Name;line.Unit=old.Unit;line.Before=old.Quantity;line.Add=recipeRound(item.Quantity*factor/oldFactor)
   if line.Add<0.001{return nil,errors.New("Converted quantity is below list precision")}
   line.After=recipeRound(line.Before+line.Add);line.ExistingID=&old.ID;line.ExistingUpdatedAt=&old.UpdatedAt
  }else if len(matches)>1{line.Warning="Multiple matching items exist; a separate item will be added."}
  if line.After>1000000{return nil,errors.New("Combined quantity exceeds 1,000,000")}
  out=append(out,line)
 }
 return out,nil
}
func(s *server) recipeShoppingPlan(ctx context.Context,tx pgx.Tx,list,owner uuid.UUID,items []recipeShoppingItem,lock bool)([]recipeShoppingLine,error){
 query:="SELECT id FROM household_shopping_lists WHERE id=$1 AND NOT archived AND (created_by=$2 OR shared)"
 if lock{query+=" FOR UPDATE"}
 var checked uuid.UUID;if err:=tx.QueryRow(ctx,query,list,owner).Scan(&checked);err!=nil{return nil,err}
 query="SELECT id,name,quantity::float8,unit,updated_at FROM household_shopping_items WHERE list_id=$1 AND NOT purchased ORDER BY id LIMIT 5001"
 if lock{query+=" FOR UPDATE"}
 rows,err:=tx.Query(ctx,query,list);if err!=nil{return nil,err}
 existing:=[]recipeShoppingExisting{}
 for rows.Next(){var old recipeShoppingExisting;if err=rows.Scan(&old.ID,&old.Name,&old.Quantity,&old.Unit,&old.UpdatedAt);err!=nil{break};existing=append(existing,old)}
 if err==nil{err=rows.Err()};rows.Close();if err!=nil{return nil,err}
 if len(existing)>5000{return nil,errors.New("Shopping list is too large for ingredient reconciliation")}
 return buildRecipeShoppingPlan(items,existing)
}
func recipeShoppingHash(items []recipeShoppingItem)string{data,_:=json.Marshal(items);sum:=sha256.Sum256(data);return hex.EncodeToString(sum[:])}
func(s *server) recipeShoppingToken(list,owner,request uuid.UUID,items []recipeShoppingItem,lines []recipeShoppingLine)string{
 data,_:=json.Marshal(struct{List,Owner,Request uuid.UUID;Items []recipeShoppingItem;Lines []recipeShoppingLine}{list,owner,request,items,lines})
 mac:=hmac.New(sha256.New,s.jwtSecret);_,_=mac.Write([]byte("calden/recipe-shopping/v1\x00"));_,_=mac.Write(data);return hex.EncodeToString(mac.Sum(nil))
}
func(s *server) readRecipeShopping(w http.ResponseWriter,r *http.Request)(uuid.UUID,recipeShoppingRequest,bool){
 var in recipeShoppingRequest
 if !allowCoveUser(w,r){return uuid.Nil,in,false}
 id,ok:=s.shoppingListAccess(w,r,true);if !ok{return uuid.Nil,in,false}
 r.Body=http.MaxBytesReader(w,r.Body,512<<10)
 if decode(r,&in)!=nil||in.RequestID==uuid.Nil{writeError(w,400,"Choose ingredients and a valid request ID");return uuid.Nil,in,false}
 in.Items,ok=normalizeRecipeShopping(in.Items)
 if !ok{writeError(w,400,"Choose valid names, quantities and units for all selected ingredients");return uuid.Nil,in,false}
 return id,in,true
}
func(s *server) previewRecipeShopping(w http.ResponseWriter,r *http.Request){
 list,in,ok:=s.readRecipeShopping(w,r);if !ok{return}
 owner:=currentActor(r).ID
 tx,err:=s.db.BeginTx(r.Context(),pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly})
 if err!=nil{writeError(w,500,"Could not preview ingredients");return};defer tx.Rollback(r.Context())
 lines,err:=s.recipeShoppingPlan(r.Context(),tx,list,owner,in.Items,false)
 if err!=nil{writeError(w,409,"Could not reconcile ingredients; check the list and quantities");return}
 if err=tx.Commit(r.Context());err!=nil{writeError(w,500,"Could not finish preview");return}
 writeJSON(w,200,map[string]any{"items":lines,"preview_token":s.recipeShoppingToken(list,owner,in.RequestID,in.Items,lines)})
}
func(s *server) importRecipeShopping(w http.ResponseWriter,r *http.Request){
 list,in,ok:=s.readRecipeShopping(w,r);if !ok{return}
 if len(in.PreviewToken)!=64{writeError(w,400,"Preview ingredients before importing");return}
 ctx:=r.Context();owner:=currentActor(r).ID;hash:=recipeShoppingHash(in.Items)
 tx,err:=s.db.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.Serializable})
 if err!=nil{writeError(w,500,"Could not import ingredients");return};defer tx.Rollback(ctx)
 var checked uuid.UUID
 if err=tx.QueryRow(ctx,"SELECT id FROM household_shopping_lists WHERE id=$1 AND NOT archived AND (created_by=$2 OR shared) FOR UPDATE",list,owner).Scan(&checked);err!=nil{writeError(w,409,"Shopping list is no longer available");return}
 var previous string
 err=tx.QueryRow(ctx,"SELECT payload_hash FROM recipe_shopping_imports WHERE list_id=$1 AND user_id=$2 AND request_id=$3",list,owner,in.RequestID).Scan(&previous)
 if err==nil{if previous!=hash{writeError(w,409,"Request ID was used for different ingredients");return};writeJSON(w,200,map[string]bool{"imported":true,"already_imported":true});return}
 if !errors.Is(err,pgx.ErrNoRows){writeError(w,500,"Could not check prior import");return}
 lines,err:=s.recipeShoppingPlan(ctx,tx,list,owner,in.Items,true)
 if err!=nil{writeError(w,409,"Shopping list changed; preview again");return}
 expected:=s.recipeShoppingToken(list,owner,in.RequestID,in.Items,lines)
 if !hmac.Equal([]byte(expected),[]byte(in.PreviewToken)){writeError(w,409,"Shopping list changed; preview again before importing");return}
 for _,line:=range lines{
  if line.ExistingID!=nil{
   _,err=tx.Exec(ctx,"UPDATE household_shopping_items SET quantity=$3,last_edited_by=$4,updated_at=now() WHERE id=$1 AND list_id=$2 AND NOT purchased",*line.ExistingID,list,line.After,owner)
  }else{
   _,err=tx.Exec(ctx,"INSERT INTO household_shopping_items(list_id,name,quantity,unit,notes,created_by,last_edited_by) VALUES($1,$2,$3,$4,$5,$6,$6)",list,line.Name,line.After,line.Unit,line.Notes,owner)
  }
  if err!=nil{writeError(w,409,"Could not import ingredients; no changes saved");return}
 }
 _,err=tx.Exec(ctx,"INSERT INTO recipe_shopping_imports(list_id,user_id,request_id,payload_hash) VALUES($1,$2,$3,$4)",list,owner,in.RequestID,hash)
 if err!=nil{writeError(w,409,"Could not record import; no changes saved");return}
 if err=tx.Commit(ctx);err!=nil{writeError(w,409,"Import could not be confirmed; retry the same request");return}
 s.audit(r,"import","shopping_list",&list,"Imported RecipeCove ingredients",map[string]any{"items":len(lines)})
 writeJSON(w,200,map[string]any{"imported":true,"items":len(lines)})
}
