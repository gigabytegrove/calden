package api

import "testing"

func TestLocalTrackingRejectsMismatchedCanonicalWithoutDeliveryNumber(t *testing.T) {
 raw:=[]byte(`{"carrier":"ups","result":{"current_stage":"delivered","canonical_tracking_number":"1ZOTHER00001"}}`)
 if _,err:=parseLocalScraperJSON(raw,"1ZEXPECTED01");err==nil{t.Fatal("accepted another shipment's canonical identifier")}
}
func TestBillPaymentBelowOneCentRejected(t *testing.T) {
 if _,_,err:=validateBillPaymentInput(0.001,"2026-12-06","");err==nil{t.Fatal("accepted payment that rounds to zero")}
 if _,_,err:=validateBillPaymentInput(0.01,"2026-12-06","");err!=nil{t.Fatal(err)}
}
