package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/syrrnight/daze/hires-addon/config"
)

func TestTidalDeviceAuthorizationAndPolling(t *testing.T) {
	var pollCount int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost { t.Fatalf("method = %s", r.Method) }
		if err := r.ParseForm(); err != nil { t.Fatal(err) }
		switch r.URL.Path {
		case "/device_authorization":
			if r.Form.Get("client_id") != "client" { t.Fatalf("client_id = %q", r.Form.Get("client_id")) }
			_ = json.NewEncoder(w).Encode(map[string]any{
				"deviceCode":"device-secret", "userCode":"ABCD-EFGH",
				"verificationUri":"link.tidal.com", "verificationUriComplete":"https://link.tidal.com/ABCD-EFGH",
				"expiresIn":600, "interval":1,
			})
		case "/token":
			pollCount++
			if r.Form.Get("device_code") != "device-secret" { t.Fatalf("device_code missing") }
			if pollCount == 1 {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"authorization_pending"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token":"access","refresh_token":"refresh","expires_in":3600})
		default: http.NotFound(w,r)
		}
	}))
	defer server.Close()
	settings:=config.Defaults()
	settings.TidalAuthBaseURL=server.URL
	settings.TidalClientID="client"
	settings.TidalClientSecret="secret"
	tidal:=NewTidal(settings,server.Client())
	pending,err:=tidal.StartDeviceLogin(context.Background())
	if err!=nil {t.Fatal(err)}
	if pending.UserCode!="ABCD-EFGH"||pending.Interval!=2||pending.VerificationURI!="https://link.tidal.com" {t.Fatalf("unexpected pending response: %#v",pending)}
	if token,err:=tidal.PollDeviceLogin(context.Background(),pending.DeviceCode);err!=nil||token!=nil {t.Fatalf("pending poll: token=%#v err=%v",token,err)}
	token,err:=tidal.PollDeviceLogin(context.Background(),pending.DeviceCode)
	if err!=nil {t.Fatal(err)}
	if token==nil||token.AccessToken!="access"||token.RefreshToken!="refresh" {t.Fatalf("unexpected token: %#v",token)}
}

func TestTidalDeviceAuthorizationRejectsUnsafeVerificationURL(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		_ = json.NewEncoder(w).Encode(map[string]any{"deviceCode":"code","userCode":"1234","verificationUri":"http://evil.example","verificationUriComplete":"javascript:alert(1)"})
	}))
	defer server.Close()
	settings:=config.Defaults();settings.TidalAuthBaseURL=server.URL
	pending,err:=NewTidal(settings,server.Client()).StartDeviceLogin(context.Background())
	if err!=nil {t.Fatal(err)}
	if pending.VerificationURI!="https://link.tidal.com"||pending.VerificationURIComplete!="" {t.Fatalf("unsafe URL accepted: %#v",pending)}
}

func TestTidalDevicePollRejectsExpiredCode(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error":"expired_token"})
	}))
	defer server.Close()
	settings:=config.Defaults();settings.TidalAuthBaseURL=server.URL
	_,err:=NewTidal(settings,server.Client()).PollDeviceLogin(context.Background(),"code")
	if err==nil {t.Fatal("expected expired device code error")}
}

func TestTidalDeviceTokenPersistsWithPrivatePermissions(t *testing.T) {
	dir:=t.TempDir()
	settings:=config.Defaults();settings.DataDir=dir
	tidal:=NewTidal(settings,nil)
	if err:=tidal.SaveDeviceToken(TidalDeviceToken{AccessToken:"access-secret",RefreshToken:"refresh-secret",ExpiresIn:3600,User:struct { UserID string `json:"userId"`; CountryCode string `json:"countryCode"` }{UserID:"user-1",CountryCode:"CH"}});err!=nil{t.Fatal(err)}
	path:=filepath.Join(dir,"tidal-token.json")
	info,err:=os.Stat(path);if err!=nil{t.Fatal(err)}
	if info.Mode().Perm()!=0600{t.Fatalf("token file mode = %o",info.Mode().Perm())}
	reloaded:=NewTidal(settings,nil)
	if reloaded.settings.TidalAccessToken!="access-secret"||reloaded.settings.TidalRefreshToken!="refresh-secret"||reloaded.settings.TidalTokenExpiresAt==0||reloaded.userID!="user-1"||reloaded.settings.TidalCountryCode!="CH"{t.Fatalf("saved token not loaded: %#v",reloaded.settings)}
	if err:=tidal.SaveDeviceToken(TidalDeviceToken{AccessToken:"",RefreshToken:"refresh",ExpiresIn:3600});err==nil{t.Fatal("expected incomplete token rejection")}
}
