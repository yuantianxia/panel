// 阿里云解析 DNS（官方 SDK：alibabacloud-go/alidns-20150109）。
package dns

import (
	"fmt"
	"strings"

	"github.com/alibabacloud-go/alidns-20150109/v4/client"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/alibabacloud-go/tea/tea"
)

type aliyunProvider struct {
	c *client.Client
}

func buildAliyun(fields map[string]string) (Provider, error) {
	c, err := client.NewClient(&openapi.Config{
		AccessKeyId:     tea.String(fields["access_key"]),
		AccessKeySecret: tea.String(fields["secret_key"]),
	})
	if err != nil {
		return nil, fmt.Errorf("构造阿里云客户端失败: %v", err)
	}
	return &aliyunProvider{c: c}, nil
}

func teaErr(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %v", op, err)
}

func (p *aliyunProvider) ListZones() ([]Zone, error) {
	var out []Zone
	for page := int64(1); page <= 50; page++ {
		resp, err := p.c.DescribeDomains(&client.DescribeDomainsRequest{
			PageSize:   tea.Int64(100),
			PageNumber: tea.Int64(page),
		})
		if err != nil {
			return nil, teaErr("查询域名列表", err)
		}
		body := resp.Body
		if body == nil || body.Domains == nil || len(body.Domains.Domain) == 0 {
			break
		}
		for _, d := range body.Domains.Domain {
			name := cleanName(tea.StringValue(d.DomainName))
			if name != "" {
				out = append(out, Zone{ID: name, Name: name})
			}
		}
		if len(body.Domains.Domain) < 100 {
			break
		}
	}
	return out, nil
}

func (p *aliyunProvider) ListRecords(zone string) ([]Record, error) {
	var out []Record
	for page := int64(1); page <= 50; page++ {
		resp, err := p.c.DescribeDomainRecords(&client.DescribeDomainRecordsRequest{
			DomainName: tea.String(cleanName(zone)),
			PageSize:   tea.Int64(500),
			PageNumber: tea.Int64(page),
		})
		if err != nil {
			return nil, teaErr("查询解析记录", err)
		}
		body := resp.Body
		if body == nil || body.DomainRecords == nil || len(body.DomainRecords.Record) == 0 {
			break
		}
		z := cleanName(zone)
		for _, r := range body.DomainRecords.Record {
			sub := cleanName(tea.StringValue(r.RR))
			var name string
			if sub == "@" || sub == "" {
				name = z
			} else {
				name = sub + "." + z
			}
			rtype := tea.StringValue(r.Type)
			value := strings.TrimSpace(tea.StringValue(r.Value))
			if rtype == "MX" {
				value = canonicalMX(value, int(tea.Int64Value(r.Priority)))
			}
			out = append(out, Record{
				ID:    tea.StringValue(r.RecordId),
				Name:  name,
				Type:  rtype,
				Value: value,
				TTL:   int(tea.Int64Value(r.TTL)),
				Line:  tea.StringValue(r.Line),
			})
		}
		if len(body.DomainRecords.Record) < 500 {
			break
		}
	}
	return out, nil
}

func (p *aliyunProvider) CreateRecord(zone, sub, rtype, value string, ttl int) (string, error) {
	tr, err := translateOut("aliyun", rtype, value)
	if err != nil {
		return "", err
	}
	req := &client.AddDomainRecordRequest{
		DomainName: tea.String(cleanName(zone)),
		RR:         tea.String(cleanName(sub)),
		Type:       tea.String(tr.Type),
		Value:      tea.String(tr.Value),
		TTL:        tea.Int64(int64(ttl)),
		Line:       tea.String("default"),
	}
	if tr.Priority > 0 {
		if tr.Priority > 50 {
			return "", fmt.Errorf("阿里云 MX 优先级取值范围 1-50，当前 %d", tr.Priority)
		}
		req.Priority = tea.Int64(int64(tr.Priority))
	}
	resp, err := p.c.AddDomainRecord(req)
	if err != nil {
		return "", teaErr("创建解析记录", err)
	}
	if resp.Body != nil {
		return tea.StringValue(resp.Body.RecordId), nil
	}
	return "", nil
}

func (p *aliyunProvider) UpdateRecord(zone, recordID, sub, rtype, value string, ttl int) error {
	tr, err := translateOut("aliyun", rtype, value)
	if err != nil {
		return err
	}
	req := &client.UpdateDomainRecordRequest{
		RecordId: tea.String(recordID),
		RR:       tea.String(cleanName(sub)),
		Type:     tea.String(tr.Type),
		Value:    tea.String(tr.Value),
		TTL:      tea.Int64(int64(ttl)),
		Line:     tea.String("default"),
	}
	if tr.Priority > 0 {
		if tr.Priority > 50 {
			return fmt.Errorf("阿里云 MX 优先级取值范围 1-50，当前 %d", tr.Priority)
		}
		req.Priority = tea.Int64(int64(tr.Priority))
	}
	_, err = p.c.UpdateDomainRecord(req)
	return teaErr("更新解析记录", err)
}

func (p *aliyunProvider) DeleteRecord(zone, recordID string) error {
	_, err := p.c.DeleteDomainRecord(&client.DeleteDomainRecordRequest{RecordId: tea.String(recordID)})
	return teaErr("删除解析记录", err)
}
