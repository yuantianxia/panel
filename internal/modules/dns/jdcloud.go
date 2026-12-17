// 京东云解析 DNS（官方 SDK：jdcloud-api/jdcloud-sdk-go，clouddnsservice 服务）。
package dns

import (
	"fmt"
	"strings"

	"github.com/jdcloud-api/jdcloud-sdk-go/core"
	apis "github.com/jdcloud-api/jdcloud-sdk-go/services/clouddnsservice/apis"
	models "github.com/jdcloud-api/jdcloud-sdk-go/services/clouddnsservice/models"
	client "github.com/jdcloud-api/jdcloud-sdk-go/services/clouddnsservice/client"
)

type jdProvider struct {
	c *client.ClouddnsserviceClient
}

func buildJDCloud(fields map[string]string) (Provider, error) {
	cred := core.NewCredentials(fields["access_key"], fields["secret_key"])
	c := client.NewClouddnsserviceClient(cred)
	return &jdProvider{c: c}, nil
}

// region 京东云云解析固定区域。
const jdDNSRegion = "cn-north-1"

func jdErr(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %v", op, err)
}

// domainID 按名称查域名 ID（记录接口使用 domainId）。
func (p *jdProvider) domainID(zone string) (int, error) {
	z := cleanName(zone)
	for page := 1; page <= 50; page++ {
		resp, err := p.c.GetDomains(apis.NewGetDomainsRequest(jdDNSRegion, page, 100))
		if err != nil {
			return 0, jdErr("查询域名列表", err)
		}
		for _, d := range resp.Result.DataList {
			if cleanName(d.DomainName) == z {
				return d.Id, nil
			}
		}
		if page*100 >= resp.Result.TotalCount {
			break
		}
	}
	return 0, fmt.Errorf("京东云账户中未找到域名 %s（请确认已在京东云云解析控制台添加该主域名）", z)
}

func (p *jdProvider) ListZones() ([]Zone, error) {
	var out []Zone
	for page := 1; page <= 50; page++ {
		resp, err := p.c.GetDomains(apis.NewGetDomainsRequest(jdDNSRegion, page, 100))
		if err != nil {
			return nil, jdErr("查询域名列表", err)
		}
		for _, d := range resp.Result.DataList {
			name := cleanName(d.DomainName)
			if name != "" {
				out = append(out, Zone{ID: fmt.Sprintf("%d", d.Id), Name: name})
			}
		}
		if page*100 >= resp.Result.TotalCount {
			break
		}
	}
	return out, nil
}

func (p *jdProvider) ListRecords(zone string) ([]Record, error) {
	did, err := p.domainID(zone)
	if err != nil {
		return nil, err
	}
	z := cleanName(zone)
	var out []Record
	for page := 1; page <= 50; page++ {
		req := apis.NewSearchRRRequest(jdDNSRegion, fmt.Sprintf("%d", did))
		pn, ps := page, 100
		req.PageNumber = &pn
		req.PageSize = &ps
		resp, err := p.c.SearchRR(req)
		if err != nil {
			return nil, jdErr("查询解析记录", err)
		}
		for _, r := range resp.Result.DataList {
			value := strings.TrimSpace(r.HostValue)
			switch {
			case strings.EqualFold(r.Type, "MX"):
				value = canonicalMX(value, r.MxPriority)
			case strings.EqualFold(r.Type, "SRV"):
				// 京东 SRV：优先级/端口独立字段，值存 "权重 目标"（或仅目标）；完整 4 段则原样
				if f := strings.Fields(value); len(f) < 4 {
					weight, target := r.Weight, value
					if len(f) == 2 {
						if w, ok := validUint(f[0], 65535); ok {
							weight, target = w, f[1]
						}
					}
					value = canonicalSRV(r.MxPriority, weight, r.Port, target)
				}
			}
			out = append(out, Record{
				ID:    fmt.Sprintf("%d", r.Id),
				Name:  fullName(cleanName(r.HostRecord), z),
				Type:  r.Type,
				Value: value,
				TTL:   r.Ttl,
			})
		}
		if page*100 >= resp.Result.TotalCount {
			break
		}
	}
	return out, nil
}

func (p *jdProvider) CreateRecord(zone, sub, rtype, value string, ttl int) (string, error) {
	did, err := p.domainID(zone)
	if err != nil {
		return "", err
	}
	tr, err := translateOut("jdcloud", rtype, value)
	if err != nil {
		return "", err
	}
	rr := models.AddRR{
		HostRecord: cleanName(sub),
		HostValue:  tr.Value,
		Ttl:        ttl,
		Type:       rtype,
	}
	if tr.Priority > 0 {
		prio := tr.Priority
		rr.MxPriority = &prio
	}
	if tr.Port > 0 {
		port := tr.Port
		rr.Port = &port
	}
	resp, err := p.c.AddRR(apis.NewAddRRRequest(jdDNSRegion, fmt.Sprintf("%d", did), &rr))
	if err != nil {
		return "", jdErr("创建解析记录", err)
	}
	if resp.Result.DataList.Id != 0 {
		return fmt.Sprintf("%d", resp.Result.DataList.Id), nil
	}
	return "", nil
}

func (p *jdProvider) UpdateRecord(zone, recordID, sub, rtype, value string, ttl int) error {
	did, err := p.domainID(zone)
	if err != nil {
		return err
	}
	tr, err := translateOut("jdcloud", rtype, value)
	if err != nil {
		return err
	}
	var rid int
	if _, err := fmt.Sscanf(recordID, "%d", &rid); err != nil {
		return fmt.Errorf("记录 ID 非法: %s", recordID)
	}
	rr := models.UpdateRR{
		DomainName: cleanName(zone),
		Id:         rid,
		HostRecord: cleanName(sub),
		HostValue:  tr.Value,
		Ttl:        ttl,
		Type:       rtype,
	}
	if tr.Priority > 0 {
		prio := tr.Priority
		rr.MxPriority = &prio
	}
	if tr.Port > 0 {
		port := tr.Port
		rr.Port = &port
	}
	if _, err := p.c.UpdateRR(apis.NewUpdateRRRequest(jdDNSRegion, fmt.Sprintf("%d", did), &rr)); err != nil {
		return jdErr("更新解析记录", err)
	}
	return nil
}

func (p *jdProvider) DeleteRecord(zone, recordID string) error {
	did, err := p.domainID(zone)
	if err != nil {
		return err
	}
	var rid int
	if _, err := fmt.Sscanf(recordID, "%d", &rid); err != nil {
		return fmt.Errorf("记录 ID 非法: %s", recordID)
	}
	if _, err := p.c.OperateRR(apis.NewOperateRRRequest(jdDNSRegion, fmt.Sprintf("%d", did), []int{rid}, "del")); err != nil {
		return jdErr("删除解析记录", err)
	}
	return nil
}
