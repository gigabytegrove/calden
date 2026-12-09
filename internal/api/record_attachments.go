package api

import (
 "context"
 "errors"
 "io"
 "mime"
 "net/http"
 "path/filepath"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"

 "github.com/google/uuid"
 "github.com/jackc/pgx/v5"
)

const maxRecordAttachment = 10 << 20
const maxRecordAttachments = 10

type recordAttachment struct {
 ID uuid.UUID `json:"id"`
 Filename string `json:"filename"`
 MediaType string `json:"media_type"`
 Size int64 `json:"size"`
 UploadedAt time.Time `json:"uploaded_at"`
}

func recordAttachmentMedia(data []byte) string {
 switch http.DetectContentType(data) {
 case "image/jpeg": return "image/jpeg"
 case "image/png": return "image/png"
 case "image/webp": return "image/webp"
 case "application/pdf": return "application/pdf"
 default: return ""
 }
}

func recordAttachmentFilename(name string) string {
 name=strings.TrimSpace(filepath.Base(strings.ReplaceAll(name,"\\","/")))
 name=strings.Map(func(r rune) rune {if unicode.IsControl(r)||r==unicode.ReplacementChar{return -1};return r},name)
 if name==""||name=="."||name==".."||!utf8.ValidString(name)||utf8.RuneCountInString(name)>180{return ""}
 return name
}

func readRecordAttachment(w http.ResponseWriter,r *http.Request)(string,string,[]byte,bool) {
 r.Body=http.MaxBytesReader(w,r.Body,maxRecordAttachment+(64<<10))
 if err:=r.ParseMultipartForm(maxRecordAttachment);err!=nil{
  if r.MultipartForm!=nil{_ = r.MultipartForm.RemoveAll()}
  writeError(w,400,"Choose a file up to 10 MB");return "","",nil,false
 }
 defer r.MultipartForm.RemoveAll()
 if len(r.MultipartForm.File)!=1||len(r.MultipartForm.File["file"])!=1{
  writeError(w,400,"Upload exactly one file");return "","",nil,false
 }
 f,h,err:=r.FormFile("file")
 if err!=nil{writeError(w,400,"Choose a file");return "","",nil,false}
 defer f.Close()
 name:=recordAttachmentFilename(h.Filename)
 data,err:=io.ReadAll(io.LimitReader(f,maxRecordAttachment+1))
 media:=recordAttachmentMedia(data)
 if err!=nil||name==""||len(data)==0||len(data)>maxRecordAttachment||media==""{
  writeError(w,400,"Choose a JPEG, PNG, WebP or PDF file up to 10 MB");return "","",nil,false
 }
 return name,media,data,true
}

// Every SQL statement is selected from fixed server-side statements.
// No SQL identifier or member identity is accepted from the browser.
type recordAttachmentScope struct {
 lockSQL, listSQL, countSQL, insertSQL, downloadSQL, deleteSQL string
 args []any
 auditKind string
 parent uuid.UUID
 canWrite bool
}

func (s *server) choreEvidence(w http.ResponseWriter,r *http.Request){
 if !s.requireChores(w,r){return}
 id,e1:=uuid.Parse(r.PathValue("id"))
 person,e2:=uuid.Parse(r.PathValue("person"))
 day,e3:=choreDate(r.PathValue("date"))
 if e1!=nil||e2!=nil||e3!=nil{writeError(w,400,"Invalid chore occurrence");return}
 a:=currentActor(r)
 if person!=a.ID&&!canManageChores(a.Role){writeError(w,404,"Evidence not found");return}
 if a.IsChild&&!childModuleAllowed(a.ChildModules,"chores"){writeError(w,403,"Chores are not enabled for your account");return}
 var start time.Time;var until *time.Time;var rule,kind string
 var assigned bool
 err:=s.db.QueryRow(r.Context(),`SELECT c.due_date,c.recurrence_until,c.recurrence_rule,c.kind,
 EXISTS(SELECT 1 FROM chore_assignees WHERE chore_id=c.id AND user_id=$2)
 FROM chores c WHERE c.id=$1`,id,person).Scan(&start,&until,&rule,&kind,&assigned)
 if errors.Is(err,pgx.ErrNoRows)||!assigned{writeError(w,404,"Chore not found");return}
 if err!=nil{writeError(w,500,"Could not read chore");return}
 if kind!="chore"{writeError(w,404,"Chore not found");return}
 if !s.requireWorkKind(w,r,kind){return}
 if !choreDueOn(start,day,rule)||(until!=nil&&day.After(*until)){writeError(w,400,"Choose a valid chore occurrence");return}
 date:=day.Format("2006-01-02")
 scope:=recordAttachmentScope{
  lockSQL:"SELECT id FROM chores WHERE id=$1 FOR UPDATE",
  listSQL:"SELECT id,filename,media_type,octet_length(content)::bigint,uploaded_at FROM chore_evidence WHERE chore_id=$1 AND user_id=$2 AND occurrence_date=$3::date ORDER BY uploaded_at,id",
  countSQL:"SELECT count(*) FROM chore_evidence WHERE chore_id=$1 AND user_id=$2 AND occurrence_date=$3::date",
  insertSQL:`INSERT INTO chore_evidence(chore_id,user_id,occurrence_date,uploaded_by,filename,media_type,content)
  SELECT $1,$2,$3::date,$4,$5,$6,$7 WHERE EXISTS(SELECT 1 FROM chore_assignees WHERE chore_id=$1 AND user_id=$2)
  AND NOT EXISTS(SELECT 1 FROM family_chore_reviews WHERE chore_id=$1 AND user_id=$2 AND occurrence_date=$3::date AND decision='approved') RETURNING id`,
  downloadSQL:"SELECT filename,media_type,content FROM chore_evidence WHERE chore_id=$1 AND user_id=$2 AND occurrence_date=$3::date AND id=$4",
  deleteSQL:`DELETE FROM chore_evidence WHERE chore_id=$1 AND user_id=$2 AND occurrence_date=$3::date AND id=$4
  AND NOT EXISTS(SELECT 1 FROM family_chore_reviews WHERE chore_id=$1 AND user_id=$2 AND occurrence_date=$3::date AND decision='approved')`,
  args:[]any{id,person,date},auditKind:"chore_evidence",parent:id,canWrite:true,
 }
 s.recordAttachmentRequest(w,r,scope)
}

func (s *server) careAttachments(w http.ResponseWriter,r *http.Request){
 kind,ok:=s.careKind(w,r);if !ok{return}
 if kind!="maintenance"&&kind!="pets"{writeError(w,404,"Attachments are available for maintenance and pet care");return}
 edit:=r.Method!=http.MethodGet
 subject,ok:=s.careSubjectAccess(w,r,kind,edit);if !ok{return}
 item,err:=uuid.Parse(r.PathValue("item_id"))
 day,dateErr:=choreDate(r.PathValue("date"))
 if err!=nil||dateErr!=nil{writeError(w,400,"Invalid care record");return}
 date:=day.Format("2006-01-02")
 var exists bool
 err=s.db.QueryRow(r.Context(),`SELECT EXISTS(SELECT 1 FROM family_care_occurrences o
 JOIN family_care_items i ON i.id=o.item_id WHERE i.subject_id=$1 AND o.item_id=$2 AND o.occurrence_date=$3::date)`,subject,item,date).Scan(&exists)
 if err!=nil{writeError(w,500,"Could not read care record");return}
 if !exists{writeError(w,404,"Care record not found");return}
 scope:=recordAttachmentScope{
  lockSQL:"SELECT id FROM family_care_items WHERE id=$1 FOR UPDATE",
  listSQL:"SELECT id,filename,media_type,octet_length(content)::bigint,uploaded_at FROM care_attachments WHERE item_id=$1 AND occurrence_date=$2::date ORDER BY uploaded_at,id",
  countSQL:"SELECT count(*) FROM care_attachments WHERE item_id=$1 AND occurrence_date=$2::date",
  insertSQL:"INSERT INTO care_attachments(item_id,occurrence_date,uploaded_by,filename,media_type,content) VALUES($1,$2::date,$3,$4,$5,$6) RETURNING id",
  downloadSQL:"SELECT filename,media_type,content FROM care_attachments WHERE item_id=$1 AND occurrence_date=$2::date AND id=$3",
  deleteSQL:"DELETE FROM care_attachments WHERE item_id=$1 AND occurrence_date=$2::date AND id=$3",
  args:[]any{item,date},auditKind:"care_attachment",parent:item,canWrite:edit,
 }
 s.recordAttachmentRequest(w,r,scope)
}

func (s *server) recordAttachmentRequest(w http.ResponseWriter,r *http.Request,scope recordAttachmentScope){
 ctx:=r.Context()
 rawID:=r.PathValue("attachment_id")
 if r.Method==http.MethodGet&&rawID==""{
  rows,err:=s.db.Query(ctx,scope.listSQL,scope.args...)
  if err!=nil{writeError(w,500,"Could not load attachments");return}
  defer rows.Close()
  items:=[]recordAttachment{}
  for rows.Next(){
   var item recordAttachment
   if err=rows.Scan(&item.ID,&item.Filename,&item.MediaType,&item.Size,&item.UploadedAt);err!=nil{break}
   items=append(items,item)
  }
  if err==nil{err=rows.Err()}
  if err!=nil{writeError(w,500,"Could not load attachments");return}
  writeJSON(w,200,map[string]any{"items":items});return
 }
 if r.Method==http.MethodGet||r.Method==http.MethodDelete{
  id,err:=uuid.Parse(rawID)
  if err!=nil{writeError(w,400,"Invalid attachment");return}
  args:=append(append([]any{},scope.args...),id)
  if r.Method==http.MethodGet{
   var name,media string;var data []byte
   err=s.db.QueryRow(ctx,scope.downloadSQL,args...).Scan(&name,&media,&data)
   if errors.Is(err,pgx.ErrNoRows){writeError(w,404,"Attachment not found");return}
   if err!=nil{writeError(w,500,"Could not download attachment");return}
   w.Header().Set("Content-Type","application/octet-stream")
   w.Header().Set("Content-Disposition",mime.FormatMediaType("attachment",map[string]string{"filename":name}))
   w.Header().Set("Cache-Control","no-store")
   w.Header().Set("X-Content-Type-Options","nosniff")
   _,_ = w.Write(data);return
  }
  if !scope.canWrite{writeError(w,403,"You cannot remove this attachment");return}
  tag,err:=s.db.Exec(ctx,scope.deleteSQL,args...)
  if err!=nil{writeError(w,500,"Could not delete attachment");return}
  if tag.RowsAffected()!=1{writeError(w,409,"Attachment not found or already reviewed");return}
  s.audit(r,"delete",scope.auditKind,&scope.parent,"Removed an attachment",nil)
  w.WriteHeader(204);return
 }
 if r.Method!=http.MethodPost||!scope.canWrite{writeError(w,403,"You cannot add attachments here");return}
 name,media,data,ok:=readRecordAttachment(w,r);if !ok{return}
 id,err:=s.insertRecordAttachment(ctx,scope,currentActor(r).ID,name,media,data)
 if errors.Is(err,errRecordAttachmentLimit){writeError(w,409,"This record already has 10 attachments");return}
 if errors.Is(err,pgx.ErrNoRows){writeError(w,409,"The record is no longer available or has already been reviewed");return}
 if err!=nil{writeError(w,500,"Could not save attachment");return}
 s.audit(r,"create",scope.auditKind,&scope.parent,"Added an attachment",nil)
 writeJSON(w,201,map[string]any{"id":id})
}

var errRecordAttachmentLimit=errors.New("attachment limit")
func (s *server) insertRecordAttachment(ctx context.Context,scope recordAttachmentScope,actorID uuid.UUID,name,media string,data []byte)(uuid.UUID,error){
 tx,err:=s.db.Begin(ctx)
 if err!=nil{return uuid.Nil,err}
 defer tx.Rollback(ctx)
 var parent uuid.UUID
 if err=tx.QueryRow(ctx,scope.lockSQL,scope.parent).Scan(&parent);err!=nil{return uuid.Nil,err}
 var count int
 if err=tx.QueryRow(ctx,scope.countSQL,scope.args...).Scan(&count);err!=nil{return uuid.Nil,err}
 if count>=maxRecordAttachments{return uuid.Nil,errRecordAttachmentLimit}
 args:=append(append([]any{},scope.args...),actorID,name,media,data)
 var id uuid.UUID
 if err=tx.QueryRow(ctx,scope.insertSQL,args...).Scan(&id);err!=nil{return uuid.Nil,err}
 if err=tx.Commit(ctx);err!=nil{return uuid.Nil,err}
 return id,nil
}
