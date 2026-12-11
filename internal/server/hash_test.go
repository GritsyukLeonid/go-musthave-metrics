package server
import ("net/http";"net/http/httptest";"strings";"testing";"github.com/GritsyukLeonid/go-musthave-metrics/internal/hashutil")
func TestHashSHA256(t *testing.T) {
 key:="secret"; body:="{\"test\":true}"
 handler:=HashSHA256(key)(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte("response"))}))
 for _,tc:=range []struct{name,signature string; want int}{{"valid",hashutil.Hash([]byte(body),key),200},{"invalid","wrong",400},{"missing","",400}} {
  t.Run(tc.name,func(t *testing.T){req:=httptest.NewRequest(http.MethodPost,"/",strings.NewReader(body));if tc.signature!=""{req.Header.Set("HashSHA256",tc.signature)};rec:=httptest.NewRecorder();handler.ServeHTTP(rec,req);if rec.Code!=tc.want{t.Fatalf("status=%d want %d",rec.Code,tc.want)};if got:=rec.Header().Get("HashSHA256");got!=hashutil.Hash(rec.Body.Bytes(),key){t.Fatalf("response hash=%q does not match body",got)}})
 }
}
func TestHashSHA256Disabled(t *testing.T){called:=false;h:=HashSHA256("")(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){called=true;w.WriteHeader(204)}));rec:=httptest.NewRecorder();h.ServeHTTP(rec,httptest.NewRequest(http.MethodGet,"/",nil));if !called||rec.Header().Get("HashSHA256")!=""{t.Fatal("hash middleware should be disabled without key")}}
