package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	appName    = "Hush"
	appVersion = "1.0.1"
)

type Config struct {
	Version     int          `json:"version"`
	Protection  bool         `json:"protection"`
	CustomRules string       `json:"custom_rules"`
	AutoStart   bool         `json:"auto_start"`
	Lists       []ListConfig `json:"lists"`
}

type ListConfig struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	URL          string `json:"url"`
	Mirror       string `json:"mirror,omitempty"`
	Homepage     string `json:"homepage"`
	License      string `json:"license"`
	Enabled      bool   `json:"enabled"`
	BuiltIn      bool   `json:"built_in"`
	RuleCount    int    `json:"rule_count"`
	AllowCount   int    `json:"allow_count"`
	Skipped      int    `json:"skipped"`
	RawBytes     int    `json:"raw_bytes"`
	UpdatedAt    string `json:"updated_at"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	Error        string `json:"error,omitempty"`
	Updating     bool   `json:"updating,omitempty"`
}

func defaultLists() []ListConfig {
	return []ListConfig{
		{
			ID:          "core",
			Name:        "Hush 核心规则",
			Description: "内置的精选广告、统计与追踪域名，离线可用，随应用一同提供。",
			Homepage:    "",
			License:     "随 Hush 提供",
			Enabled:     true,
			BuiltIn:     true,
		},
		{
			ID:          "adguard-base",
			Name:        "AdGuard Base",
			Description: "AdGuard 官方通用广告过滤器，覆盖全球主流广告网络。",
			URL:         "https://cdn.jsdelivr.net/gh/AdguardTeam/FiltersRegistry@master/filters/filter_2_Base/filter.txt",
			Mirror:      "https://raw.githubusercontent.com/AdguardTeam/FiltersRegistry/master/filters/filter_2_Base/filter.txt",
			Homepage:    "https://github.com/AdguardTeam/AdGuardFilters",
			License:     "GPL-3.0",
			Enabled:     true,
		},
		{
			ID:          "adguard-china",
			Name:        "AdGuard 中文",
			Description: "面向中文网站的广告与恶意域名过滤，补充国内站点覆盖率。",
			URL:         "https://cdn.jsdelivr.net/gh/AdguardTeam/FiltersRegistry@master/filters/filter_224_Chinese/filter.txt",
			Mirror:      "https://raw.githubusercontent.com/AdguardTeam/FiltersRegistry/master/filters/filter_224_Chinese/filter.txt",
			Homepage:    "https://github.com/AdguardTeam/AdGuardFilters",
			License:     "GPL-3.0",
			Enabled:     true,
		},
		{
			ID:          "easyprivacy",
			Name:        "EasyPrivacy",
			Description: "EasyList 社区的隐私保护列表，拦截统计脚本、追踪像素与遥测请求。",
			URL:         "https://easylist.to/easylist/easyprivacy.txt",
			Homepage:    "https://easylist.to/",
			License:     "CC BY-SA 3.0",
			Enabled:     true,
		},
		{
			ID:          "peter-lowe",
			Name:        "Peter Lowe's List",
			Description: "精简的广告服务器域名清单，体积小、误杀率低，适合日常浏览。",
			URL:         "https://pgl.yoyo.org/adservers/serverlist.php?hostformat=adblockplus&showintro=0&mimetype=plaintext",
			Homepage:    "https://pgl.yoyo.org/adservers/",
			License:     "见项目主页",
			Enabled:     true,
		},
		{
			ID:          "adguard-spyware",
			Name:        "AdGuard Tracking Protection",
			Description: "更全面的追踪与遥测拦截，原始列表约 19 MB，按需开启。",
			URL:         "https://cdn.jsdelivr.net/gh/AdguardTeam/FiltersRegistry@master/filters/filter_3_Spyware/filter.txt",
			Mirror:      "https://raw.githubusercontent.com/AdguardTeam/FiltersRegistry/master/filters/filter_3_Spyware/filter.txt",
			Homepage:    "https://github.com/AdguardTeam/AdGuardFilters",
			License:     "GPL-3.0",
			Enabled:     false,
		},
	}
}

type diskConfig struct {
	Version     int          `json:"version"`
	Protection  bool         `json:"protection"`
	CustomRules string       `json:"custom_rules"`
	AutoStart   bool         `json:"auto_start"`
	Lists       []ListConfig `json:"lists"`
}

// cfgStore serialises all config mutations.
type cfgStore struct {
	mu   sync.Mutex
	path string
	cfg  Config
}

func loadConfig(dataDir string) (*cfgStore, error) {
	cs := &cfgStore{path: filepath.Join(dataDir, "config.json")}
	cfg := Config{Version: 1, Protection: true, Lists: defaultLists()}
	raw, err := os.ReadFile(cs.path)
	if err == nil {
		var disk diskConfig
		if uerr := json.Unmarshal(raw, &disk); uerr == nil {
			cfg.Protection = disk.Protection
			cfg.CustomRules = disk.CustomRules
			cfg.AutoStart = disk.AutoStart
			cfg.Version = disk.Version
			// Merge by ID so upgrades can add new lists without losing toggles.
			saved := make(map[string]ListConfig, len(disk.Lists))
			for _, l := range disk.Lists {
				saved[l.ID] = l
			}
			defs := defaultLists()
			merged := make([]ListConfig, 0, len(defs))
			for _, d := range defs {
				if s, ok := saved[d.ID]; ok {
					d.Enabled = s.Enabled
					d.RuleCount = s.RuleCount
					d.AllowCount = s.AllowCount
					d.Skipped = s.Skipped
					d.RawBytes = s.RawBytes
					d.UpdatedAt = s.UpdatedAt
					d.ETag = s.ETag
					d.LastModified = s.LastModified
					d.Error = s.Error
				}
				if d.BuiltIn {
					d.Enabled = true
				}
				merged = append(merged, d)
			}
			cfg.Lists = merged
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	cs.cfg = cfg
	return cs, nil
}

func (cs *cfgStore) saveLocked() error {
	disk := diskConfig{
		Version:     cs.cfg.Version,
		Protection:  cs.cfg.Protection,
		CustomRules: cs.cfg.CustomRules,
		AutoStart:   cs.cfg.AutoStart,
		Lists:       cs.cfg.Lists,
	}
	b, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(cs.path, b, 0o600)
}

func (cs *cfgStore) findListLocked(id string) *ListConfig {
	for i := range cs.cfg.Lists {
		if cs.cfg.Lists[i].ID == id {
			return &cs.cfg.Lists[i]
		}
	}
	return nil
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp-%d", path, time.Now().UnixNano())
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil {
		os.Remove(tmp)
		return werr
	}
	if cerr != nil {
		os.Remove(tmp)
		return cerr
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(path)
		if rerr := os.Rename(tmp, path); rerr != nil {
			os.Remove(tmp)
			return err
		}
	}
	return nil
}

func randomToken() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
