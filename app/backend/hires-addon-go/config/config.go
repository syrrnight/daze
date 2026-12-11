package config

import (
	"bufio"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const DefaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"

type Settings struct {
	AddonID, AddonName, AddonVersion string
	PublicBaseURL, AddonPathSecret, AdminPathSecret string
	PrimaryProvider string
	FailoverStrictMatch bool
	FailoverDurationToleranceSeconds int
	StatsToken, VaultPassword string
	PrecacheEnabled bool
	DashCacheMaxMB, StatsLogIntervalSeconds int
	AllowDownloads, CheckValidLossless bool
	SearchLimit int
	LogLevel, DataDir string
	EnableDocs, PublicPlays bool
	ArtworkHosts string
	DonateBTC, DonateETH, DonateUSDCERC20, DonateSOL, DonatePolygon string
	DonateDemo bool
	SupportEmail, SecurityEmail, AbuseEmail, SupportCoffeeURL string
	TrustProxyHeaders, TrustCFHeaders bool

	QobuzAppID, QobuzAppSecret, QobuzUserAuthToken, QobuzUserID string
	QobuzEmail, QobuzPassword, QobuzPasswordMD5 string
	QobuzBaseURL, QobuzProxyURL, TidalProxyURL, QobuzUserAgent string
	QobuzTimeoutSeconds float64
	QobuzMaxRetries int
	QobuzRateLimitPerSecond float64
	QobuzRateLimitBurst, QobuzMaxConcurrency int
	QobuzSelfCheck bool
	QobuzTokenCheckIntervalSeconds int
	QobuzTokenFile string
	TidalAccessToken, TidalRefreshToken, TidalClientID, TidalClientSecret, TidalCountryCode string
	TidalAPIBaseURL, TidalAuthBaseURL string
	TidalTokenExpiresAt int64
	ResolveProbeAccounts int

	SearchCacheTTLSeconds, StreamCacheTTLSeconds, CacheMaxEntries, RateLimitPerMinute int
}

func Defaults() Settings {
	return Settings{
		AddonID:"app.aveu.night.hires", AddonName:"aveu Hi-Res", AddonVersion:"1.0.0",
		PrimaryProvider:"tidal", FailoverStrictMatch:true, FailoverDurationToleranceSeconds:5,
		PrecacheEnabled:true, DashCacheMaxMB:48, StatsLogIntervalSeconds:60,
		AllowDownloads:true, SearchLimit:25, LogLevel:"INFO", DataDir:"./data",
		QobuzAppID:"312369995", QobuzBaseURL:"https://www.qobuz.com/api.json/0.2",
		QobuzUserAgent:DefaultUserAgent, QobuzTimeoutSeconds:25, QobuzMaxRetries:2,
		TidalClientID:"4N3n6Q1x95LL5K7p", TidalCountryCode:"US",
		TidalAPIBaseURL:"https://api.tidal.com/v1", TidalAuthBaseURL:"https://auth.tidal.com/v1/oauth2",
		QobuzRateLimitPerSecond:10, QobuzRateLimitBurst:20, QobuzMaxConcurrency:16,
		QobuzSelfCheck:true, QobuzTokenCheckIntervalSeconds:21600, ResolveProbeAccounts:3,
		SearchCacheTTLSeconds:600, StreamCacheTTLSeconds:300, CacheMaxEntries:4096, RateLimitPerMinute:600,
	}
}

// Load reads .env (if present) and then applies process environment variables,
// which always take precedence. Unknown variables are intentionally ignored.
func Load() (Settings, error) {
	values := map[string]string{}
	if f, err := os.Open(".env"); err == nil {
		defer f.Close()
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") { continue }
			line = strings.TrimPrefix(line, "export ")
			key, value, ok := strings.Cut(line, "=")
			if !ok { continue }
			key = strings.ToUpper(strings.TrimSpace(key))
			value = strings.TrimSpace(value)
			if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
				value = value[1:len(value)-1]
			}
			values[key] = value
		}
		if err := scanner.Err(); err != nil { return Settings{}, err }
	} else if !errors.Is(err, os.ErrNotExist) { return Settings{}, err }
	for _, pair := range os.Environ() {
		key, value, ok := strings.Cut(pair, "=")
		if ok { values[strings.ToUpper(key)] = value }
	}
	s := Defaults()
	str := func(key string, dst *string) { if v, ok := values[key]; ok { *dst = v } }
	boolv := func(key string, dst *bool) error { if v,ok:=values[key];ok { n,e:=strconv.ParseBool(strings.TrimSpace(v));if e!=nil{return fmt.Errorf("%s: %w",key,e)};*dst=n };return nil }
	intv := func(key string, dst *int, min,max int) error { if v,ok:=values[key];ok { n,e:=strconv.Atoi(strings.TrimSpace(v));if e!=nil{return fmt.Errorf("%s: %w",key,e)};if n<min||n>max{return fmt.Errorf("%s must be between %d and %d",key,min,max)};*dst=n };return nil }
	floatv := func(key string,dst *float64,min,max float64) error { if v,ok:=values[key];ok { n,e:=strconv.ParseFloat(strings.TrimSpace(v),64);if e!=nil{return fmt.Errorf("%s: %w",key,e)};if n<min||n>max{return fmt.Errorf("%s must be between %g and %g",key,min,max)};*dst=n };return nil }
	stringFields:=[]struct{k string;p *string}{
		{"ADDON_ID",&s.AddonID},{"ADDON_NAME",&s.AddonName},{"ADDON_VERSION",&s.AddonVersion},
		{"PUBLIC_BASE_URL",&s.PublicBaseURL},{"ADDON_PATH_SECRET",&s.AddonPathSecret},{"ADMIN_PATH_SECRET",&s.AdminPathSecret},
		{"PRIMARY_PROVIDER",&s.PrimaryProvider},{"STATS_TOKEN",&s.StatsToken},{"VAULT_PASSWORD",&s.VaultPassword},
		{"LOG_LEVEL",&s.LogLevel},{"DATA_DIR",&s.DataDir},{"ARTWORK_HOSTS",&s.ArtworkHosts},
		{"DONATE_BTC",&s.DonateBTC},{"DONATE_ETH",&s.DonateETH},{"DONATE_USDC_ERC20",&s.DonateUSDCERC20},{"DONATE_SOL",&s.DonateSOL},{"DONATE_POLYGON",&s.DonatePolygon},
		{"SUPPORT_EMAIL",&s.SupportEmail},{"SECURITY_EMAIL",&s.SecurityEmail},{"ABUSE_EMAIL",&s.AbuseEmail},{"SUPPORT_COFFEE_URL",&s.SupportCoffeeURL},
		{"QOBUZ_APP_ID",&s.QobuzAppID},{"QOBUZ_APP_SECRET",&s.QobuzAppSecret},{"QOBUZ_USER_AUTH_TOKEN",&s.QobuzUserAuthToken},{"QOBUZ_USER_ID",&s.QobuzUserID},
		{"QOBUZ_EMAIL",&s.QobuzEmail},{"QOBUZ_PASSWORD",&s.QobuzPassword},{"QOBUZ_PASSWORD_MD5",&s.QobuzPasswordMD5},
		{"QOBUZ_BASE_URL",&s.QobuzBaseURL},{"QOBUZ_PROXY_URL",&s.QobuzProxyURL},{"TIDAL_PROXY_URL",&s.TidalProxyURL},{"QOBUZ_USER_AGENT",&s.QobuzUserAgent},{"QOBUZ_TOKEN_FILE",&s.QobuzTokenFile},
		{"TIDAL_ACCESS_TOKEN",&s.TidalAccessToken},{"TIDAL_REFRESH_TOKEN",&s.TidalRefreshToken},{"TIDAL_CLIENT_ID",&s.TidalClientID},{"TIDAL_CLIENT_SECRET",&s.TidalClientSecret},{"TIDAL_COUNTRY_CODE",&s.TidalCountryCode},{"TIDAL_API_BASE_URL",&s.TidalAPIBaseURL},{"TIDAL_AUTH_BASE_URL",&s.TidalAuthBaseURL},
	}
	for _, f := range stringFields { str(f.k,f.p) }
	boolFields:=[]struct{k string;p *bool}{
		{"FAILOVER_STRICT_MATCH",&s.FailoverStrictMatch},{"PRECACHE_ENABLED",&s.PrecacheEnabled},{"ALLOW_DOWNLOADS",&s.AllowDownloads},
		{"CHECK_VALID_LOSSLESS",&s.CheckValidLossless},{"ENABLE_DOCS",&s.EnableDocs},{"PUBLIC_PLAYS",&s.PublicPlays},{"DONATE_DEMO",&s.DonateDemo},
		{"TRUST_PROXY_HEADERS",&s.TrustProxyHeaders},{"TRUST_CF_HEADERS",&s.TrustCFHeaders},{"QOBUZ_SELF_CHECK",&s.QobuzSelfCheck},
	}
	for _,f:=range boolFields { if err:=boolv(f.k,f.p);err!=nil{return Settings{},err} }
	intFields:=[]struct{k string;p *int;min,max int}{
		{"FAILOVER_DURATION_TOLERANCE_SECONDS",&s.FailoverDurationToleranceSeconds,0,60},{"DASH_CACHE_MAX_MB",&s.DashCacheMaxMB,4,512},
		{"STATS_LOG_INTERVAL_SECONDS",&s.StatsLogIntervalSeconds,0,2147483647},{"SEARCH_LIMIT",&s.SearchLimit,1,50},
		{"QOBUZ_MAX_RETRIES",&s.QobuzMaxRetries,0,5},{"QOBUZ_RATE_LIMIT_BURST",&s.QobuzRateLimitBurst,1,100},
		{"QOBUZ_MAX_CONCURRENCY",&s.QobuzMaxConcurrency,1,64},{"QOBUZ_TOKEN_CHECK_INTERVAL_SECONDS",&s.QobuzTokenCheckIntervalSeconds,0,2147483647},
		{"RESOLVE_PROBE_ACCOUNTS",&s.ResolveProbeAccounts,1,8},{"SEARCH_CACHE_TTL_SECONDS",&s.SearchCacheTTLSeconds,0,3600},
		{"STREAM_CACHE_TTL_SECONDS",&s.StreamCacheTTLSeconds,0,3600},{"CACHE_MAX_ENTRIES",&s.CacheMaxEntries,16,10000},
		{"RATE_LIMIT_PER_MINUTE",&s.RateLimitPerMinute,0,10000},
	}
	for _,f:=range intFields { if err:=intv(f.k,f.p,f.min,f.max);err!=nil{return Settings{},err} }
	if v,ok:=values["TIDAL_TOKEN_EXPIRES_AT"];ok { n,e:=strconv.ParseInt(strings.TrimSpace(v),10,64);if e!=nil{return Settings{},fmt.Errorf("TIDAL_TOKEN_EXPIRES_AT: %w",e)};s.TidalTokenExpiresAt=n }
	if err:=floatv("QOBUZ_TIMEOUT_SECONDS",&s.QobuzTimeoutSeconds,5,120);err!=nil{return Settings{},err}
	if err:=floatv("QOBUZ_RATE_LIMIT_PER_SECOND",&s.QobuzRateLimitPerSecond,0,50);err!=nil{return Settings{},err}
	for _, secret := range []struct{name,value string}{{"ADDON_PATH_SECRET",s.AddonPathSecret},{"STATS_TOKEN",s.StatsToken},{"ADMIN_PATH_SECRET",s.AdminPathSecret},{"VAULT_PASSWORD",s.VaultPassword}} {
		if secret.value!="" && !validSecret(secret.value) { return Settings{},fmt.Errorf("%s must be 16-128 URL-safe characters",secret.name) }
	}
	s.PublicBaseURL = strings.TrimRight(strings.TrimSpace(s.PublicBaseURL),"/")
	s.QobuzBaseURL = strings.TrimRight(strings.TrimSpace(s.QobuzBaseURL),"/")
	s.TidalAPIBaseURL = strings.TrimRight(strings.TrimSpace(s.TidalAPIBaseURL),"/")
	s.TidalAuthBaseURL = strings.TrimRight(strings.TrimSpace(s.TidalAuthBaseURL),"/")
	s.TidalCountryCode = strings.ToUpper(strings.TrimSpace(s.TidalCountryCode))
	s.QobuzAppID=strings.TrimSpace(s.QobuzAppID);s.QobuzAppSecret=strings.TrimSpace(s.QobuzAppSecret)
	s.QobuzUserAuthToken=strings.TrimSpace(s.QobuzUserAuthToken);s.QobuzUserID=strings.TrimSpace(s.QobuzUserID)
	if s.QobuzTokenFile!="" { s.QobuzTokenFile=expandHome(s.QobuzTokenFile) }
	s.DataDir=expandHome(s.DataDir)
	return s,nil
}

func validSecret(s string) bool {
	if len(s)<16||len(s)>128{return false}
	for _,c:=range s { if !(c>='A'&&c<='Z')&&!(c>='a'&&c<='z')&&!(c>='0'&&c<='9')&&c!='_'&&c!='-' {return false} }
	return true
}
func expandHome(p string) string { if p=="~" { if h,e:=os.UserHomeDir();e==nil{return h} };if strings.HasPrefix(p,"~/"){if h,e:=os.UserHomeDir();e==nil{return filepath.Join(h,p[2:])}};return p }
func (s Settings) RoutePrefix() string { if s.AddonPathSecret=="" {return ""};return "/s/"+s.AddonPathSecret }
func (s Settings) CanPasswordLogin() bool { return s.QobuzEmail!=""&&(s.QobuzPassword!=""||s.QobuzPasswordMD5!="") }
func (s Settings) QobuzConfigured() bool { return s.QobuzAppID!=""&&s.QobuzAppSecret!=""&&(s.QobuzUserAuthToken!=""||s.CanPasswordLogin()) }
func (s Settings) QobuzPasswordValue() string { if v:=strings.TrimSpace(s.QobuzPasswordMD5);v!=""{return strings.ToLower(v)};if s.QobuzPassword==""{return ""};sum:=md5.Sum([]byte(s.QobuzPassword));return hex.EncodeToString(sum[:]) }
func (s Settings) TokenPath() string { if strings.TrimSpace(s.QobuzTokenFile)!=""{return s.QobuzTokenFile};return filepath.Join(s.DataDir,"qobuz-token.json") }
