package multisource

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

var numericID = regexp.MustCompile(`^\d+$`)
var metingTrackID = regexp.MustCompile(`[?&]id=(\d+)`)

func getJSON(ctx context.Context, client *http.Client, rawURL string, timeout time.Duration, target any) error {
	if client == nil { client = &http.Client{Timeout: timeout} }
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil { return err }
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "aveu-hires-addon/1.0")
	resp, err := client.Do(req)
	if err != nil { return err }
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 { return fmt.Errorf("upstream returned HTTP %d", resp.StatusCode) }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(target); err != nil { return err }
	return nil
}

func endpoint(base, path string, query url.Values) (string, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil { return "", fmt.Errorf("invalid HTTPS provider URL") }
	u.Path += path
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func SearchArcod(ctx context.Context, client *http.Client, query, base string) ([]Track, error) {
	if strings.TrimSpace(query)=="" { return []Track{}, nil }
	if base=="" { base=os.Getenv("ARCOD_BASE_URL") }
	if base=="" { base="https://arcod.xyz" }
	q:=url.Values{"q":[]string{query},"limit":[]string{"15"}}
	raw,err:=endpoint(base,"/api/search",q); if err!=nil{return nil,err}
	var payload struct { Data struct { Tracks struct { Items []struct {
		ID json.Number `json:"id"`; Title string `json:"title"`; Streamable *bool `json:"streamable"`
		HiRes bool `json:"hires"`; MaxBitDepth int `json:"maximum_bit_depth"`; Duration int `json:"duration"`
		Performer struct{Name string `json:"name"`} `json:"performer"`
		Album struct{Title string `json:"title"`; Image struct{Large string `json:"large"`} `json:"image"`} `json:"album"`
	} `json:"items"` } `json:"tracks"` } `json:"data"` }
	if err:=getJSON(ctx,client,raw,6*time.Second,&payload);err!=nil{return nil,err}
	out:=make([]Track,0,20); seen:=map[string]bool{}
	for _,v:=range payload.Data.Tracks.Items {
		id:=v.ID.String(); if !numericID.MatchString(id)||v.Title==""||(v.Streamable!=nil&&!*v.Streamable)||seen[id]{continue}; seen[id]=true
		art:=v.Album.Image.Large; if !strings.HasPrefix(strings.ToLower(art),"https://"){art=""}
		quality:="LOSSLESS";if v.HiRes||v.MaxBitDepth>16{quality="HI_RES_LOSSLESS"}
		out=append(out,Track{ID:"ar:"+id,Title:v.Title,Artist:v.Performer.Name,Album:v.Album.Title,Duration:v.Duration,ArtworkURL:art,Format:"flac",AudioQuality:quality,Source:"Arcod"})
		if len(out)==20{break}
	}
	return out,nil
}

func SearchDeezer(ctx context.Context, client *http.Client, query string) ([]Track,error) {
	if strings.TrimSpace(query)==""{return []Track{},nil}
	q:=url.Values{"q":[]string{query},"limit":[]string{"25"}}
	raw,_:=endpoint("https://api.deezer.com","/search",q)
	var payload struct{Data []struct{
		ID json.Number `json:"id"`; Title string `json:"title"`; ISRC string `json:"isrc"`; Duration int `json:"duration"`
		Artist struct{Name string `json:"name"`} `json:"artist"`
		Album struct{Title string `json:"title"`;CoverXL string `json:"cover_xl"`;CoverMedium string `json:"cover_medium"`} `json:"album"`
	}`json:"data"`}
	if err:=getJSON(ctx,client,raw,8*time.Second,&payload);err!=nil{return nil,err}
	out:=make([]Track,0,20)
	for _,v:=range payload.Data{ id:=v.ID.String();if !numericID.MatchString(id)||v.Title==""{continue};art:=v.Album.CoverXL;if art==""{art=v.Album.CoverMedium};if !strings.HasPrefix(strings.ToLower(art),"https://"){art=""};out=append(out,Track{ID:"dz:"+id,Title:v.Title,Artist:v.Artist.Name,Album:v.Album.Title,Duration:v.Duration,ArtworkURL:art,Format:"flac",AudioQuality:"LOSSLESS",Source:"Deezer"});if len(out)==20{break}}
	return out,nil
}

func SearchNetease(ctx context.Context, client *http.Client, query, upstream, meting string) ([]Track,error) {
	if strings.TrimSpace(query)==""{return []Track{},nil}
	if upstream==""{upstream=os.Getenv("NETEASE_UPSTREAM_BASE_URL")}
	if meting==""{meting=os.Getenv("NETEASE_METING_BASE_URL")}
	if meting==""{meting="https://api.qijieya.cn/meting/"}
	if upstream!=""{
		q:=url.Values{"q":[]string{query},"quality":[]string{"lossless"}}
		raw,err:=endpoint(upstream,"/search",q)
		if err==nil{
			var payload struct{Tracks []struct{ID string `json:"id"`;Title string `json:"title"`;Artist string `json:"artist"`;Album string `json:"album"`;Duration int `json:"duration"`;Artwork string `json:"artworkURL"`}`json:"tracks"`}
			if getJSON(ctx,client,raw,6*time.Second,&payload)==nil{
				out:=make([]Track,0,15);seen:=map[string]bool{}
				for _,v:=range payload.Tracks{id:=strings.TrimPrefix(v.ID,"ne_");if !numericID.MatchString(id)||v.Title==""||seen[id]{continue};seen[id]=true;art:=v.Artwork;if !strings.HasPrefix(strings.ToLower(art),"https://"){art=""};out=append(out,Track{ID:"ne:"+id,Title:v.Title,Artist:v.Artist,Album:v.Album,Duration:v.Duration,ArtworkURL:art,Format:"flac",AudioQuality:"LOSSLESS",Source:"Netease"});if len(out)==15{break}}
				if len(out)>0{return out,nil}
			}
		}
	}
	q:=url.Values{"server":[]string{"netease"},"type":[]string{"search"},"id":[]string{query},"limit":[]string{"15"}}
	raw,err:=endpoint(meting,"/",q);if err!=nil{return nil,err}
	var rows []struct{Name string `json:"name"`;URL string `json:"url"`;Artist any `json:"artist"`;Album string `json:"album"`;Pic string `json:"pic"`}
	if err:=getJSON(ctx,client,raw,5*time.Second,&rows);err!=nil{return nil,err}
	out:=make([]Track,0,15);seen:=map[string]bool{}
	for _,v:=range rows{m:=metingTrackID.FindStringSubmatch(v.URL);if len(m)!=2||v.Name==""||seen[m[1]]{continue};seen[m[1]]=true;artist:="";switch a:=v.Artist.(type){case string:artist=a;case []any:parts:=make([]string,0,len(a));for _,p:=range a{if s,ok:=p.(string);ok{parts=append(parts,s)}};artist=strings.Join(parts,", ")};art:=v.Pic;if !strings.HasPrefix(strings.ToLower(art),"https://"){art=""};out=append(out,Track{ID:"ne:"+m[1],Title:v.Name,Artist:artist,Album:v.Album,ArtworkURL:art,Format:"flac",AudioQuality:"LOSSLESS",Source:"Netease"});if len(out)==15{break}}
	return out,nil
}

// SearchCatalogues queries the supported catalogues concurrently and preserves provider order.
func SearchCatalogues(ctx context.Context, client *http.Client, query, monochromeURL string) ([]Track,error) {
	type result struct{tracks []Track;err error}
	searches:=[]func()( []Track,error){
		func()([]Track,error){return SearchMonochrome(ctx,client,query,monochromeURL)},
		func()([]Track,error){return SearchArcod(ctx,client,query,"")},
		func()([]Track,error){return SearchDeezer(ctx,client,query)},
		func()([]Track,error){return SearchNetease(ctx,client,query,"","")},
	}
	results:=make([]result,len(searches));var wg sync.WaitGroup
	for i,fn:=range searches{wg.Add(1);go func(i int,fn func()([]Track,error)){defer wg.Done();results[i].tracks,results[i].err=fn()}(i,fn)}
	wg.Wait()
	combined:=make([]Track,0,40);seen:=map[string]bool{};failures:=0
	for _,r:=range results{
		if r.err!=nil{failures++;continue}
		for _,t:=range r.tracks{
			key:=normaliseTrackText(t.Title)+"|"+normaliseTrackText(t.Artist)+"|"+fmt.Sprint(t.Duration)
			if seen[key]{continue};seen[key]=true;combined=append(combined,t)
			if len(combined)>=40{break}
		}
		if len(combined)>=40{break}
	}
	if failures==len(results){return combined,fmt.Errorf("all catalogue providers failed")}
	return combined,nil
}


func normaliseTrackText(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	space := false
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r); space = false
		} else if r >= 0x00c0 && r <= 0x024f {
			b.WriteRune(r); space = false
		} else if !space && b.Len() > 0 {
			b.WriteByte(' '); space = true
		}
	}
	return strings.TrimSpace(b.String())
}
