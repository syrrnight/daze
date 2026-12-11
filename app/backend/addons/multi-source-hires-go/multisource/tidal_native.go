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
	return r.ResolveWithMode(ctx,id,quality,"")
}

func (r *NativeTidalResolver) forceRefresh(ctx context.Context)error{
	r.mu.Lock();defer r.mu.Unlock()
	return r.refresh(ctx)
}

func (r *NativeTidalResolver) ResolveWithMode(ctx context.Context,id,quality,atmosMode string)(*ResolvedStream,error){
	trackID:=strings.TrimPrefix(strings.TrimSpace(id),"td:")
	if !qobuzTrackID.MatchString(trackID){return nil,fmt.Errorf("invalid Tidal track ID")}
	if r==nil||r.Client==nil{return nil,fmt.Errorf("Tidal resolver is not configured")}
	if err:=r.ensureToken(ctx);err!=nil{return nil,err}
	q:=strings.ToLower(strings.TrimSpace(quality))
	mode:=strings.ToLower(strings.TrimSpace(atmosMode))
	tryAtmos:=mode=="auto"||mode=="strict"||q=="atmos"||q=="dolby_atmos"||q=="dolby-atmos"||q=="spatial"
	strictAtmos:=mode=="strict"||q=="atmos"||q=="dolby_atmos"||q=="dolby-atmos"||q=="spatial"
	endpoints:=[]string{"tracks/"+trackID+"/playbackinfopostpaywall","tracks/"+trackID+"/playbackinfo"}
	tryTier:=func(endpoint,tier,audioMode string)(*ResolvedStream,error){
		params:=url.Values{"playbackmode":{"STREAM"},"assetpresentation":{"FULL"},"audioquality":{tier}}
		if audioMode!=""{params.Set("audioMode",audioMode)}
		body,status,err:=r.request(ctx,endpoint,params)
		if err!=nil{return nil,err}
		if status==http.StatusUnauthorized&&r.RefreshToken!=""{
			if refreshErr:=r.forceRefresh(ctx);refreshErr==nil{body,status,err=r.request(ctx,endpoint,params);if err!=nil{return nil,err}}
		}
		if status==http.StatusTooManyRequests{return nil,fmt.Errorf("Tidal rate limit reached")}
		if status==http.StatusNotFound||status==http.StatusBadRequest||status==http.StatusForbidden{return nil,fmt.Errorf("Tidal rendition %s unavailable",tier)}
		if status<200||status>=300{return nil,fmt.Errorf("Tidal returned HTTP %d",status)}
		return parseNativeTidalManifest(body,tier)
	}
	var lastErr error
	if tryAtmos{
		for _,endpoint:=range endpoints{
			for _,tier:=range []string{"LOSSLESS","HIGH","LOW","HI_RES_LOSSLESS"}{
				stream,err:=tryTier(endpoint,tier,"DOLBY_ATMOS")
				if err==nil&&stream!=nil{
					if stream.Codec=="eac3"||stream.Codec=="ac4"{return stream,nil}
					lastErr=fmt.Errorf("Tidal did not return a Dolby Atmos rendition")
					continue
				}
				if err!=nil{lastErr=err}
			}
		}
		if strictAtmos{return nil,lastErr}
	}
	qualities:=[]string{"HI_RES_LOSSLESS","LOSSLESS","HIGH"}
	switch q{
	case "lossless":qualities=[]string{"LOSSLESS","HIGH"}
	case "high":qualities=[]string{"HIGH","LOW"}
	case "low":qualities=[]string{"LOW"}
	}
	for _,endpoint:=range endpoints{
		for _,tier:=range qualities{
			stream,err:=tryTier(endpoint,tier,"")
			if err==nil&&stream!=nil{return stream,nil}
			if err!=nil{lastErr=err}
		}
	}
	if lastErr!=nil{return nil,lastErr}
	return nil,nil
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
		if len(raw)>64<<10{return nil,fmt.Errorf("Tidal DASH manifest exceeds 64 KiB limit")}
		directURL,mpdRate,mpdCodec,hasSegments,parseErr:=parseTidalDASHMetadata(string(raw))
		if parseErr!=nil{return nil,fmt.Errorf("invalid Tidal DASH manifest")}
		if sampleRate==0&&mpdRate>0{sampleRate=mpdRate}
		codecRaw:=strings.ToLower(mpdCodec)
		codec:="flac";container:="flac";format:="flac";bitrate:=int64(0);isAtmos:=false
		switch {
		case containsAny(codecRaw,"eac3","ec-3","ec3"):
			codec="eac3";container="m4a";format="eac3";bitrate=768000;isAtmos=true
		case containsAny(codecRaw,"ac-4","ac4"):
			codec="ac4";container="m4a";format="ac4";bitrate=448000;isAtmos=true
		case codecRaw!=""&&!strings.Contains(codecRaw,"flac"):
			codec="aac";container="m4a";format="aac";bitrate=320000
		}
		if isAtmos{
			if sampleRate==0{sampleRate=48000};if bitDepth==0{bitDepth=16}
		}else if codec=="flac"{
			if bitDepth==0{if audioQuality=="HI_RES_LOSSLESS"||sampleRate>48000{bitDepth=24}else{bitDepth=16}}
			if sampleRate==0{if bitDepth>=24{sampleRate=96000}else{sampleRate=44100}}
		}else{
			if sampleRate==0{sampleRate=44100};if bitDepth==0{bitDepth=16}
		}
		qualityLabel:=QualityLabel(AudioDescription{Codec:codec,SampleRate:uint32(sampleRate),BitDepth:uint8(bitDepth)})
		if isAtmos{
			details:="E-AC-3 JOC";if codec=="ac4"{details="AC-4"}
			qualityLabel=fmt.Sprintf("Dolby Atmos (%s · %g kHz)",details,float64(sampleRate)/1000)
		}else if codec=="aac"{qualityLabel="AAC 320 kbps"}else if audioQuality=="HI_RES_LOSSLESS"||sampleRate>48000||bitDepth>=24{qualityLabel=fmt.Sprintf("Hi-Res · %d-bit / %g kHz",bitDepth,float64(sampleRate)/1000)}
		if directURL!=""&&!hasSegments{
			u,e:=url.Parse(directURL);if e!=nil||u.Scheme!="https"||u.Host==""||u.User!=nil{return nil,fmt.Errorf("Tidal returned an unsafe DASH media URL")}
			return &ResolvedStream{URL:u.String(),Codec:codec,Container:container,Manifest:"none",Encrypted:false,SampleRate:uint32(sampleRate),BitDepth:uint8(bitDepth),Bitrate:bitrate,Format:format,Quality:qualityLabel,Provider:"Tidal"},nil
		}
		return &ResolvedStream{Codec:codec,Container:container,Manifest:"dash",ManifestData:string(raw),Encrypted:false,SampleRate:uint32(sampleRate),BitDepth:uint8(bitDepth),Bitrate:bitrate,Format:format,Quality:qualityLabel,Provider:"Tidal"},nil
	}
	return nil,fmt.Errorf("unsupported Tidal manifest type")
}


// parseTidalDASHMetadata extracts representation metadata and detects whether
// the MPD describes segmented playback or a single direct media file.
func parseTidalDASHMetadata(mpd string)(directURL string,sampleRate int,codec string,hasSegments bool,err error){
	decoder:=xml.NewDecoder(strings.NewReader(mpd))
	baseURLs:=make([]string,0,2)
	for{
		token,e:=decoder.Token()
		if e==io.EOF{break}
		if e!=nil{return "",0,"",false,e}
		switch item:=token.(type){
		case xml.StartElement:
			switch item.Name.Local{
			case "Representation":
				for _,attr:=range item.Attr{
					switch attr.Name.Local{
					case "audioSamplingRate":
						if n,parseErr:=strconv.Atoi(attr.Value);parseErr==nil&&n>0{sampleRate=n}
					case "codecs":
						if attr.Value!=""{codec=strings.ToLower(attr.Value)}
					}
				}
			case "SegmentTemplate","SegmentList","SegmentTimeline":
				hasSegments=true
			case "BaseURL":
				var value string
				if e:=decoder.DecodeElement(&value,&item);e==nil{
					value=strings.TrimSpace(value)
					u,parseErr:=url.Parse(value)
					if parseErr==nil&&u.Scheme=="https"&&u.Host!=""&&u.User==nil{baseURLs=append(baseURLs,u.String())}
				}
			}
		}
	}
	if !hasSegments&&len(baseURLs)==1{directURL=baseURLs[0]}
	return directURL,sampleRate,codec,hasSegments,nil
}
