// 华为云解析 DNS（官方 SDK：huaweicloud-sdk-go-v3/services/dns）。
// 公网解析为全局服务，region 仅决定接入端点，默认 cn-north-4 可管理全部公网 zone。
package dns

import (
	"fmt"
	"strings"
	"sync"

	"github.com/huaweicloud/huaweicloud-sdk-go-v3/core/auth/basic"
	dns "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/dns/v2"
	dnsmodel "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/dns/v2/model"
	dnsregion "github.com/huaweicloud/huaweicloud-sdk-go-v3/services/dns/v2/region"
)

type huaweiProvider struct {
	c       *dns.DnsClient
	zoneMu  sync.RWMutex
	zoneIDs map[string]string
}

func buildHuawei(fields map[string]string) (Provider, error) {
	region := strings.TrimSpace(fields["region"])
	if region == "" {
		region = "cn-north-4"
	}
	auth := basic.NewCredentialsBuilder().
		WithAk(fields["access_key"]).
		WithSk(fields["secret_key"]).
		Build()
	c := dns.NewDnsClient(
		dns.DnsClientBuilder().
			WithRegion(dnsregion.ValueOf(region)).
			WithCredential(auth).
			Build())
	return &huaweiProvider{c: c, zoneIDs: make(map[string]string)}, nil
}

func i32(v int32) *int32 { return &v }

func hwErr(op string, err error) error {
	if err == nil {
		return nil // 成功也走这里：不判 nil 会把 nil 包成「操作: <nil>」假错误
	}
	if det, ok := err.(fmt.Stringer); ok {
		return fmt.Errorf("%s: %s", op, det.String())
	}
	return fmt.Errorf("%s: %v", op, err)
}

// zoneID 按名称查 zone id（华为云记录集接口需要 zone id）。
func (p *huaweiProvider) zoneID(zone string) (string, error) {
	z := cleanName(zone)
	p.zoneMu.RLock()
	id, ok := p.zoneIDs[z]
	p.zoneMu.RUnlock()
	if ok {
		return id, nil
	}
	zones, err := p.ListZones()
	if err != nil {
		return "", err
	}
	for _, zn := range zones {
		if zn.Name == z {
			return zn.ID, nil
		}
	}
	return "", fmt.Errorf("华为云账户中未找到域名 %s（请确认已在华为云云解析控制台添加该公网域名）", z)
}

func (p *huaweiProvider) ListZones() ([]Zone, error) {
	out := make([]Zone, 0)
	ids := make(map[string]string)
	var marker *string
	for {
		resp, err := p.c.ListPublicZones(&dnsmodel.ListPublicZonesRequest{Limit: i32(500), Marker: marker})
		if err != nil {
			return nil, hwErr("查询域名列表", err)
		}
		if resp.Zones == nil || len(*resp.Zones) == 0 {
			break
		}
		lastID := ""
		for _, zn := range *resp.Zones {
			if zn.Name == nil || zn.Id == nil {
				continue
			}
			name := cleanName(*zn.Name)
			if name != "" {
				out = append(out, Zone{ID: *zn.Id, Name: name})
				ids[name] = *zn.Id
			}
			lastID = *zn.Id
		}
		if lastID == "" || (marker != nil && *marker == lastID) || (len(*resp.Zones) < 500 && !hasNextPage(resp.Links)) {
			break
		}
		marker = &lastID
	}
	p.zoneMu.Lock()
	p.zoneIDs = ids
	p.zoneMu.Unlock()
	return out, nil
}

func hasNextPage(l *dnsmodel.PageLink) bool {
	return l != nil && l.Next != nil && *l.Next != ""
}

func (p *huaweiProvider) ListRecords(zone string) ([]Record, error) {
	zid, err := p.zoneID(zone)
	if err != nil {
		return nil, err
	}
	out := make([]Record, 0)
	var marker *string
	for {
		resp, err := p.c.ListRecordSetsByZone(&dnsmodel.ListRecordSetsByZoneRequest{ZoneId: zid, Limit: i32(500), Marker: marker})
		if err != nil {
			return nil, hwErr("查询解析记录", err)
		}
		if resp.Recordsets == nil || len(*resp.Recordsets) == 0 {
			break
		}
		lastID := ""
		for _, rs := range *resp.Recordsets {
			if rs.Id == nil || rs.Name == nil || rs.Type == nil {
				continue
			}
			// 华为云为 RRset：同名同类型可能聚合多值，取首个作为展示值
			val := ""
			if rs.Records != nil && len(*rs.Records) > 0 {
				val = strings.TrimSpace((*rs.Records)[0])
			}
			rec := Record{ID: *rs.Id, Name: cleanName(*rs.Name), Type: *rs.Type, Value: val, Line: "default"}
			if rs.Ttl != nil {
				rec.TTL = int(*rs.Ttl)
			}
			out = append(out, rec)
			lastID = *rs.Id
		}
		if lastID == "" || (marker != nil && *marker == lastID) || (len(*resp.Recordsets) < 500 && !hasNextPage(resp.Links)) {
			break
		}
		marker = &lastID
	}
	return out, nil
}

func (p *huaweiProvider) CreateRecord(zone, sub, rtype, value string, ttl int) (string, error) {
	zid, err := p.zoneID(zone)
	if err != nil {
		return "", err
	}
	resp, err := p.c.CreateRecordSet(&dnsmodel.CreateRecordSetRequest{
		ZoneId: zid,
		Body: &dnsmodel.CreateRecordSetRequestBody{
			Name:    fullName(sub, zone) + ".",
			Type:    rtype,
			Ttl:     i32(int32(ttl)),
			Records: []string{value},
		},
	})
	if err != nil {
		return "", hwErr("创建解析记录", err)
	}
	if resp.Id != nil {
		return *resp.Id, nil
	}
	return "", nil
}

func (p *huaweiProvider) UpdateRecord(zone, recordID, sub, rtype, value string, ttl int) error {
	zid, err := p.zoneID(zone)
	if err != nil {
		return err
	}
	records := []string{value}
	_, err = p.c.UpdateRecordSet(&dnsmodel.UpdateRecordSetRequest{
		ZoneId:      zid,
		RecordsetId: recordID,
		Body: &dnsmodel.UpdateRecordSetReq{
			Ttl:     i32(int32(ttl)),
			Records: &records,
		},
	})
	return hwErr("更新解析记录", err)
}

func (p *huaweiProvider) DeleteRecord(zone, recordID string) error {
	zid, err := p.zoneID(zone)
	if err != nil {
		return err
	}
	_, err = p.c.DeleteRecordSet(&dnsmodel.DeleteRecordSetRequest{
		ZoneId:      zid,
		RecordsetId: recordID,
	})
	return hwErr("删除解析记录", err)
}
