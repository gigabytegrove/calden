package api
import("strings";"testing")
func TestPersonalExportScope(t *testing.T){
 if !validPersonalExportSections([]string{"profile","busy"}){t.Fatal("valid sections rejected")}
 for _,bad:=range [][]string{nil,{"profile","profile"},{"passwords"},{"all"}}{if validPersonalExportSections(bad){t.Fatal("accepted invalid sections",bad)}}
 for _,tables:=range personalExportSections{for _,table:=range tables{
  if !strings.Contains(table.Query,"$1"){t.Fatal("missing member scope",table.Name)}
  for _,secret:=range []string{"password_hash","encrypted_password","token_hash","sealed_key","integrations.config"}{
   if strings.Contains(table.Query,secret){t.Fatal("sensitive field",table.Name)}
  }
 }}
}
