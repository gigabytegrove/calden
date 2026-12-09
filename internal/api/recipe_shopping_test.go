package api
import("testing";"github.com/google/uuid")
func TestRecipeShoppingReconciliation(t *testing.T){
 items,ok:=normalizeRecipeShopping([]recipeShoppingItem{{Name:" Flour ",Quantity:1,Unit:"kg"},{Name:"flour",Quantity:500,Unit:"g"}})
 if !ok||len(items)!=1||items[0].Quantity!=1.5{t.Fatal(items,ok)}
 id:=uuid.New()
 lines,err:=buildRecipeShoppingPlan(items,[]recipeShoppingExisting{{ID:id,Name:"Flour",Quantity:500,Unit:"g"}})
 if err!=nil||len(lines)!=1||lines[0].After!=2000||lines[0].ExistingID==nil||*lines[0].ExistingID!=id{t.Fatal(lines,err)}
 lines,err=buildRecipeShoppingPlan(items,[]recipeShoppingExisting{{ID:id,Name:"Flour",Quantity:1,Unit:"each"}})
 if err!=nil||lines[0].ExistingID!=nil{t.Fatal(lines,err)}
}
