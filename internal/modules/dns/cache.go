package dns

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	zoneCacheTTL   = 5 * time.Minute
	recordCacheTTL = 30 * time.Second
)

type providerCacheKey struct {
	id       uint
	provider string
	fields   string
	build    uintptr
}

type dnsCacheKey struct {
	accountID uint
	fields    string
	zone      string
}

type zoneCacheEntry struct {
	zones   []Zone
	expires time.Time
}

type recordCacheEntry struct {
	records []Record
	expires time.Time
}

type flightCall struct {
	done chan struct{}
	ver  uint64
}

var (
	providerClients = struct {
		sync.Mutex
		items map[providerCacheKey]Provider
	}{items: make(map[providerCacheKey]Provider)}

	dnsDataCache = struct {
		sync.Mutex
		zones     map[dnsCacheKey]zoneCacheEntry
		records   map[dnsCacheKey]recordCacheEntry
		zoneIn    map[dnsCacheKey]*flightCall
		recordIn  map[dnsCacheKey]*flightCall
		zoneVer   map[dnsCacheKey]uint64
		recordVer map[dnsCacheKey]uint64
	}{
		zones:     make(map[dnsCacheKey]zoneCacheEntry),
		records:   make(map[dnsCacheKey]recordCacheEntry),
		zoneIn:    make(map[dnsCacheKey]*flightCall),
		recordIn:  make(map[dnsCacheKey]*flightCall),
		zoneVer:   make(map[dnsCacheKey]uint64),
		recordVer: make(map[dnsCacheKey]uint64),
	}
)

// cacheFingerprint 只使用密文与时间戳哈希，不把明文凭据放进 key。
func (m *Module) cacheFingerprint(a *DnsAccount) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", a.Fields, a.CreatedAt.UnixNano(), a.UpdatedAt.UnixNano())))
	return hex.EncodeToString(sum[:8])
}

func cloneZones(in []Zone) []Zone {
	out := make([]Zone, len(in))
	copy(out, in)
	return out
}

func cloneRecords(in []Record) []Record {
	out := make([]Record, len(in))
	copy(out, in)
	return out
}

func (m *Module) providerCached(a *DnsAccount) (Provider, error) {
	if m.testProvider != nil {
		return m.testProvider, nil
	}
	if a.ID == 0 || a.Fields == "" {
		return m.buildProvider(a)
	}
	var buildPtr uintptr
	if spec := FindProvider(a.Provider); spec != nil && spec.Build != nil {
		buildPtr = reflect.ValueOf(spec.Build).Pointer()
	}
	key := providerCacheKey{id: a.ID, provider: a.Provider, fields: m.cacheFingerprint(a), build: buildPtr}
	providerClients.Lock()
	defer providerClients.Unlock()
	if p, ok := providerClients.items[key]; ok {
		return p, nil
	}
	p, err := m.buildProvider(a)
	if err != nil {
		return nil, err
	}
	providerClients.items[key] = p
	return p, nil
}

func (m *Module) zonesCached(a *DnsAccount, p Provider, force bool) ([]Zone, bool, error) {
	if m.testProvider != nil {
		z, err := p.ListZones()
		return cloneZones(nonNilZones(z)), false, err
	}
	key := dnsCacheKey{accountID: a.ID, fields: m.cacheFingerprint(a)}
	for {
		dnsDataCache.Lock()
		if !force {
			if e, ok := dnsDataCache.zones[key]; ok && time.Now().Before(e.expires) {
				out := cloneZones(e.zones)
				dnsDataCache.Unlock()
				return out, true, nil
			}
		}
		if call, ok := dnsDataCache.zoneIn[key]; ok {
			dnsDataCache.Unlock()
			<-call.done
			force = false
			continue
		}
		call := &flightCall{done: make(chan struct{}), ver: dnsDataCache.zoneVer[key]}
		dnsDataCache.zoneIn[key] = call
		dnsDataCache.Unlock()

		zones, err := p.ListZones()
		dnsDataCache.Lock()
		if err == nil && dnsDataCache.zoneVer[key] == call.ver {
			zones = cloneZones(nonNilZones(zones))
			dnsDataCache.zones[key] = zoneCacheEntry{zones: zones, expires: time.Now().Add(zoneCacheTTL)}
		}
		delete(dnsDataCache.zoneIn, key)
		close(call.done)
		dnsDataCache.Unlock()
		if err != nil {
			return nil, false, err
		}
		return cloneZones(zones), false, nil
	}
}

func (m *Module) recordsCached(a *DnsAccount, p Provider, zone string, force bool) ([]Record, bool, error) {
	if m.testProvider != nil {
		r, err := p.ListRecords(zone)
		return cloneRecords(nonNilRecords(r)), false, err
	}
	key := dnsCacheKey{accountID: a.ID, fields: m.cacheFingerprint(a), zone: cleanName(zone)}
	for {
		dnsDataCache.Lock()
		if !force {
			if e, ok := dnsDataCache.records[key]; ok && time.Now().Before(e.expires) {
				out := cloneRecords(e.records)
				dnsDataCache.Unlock()
				return out, true, nil
			}
		}
		if call, ok := dnsDataCache.recordIn[key]; ok {
			dnsDataCache.Unlock()
			<-call.done
			force = false
			continue
		}
		call := &flightCall{done: make(chan struct{}), ver: dnsDataCache.recordVer[key]}
		dnsDataCache.recordIn[key] = call
		dnsDataCache.Unlock()

		recs, err := p.ListRecords(zone)
		dnsDataCache.Lock()
		if err == nil && dnsDataCache.recordVer[key] == call.ver {
			recs = cloneRecords(nonNilRecords(recs))
			dnsDataCache.records[key] = recordCacheEntry{records: recs, expires: time.Now().Add(recordCacheTTL)}
		}
		delete(dnsDataCache.recordIn, key)
		close(call.done)
		dnsDataCache.Unlock()
		if err != nil {
			return nil, false, err
		}
		return cloneRecords(recs), false, nil
	}
}

func (m *Module) storeZones(a *DnsAccount, zones []Zone) {
	if m.testProvider != nil || a == nil {
		return
	}
	key := dnsCacheKey{accountID: a.ID, fields: m.cacheFingerprint(a)}
	dnsDataCache.Lock()
	dnsDataCache.zoneVer[key]++
	dnsDataCache.zones[key] = zoneCacheEntry{zones: cloneZones(nonNilZones(zones)), expires: time.Now().Add(zoneCacheTTL)}
	dnsDataCache.Unlock()
}

func nonNilZones(in []Zone) []Zone {
	if in == nil {
		return []Zone{}
	}
	return in
}

func nonNilRecords(in []Record) []Record {
	if in == nil {
		return []Record{}
	}
	return in
}

func (m *Module) invalidateAccount(id uint) {
	if m.testProvider != nil {
		return
	}
	providerClients.Lock()
	for k := range providerClients.items {
		if k.id == id {
			delete(providerClients.items, k)
		}
	}
	providerClients.Unlock()

	dnsDataCache.Lock()
	for k := range dnsDataCache.zoneIn {
		if k.accountID == id {
			dnsDataCache.zoneVer[k]++
		}
	}
	for k := range dnsDataCache.recordIn {
		if k.accountID == id {
			dnsDataCache.recordVer[k]++
		}
	}
	for k := range dnsDataCache.zones {
		if k.accountID == id {
			delete(dnsDataCache.zones, k)
		}
	}
	for k := range dnsDataCache.records {
		if k.accountID == id {
			delete(dnsDataCache.records, k)
		}
	}
	dnsDataCache.Unlock()
}

func (m *Module) invalidateRecords(accountID uint, zone string) {
	if m.testProvider != nil {
		return
	}
	z := cleanName(zone)
	dnsDataCache.Lock()
	for k := range dnsDataCache.recordIn {
		if k.accountID == accountID && (z == "" || k.zone == z) {
			dnsDataCache.recordVer[k]++
		}
	}
	for k := range dnsDataCache.records {
		if k.accountID == accountID && (z == "" || k.zone == z) {
			delete(dnsDataCache.records, k)
		}
	}
	dnsDataCache.Unlock()
}

// 以下写包装在成功后失效对应 records 缓存，testProvider 下天然无缓存副作用。
func (m *Module) createOn(p Provider, a *DnsAccount, zone, sub, rtype, value string, ttl int) (string, error) {
	id, err := p.CreateRecord(zone, sub, rtype, value, ttl)
	if err == nil && a != nil {
		m.invalidateRecords(a.ID, zone)
	}
	return id, err
}

func (m *Module) updateOn(p Provider, a *DnsAccount, zone, id, sub, rtype, value string, ttl int) error {
	err := p.UpdateRecord(zone, id, sub, rtype, value, ttl)
	if err == nil && a != nil {
		m.invalidateRecords(a.ID, zone)
	}
	return err
}

func (m *Module) deleteOn(p Provider, a *DnsAccount, zone, id string) error {
	err := p.DeleteRecord(zone, id)
	if err == nil && a != nil {
		m.invalidateRecords(a.ID, zone)
	}
	return err
}

func cacheHeader(c *gin.Context, hit bool) {
	if hit {
		c.Header("X-DNS-Cache", "HIT")
	} else {
		c.Header("X-DNS-Cache", "MISS")
	}
}
