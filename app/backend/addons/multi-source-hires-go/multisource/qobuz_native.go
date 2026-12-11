package multisource

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultQobuzAPI = "https://www.qobuz.com/api.json/0.2"

type NativeQobuzResolver struct {
	BaseURL string
	AppID string
	AppSecret string
	UserID string
	Token string
	Email string
	Password string
	PasswordMD5 string
	TokenFile string
	Fallback []*NativeQobuzResolver
	Client *http.Client
	mu sync.Mutex
	validatedAt time.Time
}

func NewNativeQobuzResolverFromEnv(client *http.Client) *NativeQobuzResolver {
	secret:=strings.TrimSpace(os.Getenv("QOBUZ_APP_SECRET"))
	token:=strings.TrimSpace(os.Getenv("QOBUZ_USER_AUTH_TOKEN"))
	userID:=strings.TrimSpace(os.Getenv("QOBUZ_USER_ID"))
	email:=strings.TrimSpace(os.Getenv("QOBUZ_EMAIL"))
	password:=os.Getenv("QOBUZ_PASSWORD")
	passwordMD5:=strings.TrimSpace(os.Getenv("QOBUZ_PASSWORD_MD5"))
	tokenFile:=strings.TrimSpace(os.Getenv("QOBUZ_TOKEN_FILE"))
	accountsFile:=strings.TrimSpace(os.Getenv("QOBUZ_ACCOUNTS_FILE"))
	if secret==""||((token==""||userID=="")&&!(email!=""&&(password!=""||passwordMD5!=""))&&tokenFile==""&&accountsFile=="") { return nil }
	if client==nil { client=&http.Client{Timeout:20*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}} }
	base:=strings.TrimRight(strings.TrimSpace(os.Getenv("QOBUZ_BASE_URL")),"/")
	if base=="" { base=defaultQobuzAPI }
	appID:=strings.TrimSpace(os.Getenv("QOBUZ_APP_ID"));if appID==""{appID="312369995"}
	resolver:=&NativeQobuzResolver{BaseURL:base,AppID:appID,AppSecret:secret,UserID:userID,Token:token,Email:email,Password:password,PasswordMD5:passwordMD5,TokenFile:tokenFile,Client:client}
	resolver.loadTokenFile()
	resolver.Fallback=loadNativeQobuzAccounts(strings.TrimSpace(os.Getenv("QOBUZ_ACCOUNTS_FILE")),resolver)
	return resolver
}

func (r *NativeQobuzResolver) request(ctx context.Context,path string,params url.Values,auth bool)(map[string]any,int,error) {
	base,err:=url.Parse(r.BaseURL);if err!=nil||base.Scheme!="https"||base.Host==""||base.User!=nil{return nil,0,fmt.Errorf("invalid Qobuz API URL")}
	base.Path=strings.TrimRight(base.Path,"/")+"/"+strings.TrimLeft(path,"/")
	q:=base.Query();for k,vs:=range params{for _,v:=range vs{q.Add(k,v)}};q.Set("app_id",r.AppID);base.RawQuery=q.Encode()
	req,err:=http.NewRequestWithContext(ctx,http.MethodGet,base.String(),nil);if err!=nil{return nil,0,err}
	req.Header.Set("Accept","application/json");req.Header.Set("User-Agent","daze-go/1.0");req.Header.Set("X-App-Id",r.AppID)
	if auth { req.Header.Set("X-User-Auth-Token",r.Token) }
	resp,err:=r.Client.Do(req);if err!=nil{return nil,0,fmt.Errorf("Qobuz request failed: %w",err)};defer resp.Body.Close()
	var body map[string]any
	if err:=json.NewDecoder(io.LimitReader(resp.Body,2<<20)).Decode(&body);err!=nil{return nil,resp.StatusCode,fmt.Errorf("invalid Qobuz JSON response")}
	return body,resp.StatusCode,nil
}

func (r *NativeQobuzResolver) ensureToken(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if time.Since(r.validatedAt)<5*time.Minute{return nil}
	r.loadTokenFileLocked()
	if r.Token!=""&&r.UserID!=""{
		params:=url.Values{"user_id":{r.UserID},"user_auth_token":{r.Token}}
		body,status,err:=r.request(ctx,"user/login",params,false)
		if err==nil&&status==http.StatusOK{
			r.applyLoginLocked(body)
			return r.saveTokenFileLocked()
		}
	}
	if r.Email==""||(r.Password==""&&r.PasswordMD5==""){
		return fmt.Errorf("Qobuz account token was rejected and password login is not configured")
	}
	password:=strings.ToLower(strings.TrimSpace(r.PasswordMD5))
	if password==""{sum:=md5.Sum([]byte(r.Password));password=hex.EncodeToString(sum[:])}
	params:=url.Values{"email":{r.Email},"password":{password}}
	body,status,err:=r.request(ctx,"user/login",params,false)
	if err!=nil{return err}
	if status!=http.StatusOK{return fmt.Errorf("Qobuz password login rejected (HTTP %d)",status)}
	r.applyLoginLocked(body)
	if r.Token==""{return fmt.Errorf("Qobuz login returned no account token")}
	return r.saveTokenFileLocked()
}

func (r *NativeQobuzResolver) applyLoginLocked(body map[string]any){
	if token,ok:=body["user_auth_token"].(string);ok&&strings.TrimSpace(token)!=""{r.Token=strings.TrimSpace(token)}
	if user,ok:=body["user"].(map[string]any);ok{
		if id:=strings.TrimSpace(fmt.Sprint(user["id"]));id!=""&&id!="<nil>"{r.UserID=id}
	}
	r.validatedAt=time.Now()
}

func (r *NativeQobuzResolver) loadTokenFile(){
	r.mu.Lock()
	defer r.mu.Unlock()
	r.loadTokenFileLocked()
}

func (r *NativeQobuzResolver) loadTokenFileLocked(){
	if r.TokenFile==""{return}
	info,err:=os.Stat(r.TokenFile)
	if err!=nil||!info.Mode().IsRegular()||info.Mode().Perm()&0077!=0{return}
	data,err:=os.ReadFile(r.TokenFile);if err!=nil||len(data)>1<<20{return}
	var state struct{Token string `json:"user_auth_token"`;UserID string `json:"user_id"`}
	if json.Unmarshal(data,&state)!=nil{return}
	if r.Token==""{r.Token=strings.TrimSpace(state.Token)}
	if r.UserID==""{r.UserID=strings.TrimSpace(state.UserID)}
}

func (r *NativeQobuzResolver) saveTokenFileLocked()error{
	if r.TokenFile==""||r.Token==""{return nil}
	dir:=filepath.Dir(r.TokenFile)
	if err:=os.MkdirAll(dir,0700);err!=nil{return err}
	data,err:=json.Marshal(struct{Token string `json:"user_auth_token"`;UserID string `json:"user_id"`;UpdatedAt int64 `json:"updated_at"`}{r.Token,r.UserID,time.Now().Unix()})
	if err!=nil{return err}
	file,err:=os.CreateTemp(dir,".qobuz-token-*");if err!=nil{return err}
	tmp:=file.Name();defer os.Remove(tmp)
	if err=file.Chmod(0600);err==nil{_,err=file.Write(data)}
	if err==nil{err=file.Sync()}
	closeErr:=file.Close();if err==nil{err=closeErr}
	if err!=nil{return err}
	return os.Rename(tmp,r.TokenFile)
}

func nativeQobuzPlan(quality string) []int {
	q:=strings.ToLower(strings.TrimSpace(quality))
	switch q {
	case "lossless","flac","cd","cd-quality": return []int{6,5}
	case "high","320","mp3","mp3-320","aac": return []int{5}
	case "low","128","96","saver","data-saver": return []int{5}
	default: return []int{27,7,6,5}
	}
}

func (r *NativeQobuzResolver) Resolve(ctx context.Context,id,quality string)(*ResolvedStream,error){
	if r==nil{return nil,fmt.Errorf("native Qobuz resolver is not configured")}
	accounts:=append([]*NativeQobuzResolver{r},r.Fallback...)
	var lastErr error
	for _,account:=range accounts{
		stream,err:=account.resolveSingle(ctx,id,quality)
		if err==nil&&stream!=nil{return stream,nil}
		if err!=nil{lastErr=err}
	}
	if lastErr!=nil{return nil,lastErr}
	return nil,nil
}

func (r *NativeQobuzResolver) resolveSingle(ctx context.Context,id,quality string)(*ResolvedStream,error){
	trackID:=strings.TrimPrefix(strings.TrimSpace(id),"qb:")
	if !qobuzTrackID.MatchString(trackID){return nil,fmt.Errorf("invalid Qobuz track ID")}
	if r==nil||r.Client==nil||r.AppSecret==""||((r.Token==""||r.UserID=="")&&(r.Email==""||(r.Password==""&&r.PasswordMD5==""))){return nil,fmt.Errorf("native Qobuz credentials are incomplete")}
	if err:=r.ensureToken(ctx);err!=nil{return nil,err}
	var lastErr error
	for _,formatID:=range nativeQobuzPlan(quality){
		ts:=strconv.FormatInt(time.Now().Unix(),10)
		raw:="trackgetFileUrlformat_id"+strconv.Itoa(formatID)+"intentstreamtrack_id"+trackID+ts+r.AppSecret
		sum:=md5.Sum([]byte(raw))
		params:=url.Values{"track_id":{trackID},"format_id":{strconv.Itoa(formatID)},"intent":{"stream"},"request_ts":{ts},"request_sig":{hex.EncodeToString(sum[:])}}
		body,status,err:=r.request(ctx,"track/getFileUrl",params,true)
		if err!=nil{lastErr=err;continue}
		if status==http.StatusBadRequest||status==http.StatusNotFound{lastErr=fmt.Errorf("Qobuz rendition unavailable");continue}
		if status==http.StatusUnauthorized||status==http.StatusForbidden{return nil,fmt.Errorf("Qobuz account token was rejected")}
		if status==http.StatusTooManyRequests{return nil,fmt.Errorf("Qobuz rate limit reached")}
		if status<200||status>=300{lastErr=fmt.Errorf("Qobuz returned HTTP %d",status);continue}
		message:=strings.ToLower(fmt.Sprint(body["message"])+" "+fmt.Sprint(body["error"]))
		if strings.Contains(message,"signature")||strings.Contains(message,"app secret"){return nil,fmt.Errorf("Qobuz rejected the app secret")}
		if containsQobuzRestriction(body["restrictions"])||containsAny(message,"unauthenticated","invalidtoken","tokenexpired","subscription","entitle","sample","preview"){
			return nil,fmt.Errorf("Qobuz account is not entitled to this full stream")
		}
		streamURL:=strings.TrimSpace(fmt.Sprint(body["url"]))
		if streamURL==""||streamURL=="<nil>"{lastErr=fmt.Errorf("Qobuz returned no stream URL");continue}
		parsed,parseErr:=url.Parse(streamURL)
		if parseErr!=nil||parsed.Scheme!="https"||parsed.Host==""||parsed.User!=nil{return nil,fmt.Errorf("Qobuz returned an unsafe stream URL")}
		if body["sample"]==true||strings.Contains(streamURL,"range=20-30")||strings.Contains(streamURL,"range%3D20-30"){return nil,fmt.Errorf("Qobuz returned a preview sample, not the full track")}
		actual:=formatID;if n,ok:=numberAsInt(body["format_id"]);ok&&n>0{actual=n}
		bitDepth,_:=numberAsInt(body["bit_depth"])
		sampleKHz,_:=numberAsFloat(body["sampling_rate"])
		sampleRate:=uint32(0);if sampleKHz>0{sampleRate=uint32(sampleKHz*1000);if sampleKHz>1000{sampleRate=uint32(sampleKHz)}}
		if bitDepth==0{if actual==5||actual==6{bitDepth=16}else if actual==7||actual==27{bitDepth=24}}
		codec:="flac";container:="flac";format:="flac";bitrate:=int64(0)
		if actual==5{codec="mp3";container="mp3";format="mp3";bitrate=320000;if sampleRate==0{sampleRate=44100}}
		description:=AudioDescription{Codec:codec,SampleRate:sampleRate,BitDepth:uint8(bitDepth),Bitrate:bitrate}
		return &ResolvedStream{URL:streamURL,Codec:codec,Container:container,Manifest:"none",Encrypted:false,SampleRate:sampleRate,BitDepth:uint8(bitDepth),Bitrate:bitrate,Format:format,Quality:QualityLabel(description),Provider:"Qobuz"},nil
	}
	if lastErr!=nil{return nil,lastErr};return nil,nil
}

func containsAny(value string,needles ...string)bool{for _,needle:=range needles{if strings.Contains(value,needle){return true}};return false}
func containsQobuzRestriction(value any)bool{
	switch v:=value.(type){case []any: for _,item:=range v{if containsQobuzRestriction(item){return true}}
	case map[string]any: for k,x:=range v{if containsAny(strings.ToLower(k+" "+fmt.Sprint(x)),"unauthenticated","invalidtoken","tokenexpired","subscription","entitle","sample","preview"){return true}}
	case string:return containsAny(strings.ToLower(v),"unauthenticated","invalidtoken","tokenexpired","subscription","entitle","sample","preview")
	}
	return false
}
func numberAsInt(v any)(int,bool){switch n:=v.(type){case float64:return int(n),n>0;case json.Number:i,e:=n.Int64();return int(i),e==nil&&i>0;case int:return n,n>0};return 0,false}
func numberAsFloat(v any)(float64,bool){switch n:=v.(type){case float64:return n,n>0;case json.Number:f,e:=n.Float64();return f,e==nil&&f>0};return 0,false}

func loadNativeQobuzAccounts(path string,primary *NativeQobuzResolver)[]*NativeQobuzResolver{
	if path==""||primary==nil{return nil}
	info,err:=os.Stat(path)
	if err!=nil||!info.Mode().IsRegular()||info.Mode().Perm()&0077!=0{return nil}
	data,err:=os.ReadFile(path);if err!=nil||len(data)>1<<20{return nil}
	var document struct{Accounts []struct{
		ID string `json:"id"`
		Label string `json:"label"`
		AppID string `json:"app_id"`
		AppSecret string `json:"app_secret"`
		UserID string `json:"user_id"`
		Token string `json:"user_auth_token"`
		Email string `json:"email"`
		Password string `json:"password"`
		PasswordMD5 string `json:"password_md5"`
		TokenFile string `json:"token_file"`
		Enabled *bool `json:"enabled"`
	} `json:"qobuz_accounts"`}
	if json.Unmarshal(data,&document)!=nil{return nil}
	accounts:=make([]*NativeQobuzResolver,0,len(document.Accounts))
	for _,entry:=range document.Accounts{
		if entry.Enabled!=nil&&!*entry.Enabled{continue}
		if entry.ID==""{continue}
		appSecret:=strings.TrimSpace(entry.AppSecret);if appSecret==""{appSecret=primary.AppSecret}
		appID:=strings.TrimSpace(entry.AppID);if appID==""{appID=primary.AppID}
		tokenFile:=strings.TrimSpace(entry.TokenFile)
		if tokenFile==""{tokenFile=filepath.Join(filepath.Dir(path),"qobuz-"+entry.ID+".json")}
		account:=&NativeQobuzResolver{BaseURL:primary.BaseURL,AppID:appID,AppSecret:appSecret,UserID:strings.TrimSpace(entry.UserID),Token:strings.TrimSpace(entry.Token),Email:strings.TrimSpace(entry.Email),Password:entry.Password,PasswordMD5:strings.TrimSpace(entry.PasswordMD5),TokenFile:tokenFile,Client:primary.Client}
		account.loadTokenFile()
		if account.AppSecret!=""&&((account.Token!=""&&account.UserID!="")||(account.Email!=""&&(account.Password!=""||account.PasswordMD5!=""))){accounts=append(accounts,account)}
	}
	return accounts
}
