package multisource

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestNativeQobuzSignsRequestsAndFallsBackQuality(t *testing.T) {
	var requested []string
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		switch r.URL.Path {
		case "/user/login":
			if r.URL.Query().Get("user_id")!="123"{t.Errorf("missing user ID")}
			if r.Header.Get("X-App-Id")!="app"{t.Errorf("missing app ID header")}
			_,_=w.Write([]byte(`{"user_auth_token":"fresh-token"}`))
		case "/track/getFileUrl":
			formatID:=r.URL.Query().Get("format_id");requested=append(requested,formatID)
			ts:=r.URL.Query().Get("request_ts")
			raw:="trackgetFileUrlformat_id"+formatID+"intentstreamtrack_id42"+ts+"secret"
			sum:=md5.Sum([]byte(raw))
			if got,want:=r.URL.Query().Get("request_sig"),hex.EncodeToString(sum[:]);got!=want{t.Errorf("signature = %s, want %s",got,want)}
			if r.Header.Get("X-User-Auth-Token")!="fresh-token"{t.Errorf("auth token header not refreshed")}
			if formatID=="27"{http.Error(w,"not available",http.StatusBadRequest);return}
			_,_=fmt.Fprintf(w,`{"url":"https://cdn.example/track.flac","format_id":7,"bit_depth":24,"sampling_rate":96}`)
		default:http.NotFound(w,r)
		}
	}))
	defer server.Close()
	resolver:=&NativeQobuzResolver{BaseURL:server.URL,AppID:"app",AppSecret:"secret",UserID:"123",Token:"old-token",Client:server.Client()}
	stream,err:=resolver.Resolve(context.Background(),"qb:42","max")
	if err!=nil{t.Fatal(err)}
	if stream==nil||stream.Provider!="Qobuz"||stream.Codec!="flac"||stream.SampleRate!=96000||stream.BitDepth!=24{t.Fatalf("unexpected stream: %#v",stream)}
	if len(requested)!=2||requested[0]!="27"||requested[1]!="7"{t.Fatalf("quality fallback order = %#v",requested)}
}

func TestNativeQobuzRejectsPreviewAndUnsafeURL(t *testing.T) {
	for _,payload:=range []string{
		`{"url":"https://cdn.example/sample.flac","sample":true,"format_id":6}`,
		`{"url":"http://cdn.example/track.flac","format_id":6}`,
	} {
		t.Run(strconv.Itoa(len(payload)),func(t *testing.T){
			server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
				if r.URL.Path=="/user/login"{_,_=w.Write([]byte(`{"user_auth_token":"token"}`));return}
				_,_=w.Write([]byte(payload))
			}))
			defer server.Close()
			resolver:=&NativeQobuzResolver{BaseURL:server.URL,AppID:"app",AppSecret:"secret",UserID:"1",Token:"token",Client:server.Client()}
			if stream,err:=resolver.Resolve(context.Background(),"qb:1","lossless");err==nil&&stream!=nil{t.Fatalf("accepted invalid stream: %#v",stream)}
		})
	}
}

func TestNativeQobuzRequiresCompleteCredentials(t *testing.T) {
	t.Setenv("QOBUZ_APP_SECRET",""); t.Setenv("QOBUZ_USER_AUTH_TOKEN",""); t.Setenv("QOBUZ_USER_ID","")
	if got:=NewNativeQobuzResolverFromEnv(nil);got!=nil{
		t.Fatal("native resolver should not activate without configured account credentials")
	}
}

func TestNativeQobuzPasswordLoginAndPrivateTokenPersistence(t *testing.T){
	path:=filepath.Join(t.TempDir(),"qobuz","token.json")
	var loginCount int
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		switch r.URL.Path{
		case "/user/login":
			loginCount++
			if r.URL.Query().Get("email")!="user@example.com"{t.Errorf("email not passed to Qobuz")}
			if r.URL.Query().Get("password")!="5ebe2294ecd0e0f08eab7690d2a6ee69"{t.Errorf("password was not MD5 encoded")}
			_,_=w.Write([]byte(`{"user_auth_token":"password-token","user":{"id":12345}}`))
		case "/track/getFileUrl":
			if r.Header.Get("X-User-Auth-Token")!="password-token"{t.Errorf("new token not used for stream request")}
			_,_=w.Write([]byte(`{"url":"https://cdn.example/track.flac","format_id":6,"bit_depth":16,"sampling_rate":44.1}`))
		default:http.NotFound(w,r)
		}
	}))
	defer server.Close()
	resolver:=&NativeQobuzResolver{BaseURL:server.URL,AppID:"app",AppSecret:"secret",Email:"user@example.com",Password:"secret",TokenFile:path,Client:server.Client()}
	stream,err:=resolver.Resolve(context.Background(),"qb:42","lossless")
	if err!=nil{t.Fatal(err)}
	if stream==nil||stream.URL!="https://cdn.example/track.flac"{t.Fatalf("unexpected stream: %#v",stream)}
	if loginCount!=1||resolver.Token!="password-token"||resolver.UserID!="12345"{t.Fatalf("password login did not populate account: count=%d resolver=%#v",loginCount,resolver)}
	info,err:=os.Stat(path);if err!=nil{t.Fatal(err)}
	if info.Mode().Perm()&0077!=0{t.Fatalf("Qobuz token file is not private: %o",info.Mode().Perm())}
	loaded:=&NativeQobuzResolver{TokenFile:path};loaded.loadTokenFileLocked()
	if loaded.Token!="password-token"||loaded.UserID!="12345"{t.Fatalf("token file did not restore credentials: %#v",loaded)}
}

func TestNativeQobuzRejectsInsecureTokenFile(t *testing.T){
	path:=filepath.Join(t.TempDir(),"token.json")
	if err:=os.WriteFile(path,[]byte(`{"user_auth_token":"secret","user_id":"1"}`),0644);err!=nil{t.Fatal(err)}
	resolver:=&NativeQobuzResolver{TokenFile:path}
	resolver.loadTokenFileLocked()
	if resolver.Token!=""||resolver.UserID!=""{t.Fatal("loaded credentials from a group/world-readable token file")}
}

func TestNativeQobuzRefreshesRejectedTokenWithPassword(t *testing.T){
	logins:=0
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		switch r.URL.Path{
		case "/user/login":
			logins++
			if r.URL.Query().Get("email")!=""{_,_=w.Write([]byte(`{"user_auth_token":"replacement","user":{"id":99}}`));return}
			http.Error(w,"expired",http.StatusUnauthorized)
		case "/track/getFileUrl":
			if r.Header.Get("X-User-Auth-Token")!="replacement"{t.Errorf("fallback token not used")}
			_,_=w.Write([]byte(`{"url":"https://cdn.example/track.flac","format_id":6}`))
		default:http.NotFound(w,r)
		}
	}))
	defer server.Close()
	resolver:=&NativeQobuzResolver{BaseURL:server.URL,AppID:"app",AppSecret:"secret",UserID:"99",Token:"expired",Email:"user@example.com",PasswordMD5:"5ebe2294ecd0e0f08eab7690d2a6ee69",Client:server.Client(),validatedAt:time.Time{}}
	if _,err:=resolver.Resolve(context.Background(),"qb:42","lossless");err!=nil{t.Fatal(err)}
	if logins!=2||resolver.Token!="replacement"{t.Fatalf("expected token rejection then password fallback; got logins=%d token=%q",logins,resolver.Token)}
}

func TestNativeQobuzAccountPoolFallsBackToNextAccount(t *testing.T){
	poolPath:=filepath.Join(t.TempDir(),"accounts.json")
	pool:=`{"qobuz_accounts":[{"id":"backup","user_id":"2","user_auth_token":"backup-token"}]}`
	if err:=os.WriteFile(poolPath,[]byte(pool),0600);err!=nil{t.Fatal(err)}
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		switch r.URL.Path{
		case "/user/login":
			if r.URL.Query().Get("user_id")=="1"{http.Error(w,"expired",http.StatusUnauthorized);return}
			if r.URL.Query().Get("user_id")!="2"{t.Errorf("unexpected account selected: %s",r.URL.Query().Get("user_id"))}
			_,_=w.Write([]byte(`{"user_auth_token":"backup-token"}`))
		case "/track/getFileUrl":
			if r.Header.Get("X-User-Auth-Token")!="backup-token"{t.Errorf("backup token not used")}
			_,_=w.Write([]byte(`{"url":"https://cdn.example/backup.flac","format_id":6}`))
		default:http.NotFound(w,r)
		}
	}))
	defer server.Close()
	primary:=&NativeQobuzResolver{BaseURL:server.URL,AppID:"app",AppSecret:"secret",UserID:"1",Token:"expired",Client:server.Client()}
	primary.Fallback=loadNativeQobuzAccounts(poolPath,primary)
	stream,err:=primary.Resolve(context.Background(),"qb:42","lossless")
	if err!=nil{t.Fatal(err)}
	if stream==nil||stream.URL!="https://cdn.example/backup.flac"{t.Fatalf("expected backup account stream, got %#v",stream)}
	if len(primary.Fallback)!=1{t.Fatalf("expected one loaded fallback account, got %d",len(primary.Fallback))}
}

func TestNativeQobuzAccountPoolRejectsPublicFile(t *testing.T){
	poolPath:=filepath.Join(t.TempDir(),"accounts.json")
	if err:=os.WriteFile(poolPath,[]byte(`{"qobuz_accounts":[{"id":"backup","user_id":"2","user_auth_token":"secret"}]}`),0644);err!=nil{t.Fatal(err)}
	primary:=&NativeQobuzResolver{AppSecret:"secret"}
	if accounts:=loadNativeQobuzAccounts(poolPath,primary);len(accounts)!=0{t.Fatal("loaded account secrets from a public file")}
}
