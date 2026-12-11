package multisource

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type ArcodResolver struct { BaseURL string; Client *http.Client }

func NewArcodResolver(client *http.Client) *ArcodResolver {
	if client==nil { client=&http.Client{Timeout:9*time.Second} }
	base:=strings.TrimRight(os.Getenv("ARCOD_BASE_URL"),"/")
	if base=="" { base="https://arcod.xyz" }
	return &ArcodResolver{BaseURL:base,Client:client}
}

func safeHTTPSURL(raw string) (*url.URL,bool) {
	u,err:=url.Parse(raw)
	if err!=nil||u.Scheme!="https"||u.Host==""||u.User!=nil{return nil,false}
	host:=u.Hostname()
	if ip:=net.ParseIP(host);ip!=nil && (ip.IsLoopback()||ip.IsPrivate()||ip.IsLinkLocalUnicast()||ip.IsUnspecified()){return nil,false}
	return u,true
}

func (r *ArcodResolver) Resolve(ctx context.Context,id,quality string)(*ResolvedStream,error) {
	trackID:=strings.TrimPrefix(strings.TrimSpace(id),"ar:")
	if !numericID.MatchString(trackID){return nil,fmt.Errorf("invalid Arcod track ID")}
	if r==nil||r.Client==nil{return nil,fmt.Errorf("Arcod resolver is not configured")}
	base,ok:=safeHTTPSURL(strings.TrimRight(r.BaseURL,"/"))
	if !ok{return nil,fmt.Errorf("invalid Arcod base URL")}
	base.Path+="/api/player/stream/"+trackID
	tier:=normaliseQobuzQuality(quality)
	chain:=[]int{27,7,6}
	if tier=="HIGH"{chain=[]int{7,6}} else if tier=="LOW"{chain=[]int{5}}
	for _,qualityID:=range chain {
		u:=*base
		q:=u.Query();q.Set("quality",fmt.Sprint(qualityID));u.RawQuery=q.Encode()
		var ticket struct{URL string `json:"url"`;Error string `json:"error"`}
		if err:=getJSON(ctx,r.Client,u.String(),8*time.Second,&ticket);err!=nil||ticket.Error!=""{continue}
		if _,ok:=safeHTTPSURL(ticket.URL);!ok{continue}
		description:=DescribeAudioURL(ctx,r.Client,ticket.URL,9*time.Second)
		if description.Error!=""{continue}
		if description.Codec=="mp3" {
			if tier!="LOW"{continue}
			return &ResolvedStream{URL:description.URL,Codec:"mp3",Container:"mp3",Manifest:"none",Encrypted:false,Format:"mp3",Quality:QualityLabel(description),Provider:"Arcod"},nil
		}
		if description.Codec!="flac"||description.SampleRate==0||description.BitDepth==0{continue}
		if _,ok:=safeHTTPSURL(description.URL);!ok{continue}
		return &ResolvedStream{URL:description.URL,Codec:"flac",Container:"flac",Manifest:"none",Encrypted:false,SampleRate:description.SampleRate,BitDepth:description.BitDepth,Bitrate:description.Bitrate,Format:"flac",Quality:QualityLabel(description),Provider:"Arcod"},nil
	}
	return nil,nil
}

type MonochromeResolver struct { IndexURL string }

func NewMonochromeResolver() *MonochromeResolver {
	index:=strings.TrimRight(os.Getenv("MONOCHROME_INDEX_BASE_URL"),"/")
	if index==""{index="https://tracks.monochrome.st"}
	return &MonochromeResolver{IndexURL:index}
}

func (r *MonochromeResolver) Resolve(id string)(*ResolvedStream,error) {
	trackID:=strings.TrimPrefix(strings.TrimSpace(id),"mc:")
	if len(trackID)<15||!numericID.MatchString(trackID){return nil,fmt.Errorf("invalid Monochrome track ID")}
	base,ok:=safeHTTPSURL(r.IndexURL);if !ok{return nil,fmt.Errorf("invalid Monochrome index URL")}
	base.Path+="/track/"+trackID
	return &ResolvedStream{URL:base.String(),Codec:"flac",Container:"flac",Manifest:"none",Encrypted:false,Format:"flac",Quality:"Lossless FLAC",Provider:"Monochrome"},nil
}
