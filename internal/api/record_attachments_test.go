package api

import "testing"

func TestRecordAttachmentTypes(t *testing.T){
 cases:=[]struct{data []byte;want string}{
  {[]byte("%PDF-1.7\n"),"application/pdf"},
  {[]byte{0xff,0xd8,0xff,0xe0},"image/jpeg"},
  {[]byte{0x89,'P','N','G',13,10,26,10},"image/png"},
  {[]byte("<svg onload='alert(1)'>"),""},
  {[]byte("<html>unsafe</html>"),""},
 }
 for _,c:=range cases{if got:=recordAttachmentMedia(c.data);got!=c.want{t.Fatalf("got %q want %q",got,c.want)}}
}
func TestRecordAttachmentFilename(t *testing.T){
 if got:=recordAttachmentFilename("../../receipt.pdf");got!="receipt.pdf"{t.Fatal(got)}
 if got:=recordAttachmentFilename("..\\..\\photo.png");got!="photo.png"{t.Fatal(got)}
 if recordAttachmentFilename("..")!=""{t.Fatal("accepted directory")}
}
