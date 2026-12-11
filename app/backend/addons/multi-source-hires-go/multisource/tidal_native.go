package multisource

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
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

const tidalAPIBase="https://api.tidal.com/v1"
const tidalAuthBase="https://auth.tidal.com/v1/oauth2"

type NativeTidalResolver struct {
	APIBase string
	AuthBase string
	Client *http.Client
	AccessToken string
	RefreshToken string
	ClientID string
	ClientSecret string
	CountryCode string
	ExpiresAt time.Time
	mu sync.Mutex
}

func NewNativeTidalResolverFromEnv(client *http.Client)*NativeTidalResolver{
	access:=strings.TrimSpace(os.Getenv("TIDAL_ACCESS_TOKEN"))
	refresh:=strings.TrimSpace(os.Getenv("TIDAL_REFRESH_TOKEN"))
	if access==""&&refresh==""{return nil}
	if client==nil{client=&http.Client{Timeout:20*time.Second}}
	clientID:=strings.TrimSpace(os.Getenv("TIDAL_CLIENT_ID"));if clientID==""{clientID="4N3n6Q1x95LL5K7p"}
	secret:=strings.TrimSpace(os.Getenv("TIDAL_CLIENT_SECRET"));if secret==""{secret=strings.TrimSpace(os.Getenv("TIDAL_ATMOS_CLIENT_SECRET"))}
	country:=strings.ToUpper(strings.TrimSpace(os.Getenv("TIDAL_COUNTRY_CODE")));if country==""{country="US"}
	var expires time.Time
	if raw:=strings.TrimSpace(os.Getenv("TIDAL_TOKEN_EXPIRES_AT"));raw!=""{if n,e:=strconv.ParseInt(raw,10,64);e==nil{expires=time.Unix(n,0)}}
	return &NativeTidalResolver{APIBase:tidalAPIBase,AuthBase:tidalAuthBase,Client:client,AccessToken:access,RefreshToken:refresh,ClientID:clientID,ClientSecret:secret,CountryCode:country,ExpiresAt:expires}
}

func (r *NativeTidalResolver) refresh(ctx context.Context)error{
	if r.RefreshToken==""||r.ClientSecret==""{return fmt.Errorf("Tidal access token expired and refresh credentials are not configured")}
	form:=url.Values{"grant_type":{"refresh_token"},"refresh_token":{r.RefreshToken},"client_id":{r.ClientID},"client_secret":{r.ClientSecret}}
	req,err:=http.NewRequestWithContext(ctx,http.MethodPost,strings.TrimRight(r.AuthBase,"/")+"/token",strings.NewReader(form.Encode()));if err!=nil{return err}
	req.Header.Set("Content-Type","application/x-www-form-urlencoded");req.Header.Set("Accept","application/json")
	resp,err:=r.Client.Do(req);if err!=nil{return fmt.Errorf("Tidal token refresh failed: %w",err)};defer resp.Body.Close()
	var payload struct{AccessToken string `json:"access_token"`;RefreshToken string `json:"refresh_token"`;ExpiresIn int64 `json:"expires_in"`}
	if err:=json.NewDecoder(io.LimitReader(resp.Body,1<<20)).Decode(&payload);err!=nil{return fmt.Errorf("invalid Tidal token response")}
	if resp.StatusCode!=http.StatusOK||payload.AccessToken==""{return fmt.Errorf("Tidal token refresh rejected (HTTP %d)",resp.StatusCode)}
	r.AccessToken=payload.AccessToken;if payload.RefreshToken!=""{r.RefreshToken=payload.RefreshToken};if payload.ExpiresIn<=0{payload.ExpiresIn=86400};r.ExpiresAt=time.Now().Add(time.Duration(payload.ExpiresIn)*time.Second)
	return nil
}

func (r *NativeTidalResolver) ensureToken(ctx context.Context)error{
	r.mu.Lock();defer r.mu.Unlock()
	if r.AccessToken!=""&&(r.ExpiresAt.IsZero()||time.Until(r.ExpiresAt)>120*time.Second){return nil}
	return r.refresh(ctx)
}

func (r *NativeTidalResolver) request(ctx context.Context,path string,params url.Values)(map[string]any,int,error){
	base,err:=url.Parse(strings.TrimRight(r.APIBase,"/")+"/"+strings.TrimLeft(path,"/"));if err!=nil||base.Scheme!="https"||base.Host==""{return nil,0,fmt.Errorf("invalid Tidal API URL")}
	q:=base.Query();q.Set("countryCode",r.CountryCode);for k,vs:=range params{for _,v:=range vs{q.Add(k,v)}};base.RawQuery=q.Encode()
	req,err:=http.NewRequestWithContext(ctx,http.MethodGet,base.String(),nil);if err!=nil{return nil,0,err}
	req.Header.Set("Accept","application/json");req.Header.Set("Authorization","Bearer "+r.AccessToken)
	resp,err:=r.Client.Do(req);if err!=nil{return nil,0,fmt.Errorf("Tidal request failed: %w",err)};defer resp.Body.Close()
	var body map[string]any
	if err:=json.NewDecoder(io.LimitReader(resp.Body,2<<20)).Decode(&body);err!=nil{return nil,resp.StatusCode,fmt.Errorf("invalid Tidal response")}
	return body,resp.StatusCode,nil
}

func (r *NativeTidalResolver) Resolve(ctx context.Context,id,quality string)(*ResolvedStream,error){
	trackID:=strings.TrimPrefix(strings.TrimSpace(id),"td:")
	if !qobuzTrackID.MatchString(trackID){return nil,fmt.Errorf("invalid Tidal track ID")}
	if r==nil||r.Client==nil{return nil,fmt.Errorf("Tidal resolver is not configured")}
	if err:=r.ensureToken(ctx);err!=nil{return nil,err}
	qualities:=[]string{"HI_RES_LOSSLESS","LOSSLESS","HIGH"}
	switch strings.ToLower(strings.TrimSpace(quality)){case "lossless":qualities=[]string{"LOSSLESS","HIGH"};case "high":qualities=[]string{"HIGH","LOW"};case "low":qualities=[]string{"LOW"}}
	endpoints:=[]string{"tracks/"+trackID+"/playbackinfopostpaywall","tracks/"+trackID+"/playbackinfo"}
	var lastErr error
	for _,endpoint:=range endpoints{
		for _,tier:=range qualities{
			params:=url.Values{"playbackmode":{"STREAM"},"assetpresentation":{"FULL"},"audioquality":{tier}}
			body,status,err:=r.request(ctx,endpoint,params)
			if err!=nil{lastErr=err;continue}
			if status==http.StatusUnauthorized&&r.RefreshToken!=""{
				if err:=r.refresh(ctx);err==nil{body,status,err=r.request(ctx,endpoint,params);if err!=nil{lastErr=err;continue}}
			}
			if status==http.StatusNotFound||status==http.StatusBadRequest||status==http.StatusForbidden{lastErr=fmt.Errorf("Tidal rendition %s unavailable",tier);continue}
			if status==http.StatusTooManyRequests{return nil,fmt.Errorf("Tidal rate limit reached")}
			if status<200||status>=300{lastErr=fmt.Errorf("Tidal returned HTTP %d",status);continue}
			stream,err:=parseNativeTidalManifest(body,tier)
			if err==nil&&stream!=nil{return stream,nil}
			lastErr=err
		}
	}
	if lastErr!=nil{return nil,lastErr};return nil,nil
}

func parseNativeTidalManifest(body map[string]any,requested string)(*ResolvedStream,error){
	encoded:=strings.TrimSpace(fmt.Sprint(body["manifest"]));if encoded==""||encoded=="<nil>"{return nil,fmt.Errorf("Tidal playback response has no manifest")}
	raw,err:=base64.StdEncoding.DecodeString(encoded);if err!=nil{raw,err=base64.RawStdEncoding.DecodeString(encoded)};if err!=nil{return nil,fmt.Errorf("invalid Tidal manifest encoding")}
	mime:=strings.ToLower(fmt.Sprint(body["manifestMimeType"]))
	bitDepth,_:=numberAsInt(body["bitDepth"]);sampleRate,_:=numberAsInt(body["sampleRate"])
	audioQuality:=strings.ToUpper(fmt.Sprint(body["audioQuality"]));if audioQuality==""||audioQuality=="<NIL>"{audioQuality=requested}
	if strings.Contains(mime,"vnd.tidal.bts"){
		var bts struct{URLs []string `json:"urls"`;EncryptionType string `json:"encryptionType"`;Codecs string `json:"codecs"`;Bitrate int64 `json:"bitrate"`}
		if err:=json.Unmarshal(raw,&bts);err!=nil{return nil,fmt.Errorf("invalid Tidal BTS manifest")}
		if bts.EncryptionType!=""&&!strings.EqualFold(bts.EncryptionType,"NONE"){return nil,fmt.Errorf("Tidal returned an encrypted stream")}
		if len(bts.URLs)==0{return nil,fmt.Errorf("Tidal BTS manifest contains no URL")}
		u,e:=url.Parse(bts.URLs[0]);if e!=nil||u.Scheme!="https"||u.Host==""||u.User!=nil{return nil,fmt.Errorf("Tidal returned an unsafe stream URL")}
		codec:=strings.ToLower(bts.Codecs);if strings.Contains(codec,"flac"){codec="flac"}else if strings.Contains(codec,"eac3")||strings.Contains(codec,"ec-3"){codec="eac3"}else if strings.Contains(codec,"ac-4")||strings.Contains(codec,"ac4"){codec="ac4"}else{codec="aac"}
		container:="flac";format:="flac";quality:="Lossless";if codec!="flac"{container="m4a";format=codec;quality="Dolby Atmos"};if codec=="aac"{quality="AAC 320 kbps"}
		if sampleRate==0{if codec=="eac3"||codec=="ac4"{sampleRate=48000}else{sampleRate=44100}}
		if bitDepth==0{if audioQuality=="HI_RES_LOSSLESS"{bitDepth=24}else{bitDepth=16}}
		return &ResolvedStream{URL:u.String(),Codec:codec,Container:container,Manifest:"none",Encrypted:false,SampleRate:uint32(sampleRate),BitDepth:uint8(bitDepth),Bitrate:bts.Bitrate,Format:format,Quality:quality,Provider:"Tidal"},nil
	}
	if strings.Contains(mime,"dash+xml")||strings.HasPrefix(strings.TrimSpace(string(raw)),"<"){
		decoder:=xml.NewDecoder(strings.NewReader(string(raw)))
		for{tok,e:=decoder.Token();if e!=nil{break};if start,ok:=tok.(xml.StartElement);ok&&start.Name.Local=="BaseURL"{var value string;if decoder.DecodeElement(&value,&start)==nil{u,e:=url.Parse(strings.TrimSpace(value));if e==nil&&u.Scheme=="https"&&u.Host!=""&&u.User==nil{return &ResolvedStream{URL:u.String(),Codec:"flac",Container:"flac",Manifest:"none",Encrypted:false,SampleRate:uint32(sampleRate),BitDepth:uint8(bitDepth),Format:"flac",Quality:QualityLabel(AudioDescription{Codec:"flac",SampleRate:uint32(sampleRate),BitDepth:uint8(bitDepth)}),Provider:"Tidal"},nil}}}}
		return nil,fmt.Errorf("Tidal DASH manifest is segmented; DASH manifest delivery is not ported yet")
	}
	return nil,fmt.Errorf("unsupported Tidal manifest type")
}
